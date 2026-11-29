// Package format 按任务栏显示规则格式化各类读数。规则与本应用固定采用的
// TrafficMonitor 设置一致：网速以字节为单位采用简写形式（"21K/s"），
// 按数值大小自动选定单位，数值与单位之间不留空格；缺失值显示为 "--"。
package format

import (
	"fmt"
	"strconv"
)

const (
	kib = 1024
	mib = 1024 * kib
	gib = 1024 * mib
	tib = 1024 * gib
)

// Missing 表示传感器暂无读数时的占位文本。
const Missing = "--"

// Speed 格式化每秒字节速率：10K 以下保留一位小数，1000K 以下取整 K，
// 1000M 以下保留一位小数 M，以上保留两位小数 G。
func Speed(bytesPerSecond uint64) string {
	v := float64(bytesPerSecond)
	switch {
	case bytesPerSecond < 10*kib:
		return fmt.Sprintf("%.1fK/s", v/kib)
	case bytesPerSecond < 1000*kib:
		return fmt.Sprintf("%.0fK/s", v/kib)
	case bytesPerSecond < 1000*mib:
		return fmt.Sprintf("%.1fM/s", v/mib)
	}
	return fmt.Sprintf("%.2fG/s", v/gib)
}

// Temperature 格式化整摄氏度（截断而非四舍五入）；零度及以下视为缺失，
// 因为无读数的传感器会返回零。
func Temperature(celsius float64, ok bool) string {
	if !ok || celsius <= 0 {
		return Missing + "°C"
	}
	return strconv.Itoa(int(celsius)) + "°C"
}

// Frequency 格式化为保留两位小数的 GHz 频率。
func Frequency(ghz float64, ok bool) string {
	if !ok || ghz < 0 {
		return Missing + "GHz"
	}
	return fmt.Sprintf("%.2fGHz", ghz)
}

// Percent 格式化为整数百分比。
func Percent(p float64, ok bool) string {
	if !ok || p < 0 {
		return Missing + "%"
	}
	return fmt.Sprintf("%.0f%%", p)
}

// Size 格式化数据量且单位前不留空格，用于任务栏显示内存与今日流量（如 "49.83GB"）。
func Size(bytes uint64) string {
	v := float64(bytes)
	switch {
	case bytes < 10*kib:
		return fmt.Sprintf("%.2fKB", v/kib)
	case bytes < mib:
		return fmt.Sprintf("%.1fKB", v/kib)
	case bytes < gib:
		return fmt.Sprintf("%.2fMB", v/mib)
	case bytes < tib:
		return fmt.Sprintf("%.2fGB", v/gib)
	}
	return fmt.Sprintf("%.2fTB", v/tib)
}

// Amount 格式化用于列表与悬停提示的数据量，单位前带空格：1MB 以下显示整 KB，以上保留两位小数。
func Amount(bytes uint64) string {
	v := float64(bytes)
	switch {
	case bytes < mib:
		return strconv.FormatUint(bytes/kib, 10) + " KB"
	case bytes < gib:
		return fmt.Sprintf("%.2f MB", v/mib)
	case bytes < tib:
		return fmt.Sprintf("%.2f GB", v/gib)
	}
	return fmt.Sprintf("%.2f TB", v/tib)
}
