//go:build windows

package sensors

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The CPU frequency is TrafficMonitor's: the processors' performance as a
// percentage of their rated speed, which runs above 100 under turbo, times
// the highest rated speed. Task Manager's "speed" is the same figure.

var (
	pdh                    = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery       = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglish      = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollect         = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormatted    = pdh.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery      = pdh.NewProc("PdhCloseQuery")
	powrprof               = windows.NewLazySystemDLL("powrprof.dll")
	procCallNtPowerInfo    = powrprof.NewProc("CallNtPowerInformation")
	performanceCounterPath = `\Processor Information(_Total)\% Processor Performance`
)

const (
	pdhFmtDouble         = 0x200
	pdhCStatusValidData  = 0
	pdhCStatusNewData    = 1
	pdhInvalidData       = 0xC0000BC6
	processorInformation = 11 // POWER_INFORMATION_LEVEL ProcessorInformation
)

type freqDevice struct {
	query, counter uintptr
	maxGHz         float64
}

func openCPUFreq() (device, error) {
	maxMHz, err := ratedMHz()
	if err != nil {
		return nil, err
	}
	d := &freqDevice{maxGHz: float64(maxMHz) / 1000}
	if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&d.query))); r != 0 {
		return nil, fmt.Errorf("PdhOpenQuery: 0x%08X", uint32(r))
	}
	path, _ := windows.UTF16PtrFromString(performanceCounterPath)
	if r, _, _ := procPdhAddEnglish.Call(d.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&d.counter))); r != 0 {
		d.close()
		return nil, fmt.Errorf("PdhAddEnglishCounter: 0x%08X", uint32(r))
	}
	_, _, _ = procPdhCollect.Call(d.query)
	return d, nil
}

func (d *freqDevice) read() (sample, error) {
	if r, _, _ := procPdhCollect.Call(d.query); r != 0 {
		return sample{}, fmt.Errorf("PdhCollectQueryData: 0x%08X", uint32(r))
	}
	var v struct {
		status uint32
		_      uint32
		value  float64
	}
	r, _, _ := procPdhGetFormatted.Call(d.counter, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&v)))
	switch {
	case uint32(r) == pdhInvalidData:
		return sample{}, errWarmingUp
	case r != 0:
		return sample{}, fmt.Errorf("PdhGetFormattedCounterValue: 0x%08X", uint32(r))
	case v.status != pdhCStatusValidData && v.status != pdhCStatusNewData:
		return sample{}, errWarmingUp
	}
	ghz := v.value / 100 * d.maxGHz
	return sample{v: ghz, max: ghz}, nil
}

func (d *freqDevice) close() {
	if d.query != 0 {
		_, _, _ = procPdhCloseQuery.Call(d.query)
		d.query = 0
	}
}

// ratedMHz is the highest rated speed of the logical processors.
func ratedMHz() (uint32, error) {
	type processorPowerInformation struct {
		number, maxMhz, currentMhz, mhzLimit, maxIdleState, currentIdleState uint32
	}
	n := windows.GetActiveProcessorCount(windows.ALL_PROCESSOR_GROUPS)
	if n == 0 {
		return 0, fmt.Errorf("没有处理器")
	}
	buf := make([]processorPowerInformation, n)
	size := uintptr(len(buf)) * unsafe.Sizeof(buf[0])
	if r, _, _ := procCallNtPowerInfo.Call(processorInformation, 0, 0, uintptr(unsafe.Pointer(&buf[0])), size); r != 0 {
		return 0, fmt.Errorf("CallNtPowerInformation: 0x%08X", uint32(r))
	}
	var best uint32
	for _, p := range buf {
		best = max(best, p.maxMhz)
	}
	if best == 0 {
		return 0, fmt.Errorf("没有额定频率")
	}
	return best, nil
}
