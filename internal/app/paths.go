package app

import (
	"os"
	"path/filepath"
)

// Paths 保存应用使用的各类文件路径。
type Paths struct {
	History, Settings, Log, Updates string
}

// folderName 是应用在用户漫游应用数据目录下的子目录名，与 TrafficMonitor 的存放习惯一致。
const folderName = "Traffic Meter"

// DefaultPaths 返回 %APPDATA%\Traffic Meter 下的默认文件路径。
func DefaultPaths() Paths {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	dir := filepath.Join(base, folderName)
	return Paths{
		History:  filepath.Join(dir, "history.csv"),
		Settings: filepath.Join(dir, "settings.json"),
		Log:      filepath.Join(dir, "events.log"),
		Updates:  filepath.Join(dir, "updates"),
	}
}

// trafficMonitorDir 返回安装版（非便携版）TrafficMonitor 在用户应用数据目录下的路径；
// 若无法定位数据目录则返回空字符串。
func trafficMonitorDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "TrafficMonitor")
}

// TrafficMonitorHistory 返回 TrafficMonitor 数据目录中的历史流量文件路径，不存在时返回空字符串。
func TrafficMonitorHistory() string {
	dir := trafficMonitorDir()
	if dir == "" {
		return ""
	}
	path := filepath.Join(dir, "history_traffic.dat")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
