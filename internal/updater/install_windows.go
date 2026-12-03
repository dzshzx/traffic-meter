//go:build windows

package updater

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	if winapp.SamePath(self, installPath) {
		if !winapp.IsElevated() {
			// 经 UAC 提权启动当前已受信任的本体执行替换，避免在临时目录运行未排除的新文件。
			if !winapp.ElevateArgs(applyUpdateArg, downloadedPath, wantSHA256) {
				return errors.New("已取消管理员授权，无法更新已安装的程序")
			}
			return nil
		}
		return replaceAndLaunch(installPath, downloadedPath, wantSHA256, false)
	}
	return replaceAndLaunch(self, downloadedPath, wantSHA256, false)
}

// ApplyElevatedUpdate 供 --apply-update 提权子命令调用：先向官方更新清单核对 wantSHA256
// （防止外部普通进程伪造任意哈希诱导提权写入），再停止旧实例、在受保护目录内边写边算 SHA-256
// 原子替换 Program Files 下的安装副本，并按原开机自启配置重新拉起新版本。
func ApplyElevatedUpdate(downloadedPath, wantSHA256 string) error {
	if !winapp.IsElevated() {
		return autostart.ErrNotElevated
	}
	if !isLowerHexSHA256(wantSHA256) {
		return errors.New("更新校验和格式无效")
	}
	if err := verifyAgainstOfficialManifest(wantSHA256); err != nil {
		return err
	}
	if err := VerifyFile(downloadedPath, wantSHA256); err != nil {
		_ = os.Remove(downloadedPath)
		return err
	}
	if !winapp.RequestQuit(15 * time.Second) {
		return errors.New("正在运行的 Traffic Meter 没有退出")
	}
	return replaceAndLaunch(autostart.InstallPath(), downloadedPath, wantSHA256, autostart.Enabled())
}

// verifyAgainstOfficialManifest 向官方更新清单源拉取最新清单，确认待安装的 SHA-256 属于官方发布资产。
func verifyAgainstOfficialManifest(wantSHA256 string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	m, err := FetchManifest(ctx, nil, winapp.AppVersion(), DefaultManifestSources)
	if err != nil {
		return fmt.Errorf("提权核验官方更新清单失败：%w", err)
	}
	if m.Assets.Portable == nil || subtle.ConstantTimeCompare([]byte(m.Assets.Portable.SHA256), []byte(wantSHA256)) != 1 {
		return errors.New("待安装文件的 SHA-256 与官方最新更新清单不符，已拒绝替换")
	}
	return nil
}

// replaceAndLaunch 在目标目录内边写边校验 SHA-256 原子替换 target 并拉起新版本：
// useAutostart 为 true（仅限旧实例已退出后）时经登录计划任务拉起，否则以 --handoff 脱离拉起。
func replaceAndLaunch(target, downloadedPath, wantSHA256 string, useAutostart bool) error {
	if err := replaceExecutable(target, downloadedPath, wantSHA256); err != nil {
		return err
	}
	if useAutostart {
		return autostart.Start()
	}
	return launchDetached(target, handoffArg)
}

// replaceExecutable 在 target 同目录暂存并同步校验 SHA-256 后，将 target 移作 .old 并原子切换就位。
func replaceExecutable(target, downloadedPath, wantSHA256 string) error {
	if err := atomicfile.ReplaceFileVerified(downloadedPath, target, target+".old", wantSHA256); err != nil {
		return fmt.Errorf("替换程序文件失败：%w", err)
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
