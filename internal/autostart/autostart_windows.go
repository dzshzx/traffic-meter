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

	"github.com/dzshzx/traffic-meter/internal/atomicfile"
	"github.com/dzshzx/traffic-meter/internal/winapp"
)

// ErrNotElevated is returned by the changes that only an elevated process
// may make.
var ErrNotElevated = errors.New("需要以管理员身份运行")

// InstallPath is the protected copy the task runs. The folder comes from
// the system, not from the environment, which the user's own processes
// can set for the elevated one.
func InstallPath() string {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		root = `C:\Program Files`
	}
	return filepath.Join(root, FolderName, ExeName)
}

// Enabled reports whether the user's task is registered and its copy is
// in place.
func Enabled() bool {
	sid, err := winapp.UserSID()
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
	if !winapp.IsElevated() {
		return ErrNotElevated
	}
	sid, err := winapp.UserSID()
	if err != nil {
		return err
	}
	if err := install(); err != nil {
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
// until it exits; it is renamed aside and goes with the next install.
func Disable() error {
	if !winapp.IsElevated() {
		return ErrNotElevated
	}
	sid, err := winapp.UserSID()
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
	sid, err := winapp.UserSID()
	if err != nil {
		return err
	}
	return schtasks("/Run", "/TN", TaskName(sid))
}

// install puts a copy of the running executable at InstallPath. A copy
// already there that is running cannot be overwritten but can be renamed:
// it becomes TrafficMeter.exe.old and is deleted by the next install.
func install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	target := InstallPath()
	if same(self, target) {
		return nil
	}
	old := target + ".old"
	_ = os.Remove(old)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, old); err != nil {
			return fmt.Errorf("替换 %s 失败：%w", target, err)
		}
	}
	return atomicfile.Write(target, "", func(w io.Writer) error {
		in, err := os.Open(self)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		_, err = io.Copy(w, in)
		return err
	})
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

func same(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func schtasks(args ...string) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "schtasks.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
