//go:build windows

package sensors

import (
	"time"
	"unsafe"
)

// gpuRefresh 为显卡适配器正常运行时定期重开的间隔，
// 以便在驱动更换导致设备返回陈旧读数却未报错时，一分钟内就能替换为新适配器。
const gpuRefresh = time.Minute

// Sources 读取全部硬件指标；Read 与 Close 仅限单协程调用。
type Sources struct {
	cpuTemp, gpuTemp, cpuFreq *supervisor
	usage                     usageTracker
}

// New 创建 Sources 实例，但暂不打开设备：各数据源在首次读取时按需打开。
func New() *Sources {
	return &Sources{
		cpuTemp: newSupervisor(openCoreTemp, 0),
		gpuTemp: newSupervisor(openGPUTemp, gpuRefresh),
		cpuFreq: newSupervisor(openCPUFreq, 0),
	}
}

// Read 在时刻 now 读取全部硬件指标。
func (s *Sources) Read(now time.Time) Reading {
	var r Reading
	var core sample
	core, r.CPUTemp = s.cpuTemp.read(now)
	r.CPUTempMax = r.CPUTemp
	r.CPUTempMax.V = core.max
	_, r.GPUTemp = s.gpuTemp.read(now)
	_, r.CPUFreq = s.cpuFreq.read(now)
	if t, ok := systemTimes(); ok {
		r.CPUUsage = s.usage.advance(t)
	}
	r.MemUsed, r.MemTotal, r.MemOK = memory()
	return r
}

// Close 释放已打开的数据源。
func (s *Sources) Close() {
	for _, sup := range []*supervisor{s.cpuTemp, s.gpuTemp, s.cpuFreq} {
		sup.closeDevice()
	}
}

func systemTimes() (cpuTimes, bool) {
	var idle, kernel, user uint64 // FILETIME，以 100 纳秒为单位计数
	r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return cpuTimes{}, false
	}
	return cpuTimes{idle: idle, busyAndIdle: kernel + user}, true
}

func memory() (used, total uint64, ok bool) {
	var m struct {
		length, memoryLoad                   uint32
		totalPhys, availPhys                 uint64
		totalPageFile, availPageFile         uint64
		totalVirtual, availVirtual, availExt uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0, false
	}
	return m.totalPhys - m.availPhys, m.totalPhys, true
}
