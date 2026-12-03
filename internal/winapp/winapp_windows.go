//go:build windows

// Package winapp 管理应用启动所需的进程级状态与原语：当前令牌是否提权、
// 单次提权重启请求、单实例互斥锁，以及通知运行中实例退出的信号。
package winapp

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// IsElevated 报告当前进程是否以提权令牌运行。
func IsElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// UserSID 返回当前进程所属用户的 SID；同一用户启动的提权进程具有相同的 SID。
func UserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// names 返回按会话与用户隔离的互斥锁与退出事件名称。
func names() (lock, quit string) {
	sid, err := UserSID()
	if err != nil {
		sid = "user"
	}
	return `Local\TrafficMeter.Instance.` + sid, `Local\TrafficMeter.Quit.` + sid
}

// Instance 表示已持有的单实例锁。
type Instance struct {
	mutex, quit windows.Handle
}

// Acquire 尝试获取单实例锁；若已有其他实例（无论是否提权）持有该锁，则 ok 为 false。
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

// AcquireWait 在最多 wait 时长内反复尝试获取单实例锁，用于更新重启后等待旧进程优雅退出并接管。
// wait 小于等于 0 时行为与 Acquire 相同。
func AcquireWait(wait time.Duration) (inst *Instance, ok bool, err error) {
	if wait <= 0 {
		return Acquire()
	}
	deadline := time.Now().Add(wait)
	for {
		inst, ok, err = Acquire()
		if err != nil || ok {
			return inst, ok, err
		}
		if time.Now().After(deadline) {
			return nil, false, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// OnQuitRequest 在独立协程中等待其他进程发来的退出请求，并在收到后执行一次 fn。
func (i *Instance) OnQuitRequest(fn func()) {
	go func() {
		if ev, _ := windows.WaitForSingleObject(i.quit, windows.INFINITE); ev == windows.WAIT_OBJECT_0 {
			fn()
		}
	}()
}

// Close 释放单实例锁与事件句柄。
func (i *Instance) Close() {
	_ = windows.CloseHandle(i.quit)
	_ = windows.CloseHandle(i.mutex)
}

// RequestQuit 请求正在运行的实例退出，并最多等待 timeout；若到期后仍在运行则返回 false。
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

// Elevate 通过 UAC 弹窗以提权方式附带参数 params 重新启动当前可执行文件；
// 返回提权副本是否成功拉起，用户拒绝或启动失败时返回 false。
func Elevate(params string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(exe),
		windows.StringToUTF16Ptr(params), nil, windows.SW_SHOWNORMAL) == nil
}

// ElevateArgs 通过 UAC 弹窗以提权方式附带多个已安全转义的命令行参数重新启动当前可执行文件。
func ElevateArgs(args ...string) bool {
	return Elevate(windows.ComposeCommandLine(args))
}
