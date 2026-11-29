package app

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// maxLogSize 是事件日志轮转的大小上限：保留最近事件，按每天几条计算足够记录多年。
const maxLogSize = 1 << 20

// eventLog 对应 events.log，每行记录一条程序自动执行且用户后续可能需要排查的操作
// （如导入、从备份恢复、保存失败），从不向用户弹窗确认。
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
	_, _ = f.WriteString(time.Now().Format(time.DateTime) + "  " + event + "\n")
}
