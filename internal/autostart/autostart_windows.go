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

// ErrNotElevated 在仅提权进程可执行的操作被普通进程调用时返回。
var ErrNotElevated = errors.New("需要以管理员身份运行")

// InstallPath 返回登录任务启动的受保护程序路径。目录路径直接向系统查询，
// 不从环境变量读取，以免普通权限进程通过修改环境变量影响提权进程。
func InstallPath() string {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		root = `C:\Program Files`
	}
	return filepath.Join(root, FolderName, ExeName)
}

// Enabled 返回当前用户的登录自启任务是否已注册且程序副本存在。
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

// Enable 将当前可执行文件复制到 InstallPath，并注册登录自启任务。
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

// Disable 删除登录任务与安装副本。正在运行的副本会保留到退出为止：
// 先改名移到一旁，待下次安装时清理。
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

// Start 立即触发登录任务，启动方式与用户登录时相同。
func Start() error {
	sid, err := winapp.UserSID()
	if err != nil {
		return err
	}
	return schtasks("/Run", "/TN", TaskName(sid))
}

// install 将当前运行的可执行文件复制到 InstallPath。若目标副本正在运行无法直接覆盖，
// 则先将其重命名为 TrafficMeter.exe.old，留待下次安装时删除。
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
