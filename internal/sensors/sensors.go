// Package sensors 采集任务栏展示的硬件指标：CPU 与 GPU 温度、CPU 频率与使用率，以及内存。
//
// 每个硬件数据源均由 supervisor 托管。数据源出错后会被关闭并在稍后重新打开，
// 连续失败时退避间隔逐步拉长；对于底层硬件可能动态变更的数据源（例如显卡驱动更新会替换适配器），
// 即使读取正常也会定期重新打开。任何失败都只体现为指标缺失并在悬停提示及探针输出中附带原因：
// 绝不阻塞、绝不弹窗、绝不中断采集循环，从而避免驱动更新时像 TrafficMonitor 那样不断弹出报错窗口——
// GPU 数据源仅失败一次，随后即按新驱动的适配器重新打开并恢复读取。
package sensors

import (
	"errors"
	"time"
)

// Value 表示单个传感器读数；数据源暂无读数时 OK 为 false，并由 Reason 说明原因。
type Value struct {
	V      float64
	OK     bool
	Reason string
}

// Reading 保存单次采样获取的全部硬件指标。
type Reading struct {
	// CPUTemp 为全部物理核心的平均温度，CPUTempMax 为最热核心温度，单位为摄氏度。
	CPUTemp, CPUTempMax Value
	// GPUTemp 为最热图形适配器的温度。
	GPUTemp Value
	// CPUFreq 为处理器等效频率，单位为 GHz。
	CPUFreq Value
	// CPUUsage 为处理器占用百分比。
	CPUUsage Value
	// MemUsed 与 MemTotal 为物理内存已用量与总量（字节）；读取失败时 MemOK 为 false。
	MemUsed, MemTotal uint64
	MemOK             bool
}

// MemPercent 返回物理内存占用百分比。
func (r Reading) MemPercent() float64 {
	if r.MemTotal == 0 {
		return 0
	}
	return float64(r.MemUsed) * 100 / float64(r.MemTotal)
}

// sample 为单个硬件设备返回的采样值；对 CPU 温度而言，除平均值外还携带最热核心温度。
type sample struct {
	v, max float64
}

// device 表示已打开的硬件数据源。
type device interface {
	read() (sample, error)
	close()
}

// errWarmingUp 表示需要两次采样才能算出读数的设备在首次读取时的状态：暂无数值，但不算失败。
var errWarmingUp = errors.New("正在获取首次读数")

// retryDelays 定义连续失败后 supervisor 重新打开数据源的退避等待时间；到达末尾后重复使用最大值。
var retryDelays = []time.Duration{
	2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute,
}

// supervisor 管理单个硬件设备的生命周期。
type supervisor struct {
	open func() (device, error)
	// refresh 指定设备正常运行时隔多久关闭重开一次；为 0 表示不主动重开。
	refresh time.Duration

	dev      device
	openedAt time.Time
	failures int
	retryAt  time.Time
	reason   string
}

func newSupervisor(open func() (device, error), refresh time.Duration) *supervisor {
	return &supervisor{open: open, refresh: refresh}
}

// read 返回时刻 now 的设备读数；若设备未打开且已过退避等待期，则先尝试打开。
func (s *supervisor) read(now time.Time) (sample, Value) {
	if s.dev != nil && s.refresh > 0 && now.Sub(s.openedAt) >= s.refresh {
		s.closeDevice()
	}
	if s.dev == nil {
		if now.Before(s.retryAt) {
			return sample{}, Value{Reason: s.reason}
		}
		dev, err := s.open()
		if err != nil {
			s.fail(now, err)
			return sample{}, Value{Reason: s.reason}
		}
		s.dev, s.openedAt = dev, now
	}
	got, err := s.dev.read()
	switch {
	case errors.Is(err, errWarmingUp):
		return sample{}, Value{Reason: err.Error()}
	case err != nil:
		s.closeDevice()
		s.fail(now, err)
		return sample{}, Value{Reason: s.reason}
	}
	s.failures, s.reason = 0, ""
	return got, Value{V: got.v, OK: true}
}

func (s *supervisor) fail(now time.Time, err error) {
	s.reason = err.Error()
	s.retryAt = now.Add(retryDelays[min(s.failures, len(retryDelays)-1)])
	s.failures++
}

func (s *supervisor) closeDevice() {
	if s.dev != nil {
		s.dev.close()
		s.dev = nil
	}
}

// cpuTimes 记录系统处理器时间（以 100 纳秒为单位）：空闲时间，以及内核态（含空闲）与用户态时间之和。
type cpuTimes struct {
	idle, busyAndIdle uint64
}

// usageTracker 根据连续两次处理器时间计算 CPU 使用率百分比。
type usageTracker struct {
	last cpuTimes
	ok   bool
}

func (u *usageTracker) advance(t cpuTimes) Value {
	last, ok := u.last, u.ok
	u.last, u.ok = t, true
	if !ok || t.busyAndIdle <= last.busyAndIdle || t.idle < last.idle {
		return Value{Reason: errWarmingUp.Error()}
	}
	total := t.busyAndIdle - last.busyAndIdle
	idle := min(t.idle-last.idle, total)
	return Value{V: float64(total-idle) * 100 / float64(total), OK: true}
}
