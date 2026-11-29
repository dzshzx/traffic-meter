//go:build windows

package sensors

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	thirdparty "github.com/dzshzx/traffic-meter/third_party"
)

// Intel's digital thermal sensor, read per core through PawnIO's IntelMSR
// module.
const (
	// msrThermStatus is IA32_THERM_STATUS: bit 31 says the reading is
	// valid; bits 22:16 are how many degrees the core is below TjMax.
	msrThermStatus = 0x19C
	// msrTemperatureTarget is MSR_TEMPERATURE_TARGET: bits 23:16 are TjMax.
	msrTemperatureTarget = 0x1A2
)

// Why the CPU temperature is missing, as the tooltip says it.
var (
	errNoPawnIO      = errors.New("未安装 PawnIO 驱动")
	errNoPawnIOLib   = errors.New("PawnIO 安装目录缺少 PawnIOLib.dll")
	errPawnIOLibLoad = errors.New("无法加载 PawnIOLib.dll")
	errNotIntel      = errors.New("不是 Intel 处理器，读不了核心温度")
	errNeedsAdmin    = errors.New("需要以管理员身份运行才能读 CPU 温度")
	errNoTjMax       = errors.New("读不到 TjMax")
	errNoValidCore   = errors.New("未读到有效的核心温度")
)

// pawnIOUninstallKey is where PawnIO records its installation; its folder
// is not on PATH and this program does not change PATH.
const pawnIOUninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO`

// hresultAccessDenied is E_ACCESSDENIED: PawnIO's device admits only SYSTEM
// and administrators.
const hresultAccessDenied = -2147024891

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procGetLogicalProcessorInfoEx = kernel32.NewProc("GetLogicalProcessorInformationEx")
	procSetThreadGroupAffinity    = kernel32.NewProc("SetThreadGroupAffinity")
	procGetSystemTimes            = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx      = kernel32.NewProc("GlobalMemoryStatusEx")
	readMSRFunction               = []byte("ioctl_read_msr\x00")
)

// relationProcessorCore is RelationProcessorCore.
const relationProcessorCore uint32 = 0

// groupAffinity is GROUP_AFFINITY.
type groupAffinity struct {
	mask     uintptr
	group    uint16
	reserved [3]uint16
}

// coreTempDevice reads every core's temperature through an open PawnIO
// handle with the IntelMSR module loaded.
type coreTempDevice struct {
	lib   *pawnIOLib
	cores []groupAffinity
	tj    float64
}

func openCoreTemp() (device, error) {
	if !isIntel() {
		return nil, errNotIntel
	}
	lib, err := openPawnIOLib()
	if err != nil {
		return nil, err
	}
	module, err := loadModule()
	if err != nil {
		return nil, err
	}
	var handle uintptr
	if r, _, _ := lib.open.Call(uintptr(unsafe.Pointer(&handle))); int32(r) < 0 {
		if int32(r) == hresultAccessDenied {
			return nil, errNeedsAdmin
		}
		return nil, fmt.Errorf("pawnio_open 失败：0x%08X", uint32(r))
	}
	lib.handle = handle
	d := &coreTempDevice{lib: lib}
	if r, _, _ := lib.load.Call(handle, uintptr(unsafe.Pointer(&module[0])), uintptr(len(module))); int32(r) < 0 {
		d.close()
		return nil, fmt.Errorf("加载 IntelMSR 模块失败：0x%08X", uint32(r))
	}
	if d.cores, err = processorCores(); err != nil {
		d.close()
		return nil, err
	}
	raw, err := d.readOn(d.cores[0], msrTemperatureTarget)
	tj, ok := tjMax(raw)
	if err != nil || !ok {
		d.close()
		return nil, errNoTjMax
	}
	d.tj = tj
	return d, nil
}

func (d *coreTempDevice) read() (sample, error) {
	temps := make([]float64, 0, len(d.cores))
	var lastErr error
	for _, c := range d.cores {
		raw, err := d.readOn(c, msrThermStatus)
		if err != nil {
			lastErr = err
			continue
		}
		if t, ok := coreTemperature(raw, d.tj); ok {
			temps = append(temps, t)
		}
	}
	s, ok := summarize(temps)
	switch {
	case ok:
		return s, nil
	case lastErr != nil:
		return sample{}, lastErr
	}
	return sample{}, errNoValidCore
}

// readOn reads an MSR on one core: the thread is pinned to the core's
// first logical processor for the read, then given its affinity back.
func (d *coreTempDevice) readOn(core groupAffinity, msr uint32) (uint64, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread := windows.CurrentThread()
	var previous groupAffinity
	pin := groupAffinity{mask: core.mask & -core.mask, group: core.group}
	if r, _, err := procSetThreadGroupAffinity.Call(uintptr(thread), uintptr(unsafe.Pointer(&pin)), uintptr(unsafe.Pointer(&previous))); r == 0 {
		return 0, fmt.Errorf("SetThreadGroupAffinity: %w", err)
	}
	defer procSetThreadGroupAffinity.Call(uintptr(thread), uintptr(unsafe.Pointer(&previous)), 0)
	return d.lib.readMSR(msr)
}

func (d *coreTempDevice) close() { d.lib.close() }

// processorCores lists the physical cores, each as the affinity of its
// logical processors.
func processorCores() ([]groupAffinity, error) {
	var size uint32
	_, _, _ = procGetLogicalProcessorInfoEx.Call(uintptr(relationProcessorCore), 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return nil, fmt.Errorf("GetLogicalProcessorInformationEx 没有返回大小")
	}
	buf := make([]byte, size)
	if r, _, err := procGetLogicalProcessorInfoEx.Call(uintptr(relationProcessorCore), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return nil, fmt.Errorf("GetLogicalProcessorInformationEx: %w", err)
	}
	// SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX: Relationship and Size, then
	// PROCESSOR_RELATIONSHIP: Flags, EfficiencyClass, 20 reserved bytes,
	// GroupCount at 30 and the GROUP_AFFINITY array at 32.
	var cores []groupAffinity
	for off := uint32(0); off+48 <= size; {
		rec := buf[off:]
		recSize := *(*uint32)(unsafe.Pointer(&rec[4]))
		if recSize == 0 {
			break
		}
		if *(*uint32)(unsafe.Pointer(&rec[0])) == relationProcessorCore {
			ga := *(*groupAffinity)(unsafe.Pointer(&rec[32]))
			if ga.mask != 0 {
				cores = append(cores, ga)
			}
		}
		off += recSize
	}
	if len(cores) == 0 {
		return nil, fmt.Errorf("没有找到处理器核心")
	}
	return cores, nil
}

func isIntel() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetStringValue("VendorIdentifier")
	return err == nil && v == "GenuineIntel"
}

// loadModule is IntelMSR.bin from beside the executable when there is one,
// else the embedded copy: the LGPL lets the user replace it.
func loadModule() ([]byte, error) {
	if exe, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(exe), thirdparty.IntelMSRFileName)
		if info, err := os.Stat(beside); err == nil && info.Mode().IsRegular() {
			return os.ReadFile(beside)
		}
	}
	return thirdparty.IntelMSR, nil
}

// PawnIOInstalled reports whether the PawnIO driver is installed.
func PawnIOInstalled() bool {
	_, ok := pawnIOInstallDir()
	return ok
}

// pawnIOLib is PawnIOLib.dll's C interface; every call returns an HRESULT.
type pawnIOLib struct {
	open, load, execute, closeProc *windows.Proc
	handle                         uintptr
}

func openPawnIOLib() (*pawnIOLib, error) {
	dir, ok := pawnIOInstallDir()
	if !ok {
		return nil, errNoPawnIO
	}
	path := filepath.Join(dir, "PawnIOLib.dll")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errNoPawnIOLib
	}
	dll, err := windows.LoadDLL(path)
	if err != nil {
		return nil, errPawnIOLibLoad
	}
	lib := &pawnIOLib{}
	for _, p := range []struct {
		proc **windows.Proc
		name string
	}{{&lib.open, "pawnio_open"}, {&lib.load, "pawnio_load"}, {&lib.execute, "pawnio_execute"}, {&lib.closeProc, "pawnio_close"}} {
		if *p.proc, err = dll.FindProc(p.name); err != nil {
			return nil, errPawnIOLibLoad
		}
	}
	return lib, nil
}

func pawnIOInstallDir() (string, bool) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, pawnIOUninstallKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", false
	}
	defer func() { _ = key.Close() }()
	location, kind, err := key.GetStringValue("InstallLocation")
	if err != nil || location == "" {
		return "", false
	}
	if kind == registry.EXPAND_SZ {
		if location, err = registry.ExpandString(location); err != nil {
			return "", false
		}
	}
	if info, err := os.Stat(location); err != nil || !info.IsDir() {
		return "", false
	}
	return location, true
}

func (l *pawnIOLib) readMSR(msr uint32) (uint64, error) {
	in := [1]uint64{uint64(msr)}
	var out [1]uint64
	var returned uintptr
	r, _, _ := l.execute.Call(l.handle, uintptr(unsafe.Pointer(&readMSRFunction[0])),
		uintptr(unsafe.Pointer(&in[0])), 1, uintptr(unsafe.Pointer(&out[0])), 1, uintptr(unsafe.Pointer(&returned)))
	if hr := int32(r); hr < 0 {
		return 0, fmt.Errorf("MSR 0x%X 读取失败：0x%08X", msr, uint32(hr))
	}
	return out[0], nil
}

func (l *pawnIOLib) close() {
	if l.handle != 0 {
		_, _, _ = l.closeProc.Call(l.handle)
		l.handle = 0
	}
}
