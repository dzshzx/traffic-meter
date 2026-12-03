//go:build !windows

package updater

import "errors"

// CleanupOld 在非 Windows 平台上为空操作。
func CleanupOld() {}

// Apply 仅在 Windows 上执行可执行文件替换与重启。
func Apply(string, string) error {
	return errors.New("仅支持在 Windows 上应用更新")
}

// ApplyElevatedUpdate 仅在 Windows 上执行提权替换。
func ApplyElevatedUpdate(string, string) error {
	return errors.New("仅支持在 Windows 上应用更新")
}
