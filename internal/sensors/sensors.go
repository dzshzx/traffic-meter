// Package sensors reads the hardware figures the taskbar shows: CPU and GPU
// temperature, CPU frequency and usage, and memory.
//
// Every hardware source sits behind a supervisor. A source that fails is
// closed and opened again later, waiting longer after each failure in a
// row; a source that works is still reopened now and then where the
// hardware behind it can change under it (a graphics driver update replaces
// the adapters). A failure only ever shows as a missing value with its
// reason in the tooltip and the probe: nothing here blocks, asks or stops
// the capture loop. That is what keeps a driver update from turning into
// TrafficMonitor's endless error dialogs: the GPU source fails once,
// reopens against the new driver's adapters, and reads again.
package sensors

import (
	"errors"
	"time"
)

// Value is one figure; OK is false when the source does not have it, and
// Reason then says why.
type Value struct {
	V      float64
	OK     bool
	Reason string
}

// Reading is everything one capture read.
type Reading struct {
	// CPUTemp is the average of the cores' temperatures, CPUTempMax the
	// hottest core's, in degrees Celsius.
	CPUTemp, CPUTempMax Value
	// GPUTemp is the hottest graphics adapter's temperature.
	GPUTemp Value
	// CPUFreq is the processors' effective frequency in GHz.
	CPUFreq Value
	// CPUUsage is the share of processor time in use, in percent.
	CPUUsage Value
	// MemUsed and MemTotal are bytes of physical memory; MemOK is false
	// when they could not be read.
	MemUsed, MemTotal uint64
	MemOK             bool
}

// MemPercent is the share of memory in use.
func (r Reading) MemPercent() float64 {
	if r.MemTotal == 0 {
		return 0
	}
	return float64(r.MemUsed) * 100 / float64(r.MemTotal)
}

// sample is what a device reads: a figure and, for the CPU temperature,
// the hottest core beside the average.
type sample struct {
	v, max float64
}

// device is an open hardware source.
type device interface {
	read() (sample, error)
	close()
}

// errWarmingUp is a device's first read of a figure that needs two
// readings: no value yet, and no failure.
var errWarmingUp = errors.New("正在取得第一次读数")

// retryDelays is how long a supervisor waits before reopening a source
// after the first, second, ... failure in a row; the last one repeats.
var retryDelays = []time.Duration{
	2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute,
}

// supervisor keeps one device open.
type supervisor struct {
	open func() (device, error)
	// refresh reopens a working device this long after it was opened;
	// zero never does.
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

// read returns the device's figure at now, opening it first when it is
// closed and its wait is over.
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

// cpuTimes is the system's processor time in 100 ns units: idle, and kernel
// (which includes idle) plus user.
type cpuTimes struct {
	idle, busyAndIdle uint64
}

// usageTracker turns successive processor times into a usage percentage.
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
