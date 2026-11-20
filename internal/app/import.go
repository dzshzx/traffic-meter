package app

import (
	"fmt"
	"os"

	"github.com/dzshzx/traffic-meter/internal/history"
)

// importInto merges TrafficMonitor's history file at path into s.
func importInto(s *history.Store, path string) (history.MergeResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return history.MergeResult{}, err
	}
	defer func() { _ = f.Close() }()
	days, err := history.ReadTrafficMonitor(f)
	if err != nil {
		return history.MergeResult{}, err
	}
	if len(days) == 0 {
		return history.MergeResult{}, fmt.Errorf("%s 里没有可导入的记录", path)
	}
	return s.Merge(days), nil
}

// describeMerge says what an import changed.
func describeMerge(r history.MergeResult) string {
	return fmt.Sprintf("新增 %d 天，更新 %d 天，%d 天已有不变", r.Added, r.Raised, r.Kept)
}
