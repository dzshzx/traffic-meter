// Package settings 保存用户配置：状态条显示的监控项、统计的网络连接以及历史窗口的汇总粒度。
// 配置整体保存在应用数据目录下的 settings.json 中，每次完整重写。
package settings

import (
	"encoding/json"
	"io"
	"os"
	"slices"

	"github.com/dzshzx/traffic-meter/internal/atomicfile"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/strip"
)

// Settings 表示用户的各项配置选择。
type Settings struct {
	// Items 为状态条要显示的监控项，可按任意顺序配置（实际显示顺序由 strip 包决定）。
	Items []strip.Item `json:"items"`
	// Connection 为指定统计的网络连接描述；为空时自动选择流量最大的连接。
	Connection string `json:"connection"`
	// Period 为历史窗口按日期汇总的时间粒度。
	Period history.Period `json:"history_period"`
	// WeekStartsSunday 为 true 时以周日而非周一作为每周第一天。
	WeekStartsSunday bool `json:"week_starts_sunday"`
	// SkippedVersion 记录用户点击「跳过此版本」的版本号（如 "0.2.0"），自动检查将忽略该版本。
	SkippedVersion string `json:"skipped_version,omitempty"`
}

// Default 返回全新安装时的默认配置：沿用维护者 TrafficMonitor 的显示项及按年汇总视图。
func Default() Settings {
	return Settings{
		Items:            append([]strip.Item(nil), strip.Default...),
		Period:           history.ByYear,
		WeekStartsSunday: true,
	}
}

// Shows 报告状态条是否显示 item。
func (s Settings) Shows(item strip.Item) bool { return slices.Contains(s.Items, item) }

// Toggle 切换 item 的显示状态：未显示则加入，已显示则移除。
// 修改时会生成新切片，确保复制出来的 Settings 不会共享底层数组。
func (s *Settings) Toggle(item strip.Item) {
	if i := slices.Index(s.Items, item); i >= 0 {
		s.Items = slices.Delete(slices.Clone(s.Items), i, i+1)
	} else {
		s.Items = append(slices.Clone(s.Items), item)
	}
}

// Load 从 path 读取配置；文件缺失或无法解析时返回默认配置，
// 并丢弃当前版本不识别的条目。
func Load(path string) Settings {
	s := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var read Settings
	if json.Unmarshal(data, &read) != nil {
		return s
	}
	read.Items = slices.DeleteFunc(read.Items, func(i strip.Item) bool { return !i.Valid() })
	if !read.Period.Valid() {
		read.Period = s.Period
	}
	return read
}

// Save 通过临时文件将配置原子写入 path，确保崩溃时磁盘上保留完整旧文件或新文件。
func Save(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, "", func(w io.Writer) error {
		_, err := w.Write(append(data, '\n'))
		return err
	})
}
