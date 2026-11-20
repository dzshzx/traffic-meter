//go:build windows

package autostart

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// ErrNotElevated is returned by the changes that only an elevated process
// may make.
var ErrNotElevated = errors.New("需要以管理员身份运行")

// InstallPath is the protected copy the task runs.
func InstallPath() string {
	root := os.Getenv("ProgramFiles")
	if root == "" {
		root = `C:\Program Files`
	}
	return filepath.Join(root, FolderName, ExeName)
}

// Enabled reports whether the user's task is registered and its copy is
// in place.
func Enabled() bool {
	sid, err := userSID()
	if err != nil {
		return false
	}
	if _, err := os.Stat(InstallPath()); err != nil {
		return false
	}
	return schtasks("/Query", "/TN", TaskName(sid)) == nil
}

// Enable copies the running executable to InstallPath and registers the
// task to run it at sign-in.
func Enable() error {
	if !elevated() {
		return ErrNotElevated
	}
	sid, err := userSID()
	if err != nil {
		return err
	}
	if err := Install(); err != nil {
		return err
	}
	xmlPath := filepath.Join(os.TempDir(), "TrafficMeter-task.xml")
	if err := os.WriteFile(xmlPath, utf16File(TaskXML(sid, InstallPath())), 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(xmlPath) }()
	return schtasks("/Create", "/TN", TaskName(sid), "/XML", xmlPath, "/F")
}

// Disable deletes the task and the copy. A copy that is running stays
// until it exits; it is renamed aside and goes with the next Install.
func Disable() error {
	if !elevated() {
		return ErrNotElevated
	}
	sid, err := userSID()
	if err != nil {
		return err
	}
	if schtasks("/Query", "/TN", TaskName(sid)) == nil {
		if err := schtasks("/Delete", "/TN", TaskName(sid), "/F"); err != nil {
			return err
		}
	}
	return removeCopy()
}

// Start runs the task now, as sign-in would.
func Start() error {
	sid, err := userSID()
	if err != nil {
		return err
	}
	return schtasks("/Run", "/TN", TaskName(sid))
}

// Install puts a copy of the running executable at InstallPath. A copy
// already there that is running cannot be overwritten but can be renamed:
// it becomes TrafficMeter.exe.old and is deleted by the next Install.
func Install() error {
	if !elevated() {
		return ErrNotElevated
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	target := InstallPath()
	if same(self, target) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	old := target + ".old"
	_ = os.Remove(old)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, old); err != nil {
			return fmt.Errorf("替换 %s 失败：%w", target, err)
		}
	}
	tmp := target + ".tmp"
	if err := copyFile(self, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, target)
}

func removeCopy() error {
	target := InstallPath()
	_ = os.Remove(target + ".old")
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(target, target+".old"); err != nil {
			return err
		}
	}
	_ = os.Remove(filepath.Dir(target))
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func same(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// RunningFromInstall reports whether this process is the protected copy.
func RunningFromInstall() bool {
	self, err := os.Executable()
	return err == nil && same(self, InstallPath())
}

func schtasks(args ...string) error {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "schtasks.exe")
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

func userSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }
