//go:build windows

package sensors

import (
	"time"
	"unsafe"
)

// gpuRefresh reopens the GPU adapters this often while they work, so a
// device that a driver change left answering stale figures is replaced
// within a minute even if no query fails.
const gpuRefresh = time.Minute

// reasoned is an error whose text is shown as is: why a source is not
// there at all (no driver, not an Intel processor).
type reasoned string

func (r reasoned) Error() string { return string(r) }

// Sources reads every figure. Read and Close are for one goroutine.
type Sources struct {
	cpuTemp, gpuTemp, cpuFreq *supervisor
	usage                     usageTracker
}

// New opens nothing yet: each source opens on its first read.
func New() *Sources {
	return &Sources{
		cpuTemp: newSupervisor(openCoreTemp, 0),
		gpuTemp: newSupervisor(openGPUTemp, gpuRefresh),
		cpuFreq: newSupervisor(openCPUFreq, 0),
	}
}

// Read reads every figure at now.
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

// Close releases the open sources.
func (s *Sources) Close() {
	for _, sup := range []*supervisor{s.cpuTemp, s.gpuTemp, s.cpuFreq} {
		sup.closeDevice()
	}
}

func systemTimes() (cpuTimes, bool) {
	var idle, kernel, user uint64 // FILETIME as 100 ns counts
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
