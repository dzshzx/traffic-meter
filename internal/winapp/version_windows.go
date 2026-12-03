//go:build windows

package winapp

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// AppVersion 从当前可执行文件的 PE 版本资源（VS_FIXEDFILEINFO）读取三段版本号（X.Y.Z）。
// 本地开发构建占位或读取失败时返回 "0.0.0"。
func AppVersion() string {
	exe, err := os.Executable()
	if err != nil {
		return "0.0.0"
	}
	v, err := FileVersion(exe)
	if err != nil {
		return "0.0.0"
	}
	return v
}

// FileVersion 读取 path 所指 PE 文件的 VS_FIXEDFILEINFO 三段版本号（X.Y.Z）。
func FileVersion(path string) (string, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil {
		return "", err
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return "", err
	}
	var info *windows.VS_FIXEDFILEINFO
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&info), &n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%d.%d", info.FileVersionMS>>16, info.FileVersionMS&0xffff, info.FileVersionLS>>16), nil
}
