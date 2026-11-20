// Package strip is the meter in the taskbar: which items it shows and how
// they are laid out (this file), drawing them with mygo (draw.go), and the
// window inside the taskbar that shows the drawing (host_windows.go).
package strip

import (
	"slices"

	"github.com/dzshzx/traffic-meter/internal/format"
)

// Item is one figure the strip can show.
type Item string

// The items, in the order the strip shows them: two to a column, the
// first above the second.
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

// Order is every item in the strip's order.
var Order = []Item{Up, Down, CPUUsage, CPUTemp, GPUTemp, Memory, CPUFreq, Today}

// Default is what a new installation shows.
var Default = []Item{Up, Down, CPUTemp, GPUTemp, Memory, CPUFreq}

// itemInfo is how an item reads: its name in the menu, the text before its
// value, and the widest value it is laid out for, so that the strip keeps
// its width as the figures change.
type itemInfo struct{ name, label, sample string }

var info = map[Item]itemInfo{
	Up:       {"上传速度", "", "888.M/s"},
	Down:     {"下载速度", "", "888.M/s"},
	CPUUsage: {"CPU 使用率", "CPU:", "100%"},
	CPUTemp:  {"CPU 温度", "CPU: ", "99°C"},
	GPUTemp:  {"显卡温度", "显卡: ", "99°C"},
	// Memory's sample is the whole memory, in Cells.
	Memory:  {"内存已用", "内存:", ""},
	CPUFreq: {"CPU 频率", "CPU: ", "1.00GHz"},
	Today:   {"今日流量", "总流量: ", "999.99MB"},
}

// Name is the item's name in the menu.
func (i Item) Name() string {
	if in, ok := info[i]; ok {
		return in.name
	}
	return string(i)
}

// Valid reports whether i names an item.
func (i Item) Valid() bool {
	_, ok := info[i]
	return ok
}

// Cell is one shown item: its label, its value and the value it is laid
// out for.
type Cell struct {
	Label, Value, Sample string
}

// Cells lists the shown items in the strip's order, with the values given;
// an item without a value reads as missing.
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
