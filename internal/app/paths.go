package app

import (
	"os"
	"path/filepath"
)

// Paths are the app's files.
type Paths struct {
	History, Settings, Log string
}

// folderName is the app's folder under the user's roaming application
// data, as TrafficMonitor keeps its own there.
const folderName = "Traffic Meter"

// DefaultPaths are the files in %APPDATA%\Traffic Meter.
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
	}
}

// TrafficMonitorHistory is TrafficMonitor's history file in the user's
// application data, where an installed (not portable) TrafficMonitor
// keeps it, or "" when there is none.
func TrafficMonitorHistory() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(base, "TrafficMonitor", "history_traffic.dat")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
