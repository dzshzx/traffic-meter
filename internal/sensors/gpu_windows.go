//go:build windows

package sensors

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The GPU temperature comes from the graphics kernel (D3DKMT), the source
// Task Manager reads: it works for any vendor's WDDM 2.4+ driver and needs
// no vendor library loaded into this process. A driver update removes the
// adapters this device opened; the next query fails, the supervisor closes
// it, and the reopen enumerates the new driver's adapters.

var (
	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procEnumAdapters2    = gdi32.NewProc("D3DKMTEnumAdapters2")
	procQueryAdapterInfo = gdi32.NewProc("D3DKMTQueryAdapterInfo")
	procCloseAdapter     = gdi32.NewProc("D3DKMTCloseAdapter")
)

const kmtqaiAdapterPerfData = 62 // KMTQAITYPE_ADAPTERPERFDATA

// d3dkmtAdapterInfo is D3DKMT_ADAPTERINFO; only the handle is used, the
// LUID, source count and present-region flag after it keep the layout.
type d3dkmtAdapterInfo struct {
	handle uint32
	_      windows.LUID
	_      uint32
	_      int32
}

// d3dkmtEnumAdapters2 is D3DKMT_ENUMADAPTERS2.
type d3dkmtEnumAdapters2 struct {
	count    uint32
	adapters *d3dkmtAdapterInfo
}

// d3dkmtQueryAdapterInfo is D3DKMT_QUERYADAPTERINFO.
type d3dkmtQueryAdapterInfo struct {
	handle uint32
	typ    uint32
	data   unsafe.Pointer
	size   uint32
}

// d3dkmtAdapterPerfData is D3DKMT_ADAPTER_PERFDATA; Temperature is in
// tenths of a degree Celsius.
type d3dkmtAdapterPerfData struct {
	physicalAdapterIndex uint32
	memoryFrequency      uint64
	maxMemoryFrequency   uint64
	maxMemoryFrequencyOC uint64
	memoryBandwidth      uint64
	pcieBandwidth        uint64
	fanRPM               uint32
	power                uint32
	temperature          uint32
	powerStateOverride   uint8
}

// gpuTempDevice holds the adapters that reported a temperature when it
// opened.
type gpuTempDevice struct {
	adapters []uint32
}

func openGPUTemp() (device, error) {
	all, err := enumAdapters()
	if err != nil {
		return nil, err
	}
	d := &gpuTempDevice{}
	for _, a := range all {
		if t, err := adapterTemperature(a.handle); err == nil && t > 0 {
			d.adapters = append(d.adapters, a.handle)
			continue
		}
		closeAdapter(a.handle)
	}
	if len(d.adapters) == 0 {
		return nil, errors.New("没有显卡报告温度")
	}
	return d, nil
}

// read is the hottest adapter's temperature. Any adapter failing fails
// the read: its handle is stale, so all of them are opened again.
func (d *gpuTempDevice) read() (sample, error) {
	hottest := 0.0
	for _, h := range d.adapters {
		t, err := adapterTemperature(h)
		if err != nil {
			return sample{}, err
		}
		hottest = max(hottest, t)
	}
	if hottest <= 0 {
		return sample{}, errors.New("显卡温度读数为 0")
	}
	return sample{v: hottest, max: hottest}, nil
}

func (d *gpuTempDevice) close() {
	for _, h := range d.adapters {
		closeAdapter(h)
	}
	d.adapters = nil
}

func enumAdapters() ([]d3dkmtAdapterInfo, error) {
	if err := procEnumAdapters2.Find(); err != nil {
		return nil, errors.New("系统不支持 D3DKMTEnumAdapters2")
	}
	var e d3dkmtEnumAdapters2
	if r, _, _ := procEnumAdapters2.Call(uintptr(unsafe.Pointer(&e))); r != 0 {
		return nil, fmt.Errorf("D3DKMTEnumAdapters2: 0x%08X", uint32(r))
	}
	if e.count == 0 {
		return nil, errors.New("没有显卡")
	}
	list := make([]d3dkmtAdapterInfo, e.count)
	e.adapters = &list[0]
	if r, _, _ := procEnumAdapters2.Call(uintptr(unsafe.Pointer(&e))); r != 0 {
		return nil, fmt.Errorf("D3DKMTEnumAdapters2: 0x%08X", uint32(r))
	}
	return list[:e.count], nil
}

func adapterTemperature(handle uint32) (float64, error) {
	var perf d3dkmtAdapterPerfData
	q := d3dkmtQueryAdapterInfo{
		handle: handle,
		typ:    kmtqaiAdapterPerfData,
		data:   unsafe.Pointer(&perf),
		size:   uint32(unsafe.Sizeof(perf)),
	}
	if r, _, _ := procQueryAdapterInfo.Call(uintptr(unsafe.Pointer(&q))); r != 0 {
		return 0, fmt.Errorf("D3DKMTQueryAdapterInfo: 0x%08X", uint32(r))
	}
	return float64(perf.temperature) / 10, nil
}

func closeAdapter(handle uint32) {
	h := handle
	_, _, _ = procCloseAdapter.Call(uintptr(unsafe.Pointer(&h)))
}
