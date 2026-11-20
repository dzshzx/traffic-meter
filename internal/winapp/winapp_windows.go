//go:build windows

// Package winapp holds the process facts the app starts from: whether the
// token is elevated, the one elevation request, the single-instance lock,
// and the request that asks a running instance to quit.
package winapp

import (
	"errors"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32             = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = shell32.NewProc("ShellExecuteExW")
)

// IsElevated reports whether the process runs with an elevated token.
func IsElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// names are the user's lock and quit request: per session, per user.
func names() (lock, quit string) {
	sid := "user"
	if u, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		sid = u.User.Sid.String()
	}
	return `Local\TrafficMeter.Instance.` + sid, `Local\TrafficMeter.Quit.` + sid
}

// Instance is the single-instance lock.
type Instance struct {
	mutex, quit windows.Handle
}

// Acquire takes the lock; ok is false when another instance holds it,
// elevated or not.
func Acquire() (inst *Instance, ok bool, err error) {
	lockName, quitName := names()
	m, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(lockName))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if m != 0 {
			_ = windows.CloseHandle(m)
		}
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	q, err := windows.CreateEvent(nil, 1, 0, windows.StringToUTF16Ptr(quitName))
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(m)
		return nil, false, err
	}
	_ = windows.ResetEvent(q)
	return &Instance{mutex: m, quit: q}, true, nil
}

// OnQuitRequest calls fn, once, on a goroutine of its own when another
// process asks this instance to quit.
func (i *Instance) OnQuitRequest(fn func()) {
	go func() {
		if ev, _ := windows.WaitForSingleObject(i.quit, windows.INFINITE); ev == windows.WAIT_OBJECT_0 {
			fn()
		}
	}()
}

// Close releases the lock.
func (i *Instance) Close() {
	_ = windows.CloseHandle(i.quit)
	_ = windows.CloseHandle(i.mutex)
}

// RequestQuit asks the running instance to quit and waits up to timeout
// for it to go. It reports false when one still runs.
func RequestQuit(timeout time.Duration) bool {
	lockName, quitName := names()
	if q, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, windows.StringToUTF16Ptr(quitName)); err == nil {
		_ = windows.SetEvent(q)
		_ = windows.CloseHandle(q)
	}
	deadline := time.Now().Add(timeout)
	for {
		m, err := windows.OpenMutex(windows.SYNCHRONIZE, false, windows.StringToUTF16Ptr(lockName))
		if err != nil {
			return true
		}
		_ = windows.CloseHandle(m)
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Elevate starts this executable again with args, elevated, through the
// UAC prompt. It reports whether the elevated copy started; false when
// the user declined or the start failed.
func Elevate(args []string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	verb := windows.StringToUTF16Ptr("runas")
	file := windows.StringToUTF16Ptr(exe)
	params := windows.StringToUTF16Ptr(joinArgs(args))
	info := struct {
		size                    uint32
		mask                    uint32
		hwnd                    uintptr
		verb, file, params, dir *uint16
		show                    int32
		instApp                 uintptr
		idList                  uintptr
		class                   *uint16
		classKey                uintptr
		hotKey                  uint32
		iconOrMonitor           uintptr
		process                 windows.Handle
	}{verb: verb, file: file, params: params, show: 1}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, _ := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	return r != 0
}

func joinArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = windows.EscapeArg(a)
	}
	return strings.Join(quoted, " ")
}
