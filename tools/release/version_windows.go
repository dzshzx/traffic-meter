//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// checkFileVersion 校验可执行文件中的 VS_FIXEDFILEINFO 文件版本（由 mygo build 写入）
// 是否等于 X.Y.Z.0。
func checkFileVersion(path, version string) error {
	got, err := fileVersion(path)
	if err != nil {
		return err
	}
	if got != version+".0" {
		return fmt.Errorf("%s has file version %s, want %s.0", path, got, version)
	}
	return nil
}

func fileVersion(path string) (string, error) {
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
	return fmt.Sprintf("%d.%d.%d.%d", info.FileVersionMS>>16, info.FileVersionMS&0xffff,
		info.FileVersionLS>>16, info.FileVersionLS&0xffff), nil
}
