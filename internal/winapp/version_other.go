//go:build !windows

package winapp

// AppVersion 在非 Windows 平台上固定返回本地开发占位版本号 "0.0.0"。
func AppVersion() string { return "0.0.0" }
