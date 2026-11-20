package app

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// maxLogSize is where the event log starts over: it keeps the latest
// events, and a few a day fit in it for years.
const maxLogSize = 1 << 20

// eventLog is events.log: what the app did on its own that the user may
// want to look up later (an import, a restore from the backup, a failed
// save), one line each. It never asks anything.
type eventLog struct {
	mu   sync.Mutex
	path string
}

func openEventLog(path string) *eventLog { return &eventLog{path: path} }

func (l *eventLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return
	}
	if info, err := os.Stat(l.path); err == nil && info.Size() > maxLogSize {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.WriteString(time.Now().Format("2006-01-02 15:04:05") + "  " + event + "\n")
}
