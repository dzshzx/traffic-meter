//go:build windows

package sensors

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GPU 温度直接取自图形内核接口（D3DKMT），与任务管理器数据源相同：
// 适用于任意厂商的 WDDM 2.4+ 驱动，且无需向本进程加载厂商 DLL。
// 驱动更新会移除当前设备已打开的适配器；下次查询失败后由 supervisor 关闭，
// 重新打开时会枚举新驱动下的适配器。

var (
	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procEnumAdapters2    = gdi32.NewProc("D3DKMTEnumAdapters2")
	procQueryAdapterInfo = gdi32.NewProc("D3DKMTQueryAdapterInfo")
	procCloseAdapter     = gdi32.NewProc("D3DKMTCloseAdapter")
)

const kmtqaiAdapterPerfData = 62 // 对应 KMTQAITYPE_ADAPTERPERFDATA

// d3dkmtAdapterInfo 对应 D3DKMT_ADAPTERINFO；仅使用 handle 字段，
// 其后的 LUID、source count 与 present-region 标志用于保持内存布局对齐。
type d3dkmtAdapterInfo struct {
	handle uint32
	_      windows.LUID
	_      uint32
	_      int32
}

// d3dkmtEnumAdapters2 对应 D3DKMT_ENUMADAPTERS2。
type d3dkmtEnumAdapters2 struct {
	count    uint32
	adapters *d3dkmtAdapterInfo
}

// d3dkmtQueryAdapterInfo 对应 D3DKMT_QUERYADAPTERINFO。
type d3dkmtQueryAdapterInfo struct {
	handle uint32
	typ    uint32
	data   unsafe.Pointer
	size   uint32
}

// d3dkmtAdapterPerfData 对应 D3DKMT_ADAPTER_PERFDATA；其中 temperature 单位为十分之一摄氏度。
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

// gpuTempDevice 保存打开时能成功读取温度的图形适配器句柄。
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
		return nil, errors.New("未获取到显卡温度")
	}
	return d, nil
}

// read 返回温度最高适配器的读数。任一适配器查询失败都视为整次读取失败：
// 说明句柄已失效，需要关闭并重新打开全部适配器。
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
