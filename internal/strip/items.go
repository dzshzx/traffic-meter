// Package strip 实现任务栏状态条：包含可显示监控项与布局逻辑（本文件）、
// 基于 mygo 的绘制（draw.go）以及嵌在任务栏中的承载窗口（host_windows.go）。
package strip

import (
	"slices"

	"github.com/dzshzx/traffic-meter/internal/format"
)

// Item 表示状态条可显示的一项监控指标。
type Item string

// 状态条支持的全部监控项，按展示顺序排列：每列两项，前者在上、后者在下。
const (
	Up       Item = "up"
	Down     Item = "down"
	CPUUsage Item = "cpu_usage"
	CPUTemp  Item = "cpu_temp"
	GPUTemp  Item = "gpu_temp"
	Memory   Item = "memory"
	CPUFreq  Item = "cpu_freq"
	Today    Item = "today"
)

// Order 按状态条展示顺序列出全部监控项。
var Order = []Item{Up, Down, CPUUsage, CPUTemp, GPUTemp, Memory, CPUFreq, Today}

// Default 为全新安装时默认显示的监控项。
var Default = []Item{Up, Down, CPUTemp, GPUTemp, Memory, CPUFreq}

// itemInfo 描述单个监控项的展示属性：菜单名称、数值前标签以及用于排版占位的最宽样本值，
// 从而使数值变化时状态条宽度保持稳定。
type itemInfo struct{ name, label, sample string }

var info = map[Item]itemInfo{
	Up:       {"上传速度", "", "888.M/s"},
	Down:     {"下载速度", "", "888.M/s"},
	CPUUsage: {"CPU 使用率", "CPU:", "100%"},
	CPUTemp:  {"CPU 温度", "CPU: ", "99°C"},
	GPUTemp:  {"显卡温度", "显卡: ", "99°C"},
	// Memory 的占位样本为物理内存总量，在 Cells 中填充。
	Memory:  {"内存已用", "内存:", ""},
	CPUFreq: {"CPU 频率", "CPU: ", "1.00GHz"},
	Today:   {"今日流量", "总流量: ", "999.99MB"},
}

// Name 返回监控项在菜单中的显示名称。
func (i Item) Name() string {
	if in, ok := info[i]; ok {
		return in.name
	}
	return string(i)
}

// Valid 报告 i 是否为有效的监控项。
func (i Item) Valid() bool {
	_, ok := info[i]
	return ok
}

// Cell 表示状态条上待绘制的单个单元格：标签、当前值与排版占位样本值。
type Cell struct {
	Label, Value, Sample string
}

// Cells 按状态条固定顺序生成已启用监控项的单元格列表并填入对应数值；
// 缺失数值时显示为缺失占位符。
func Cells(shown []Item, values map[Item]string, memTotal uint64) []Cell {
	var cells []Cell
	for _, i := range Order {
		if !slices.Contains(shown, i) {
			continue
		}
		v, ok := values[i]
		if !ok {
			v = format.Missing
		}
		in := info[i]
		if i == Memory {
			in.sample = format.Size(memTotal)
		}
		cells = append(cells, Cell{Label: in.label, Value: v, Sample: in.sample})
	}
	return cells
}
