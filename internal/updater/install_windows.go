//go:build windows

package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/dzshzx/traffic-meter/internal/atomicfile"
	"github.com/dzshzx/traffic-meter/internal/autostart"
	"github.com/dzshzx/traffic-meter/internal/winapp"
)

const (
	handoffArg     = "--handoff"
	applyUpdateArg = "--apply-update"
)

// CleanupOld 在启动时清理上次更新留下的 TrafficMeter.exe.old 文件。
// 当前进程可能无权删除 Program Files 下的残留，错误静默忽略。
func CleanupOld() {
	if self, err := os.Executable(); err == nil {
		_ = os.Remove(self + ".old")
	}
	_ = os.Remove(autostart.InstallPath() + ".old")
}

// Apply 校验已下载的新版本并执行安全替换，随后拉起新版本等待当前进程退出交接。
// 遵循安全约束：绝不执行临时或缓存目录中的新 EXE，只替换最终运行路径后再启动。
func Apply(downloadedPath, wantSHA256 string) error {
	if err := VerifyFile(downloadedPath, wantSHA256); err != nil {
		_ = os.Remove(downloadedPath)
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	installPath := autostart.InstallPath()
	managed := samePath(self, installPath) || autostart.Enabled()
	if managed {
		return applyManaged(installPath, downloadedPath, wantSHA256)
	}
	return applyPortable(self, downloadedPath)
}

func applyManaged(installPath, downloadedPath, wantSHA256 string) error {
	if !winapp.IsElevated() {
		// 经 UAC 提权启动当前已受信任的本体执行替换，避免在临时目录运行未排除的新文件。
		if !winapp.ElevateArgs(applyUpdateArg, downloadedPath, wantSHA256) {
			return errors.New("已取消管理员授权，无法更新已安装的程序")
		}
		return nil
	}
	if err := replaceExecutable(installPath, downloadedPath); err != nil {
		return err
	}
	return launchDetached(installPath, handoffArg)
}

func applyPortable(self, downloadedPath string) error {
	if err := replaceExecutable(self, downloadedPath); err != nil {
		return err
	}
	return launchDetached(self, handoffArg)
}

// ApplyElevatedUpdate 供 --apply-update 提权子命令调用：校验下载文件，停止正在运行的旧实例，
// 原子替换 Program Files 下的安装副本，并按原开机自启配置重新拉起新版本。
func ApplyElevatedUpdate(downloadedPath, wantSHA256 string) error {
	if !winapp.IsElevated() {
		return autostart.ErrNotElevated
	}
	if err := VerifyFile(downloadedPath, wantSHA256); err != nil {
		_ = os.Remove(downloadedPath)
		return err
	}
	if !winapp.RequestQuit(15 * time.Second) {
		return errors.New("正在运行的 Traffic Meter 没有退出")
	}
	installPath := autostart.InstallPath()
	if err := replaceExecutable(installPath, downloadedPath); err != nil {
		return err
	}
	if autostart.Enabled() {
		return autostart.Start()
	}
	return launchDetached(installPath, handoffArg)
}

// replaceExecutable 先将 target 移作 .old，再通过原子写入把 downloadedPath 写到 target。
// 若写入失败会尽量恢复原文件。
func replaceExecutable(target, downloadedPath string) error {
	oldPath := target + ".old"
	_ = os.Remove(oldPath)
	movedOld := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, oldPath); err != nil {
			return fmt.Errorf("重命名旧程序失败：%w", err)
		}
		movedOld = true
	}
	err := atomicfile.Write(target, "", func(w io.Writer) error {
		in, err := os.Open(downloadedPath)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		_, err = io.Copy(w, in)
		return err
	})
	if err != nil {
		if movedOld {
			_ = os.Rename(oldPath, target)
		}
		return fmt.Errorf("写入新版本程序失败：%w", err)
	}
	_ = os.Remove(downloadedPath)
	return nil
}

func launchDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	return cmd.Start()
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
