package app

import (
	"fmt"
	"os"

	"github.com/dzshzx/traffic-meter/internal/history"
)

// importInto 将指定路径的 TrafficMonitor 历史文件合并写入 s。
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

// importedEvent 生成导入操作写入事件日志的文本行。
func importedEvent(path string, r history.MergeResult) string {
	return "已从 " + path + " 导入 TrafficMonitor 历史流量：" + describeMerge(r)
}

// describeMerge 概述一次导入对历史记录的变更情况。
func describeMerge(r history.MergeResult) string {
	return fmt.Sprintf("新增 %d 天，更新 %d 天，%d 天已有不变", r.Added, r.Raised, r.Kept)
}
