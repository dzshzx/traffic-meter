// Package strip is the meter in the taskbar: which items it shows and how
// they are laid out (this file), drawing them with mygo (draw.go), and the
// window inside the taskbar that shows the drawing (host_windows.go).
package strip

import "github.com/dzshzx/traffic-meter/internal/format"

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

// Name is the item's name in the menu.
func (i Item) Name() string {
	switch i {
	case Up:
		return "上传速度"
	case Down:
		return "下载速度"
	case CPUUsage:
		return "CPU 使用率"
	case CPUTemp:
		return "CPU 温度"
	case GPUTemp:
		return "显卡温度"
	case Memory:
		return "内存已用"
	case CPUFreq:
		return "CPU 频率"
	case Today:
		return "今日流量"
	}
	return string(i)
}

// label is the text before the item's value.
func (i Item) label() string {
	switch i {
	case CPUUsage:
		return "CPU:"
	case CPUTemp, CPUFreq:
		return "CPU: "
	case GPUTemp:
		return "显卡: "
	case Memory:
		return "内存:"
	case Today:
		return "总流量: "
	}
	return ""
}

// sample is the widest value the item is laid out for, so that the strip
// keeps its width as the figures change. Memory is as wide as all of it.
func (i Item) sample(memTotal uint64) string {
	switch i {
	case Up, Down:
		return "888.M/s"
	case CPUUsage:
		return "100%"
	case CPUTemp, GPUTemp:
		return "99°C"
	case Memory:
		return format.Size(memTotal)
	case CPUFreq:
		return "1.00GHz"
	case Today:
		return "999.99MB"
	}
	return ""
}

// Cell is one shown item: its label, its value and the value it is laid
// out for.
type Cell struct {
	Label, Value, Sample string
}

// Cells lists the shown items in the strip's order, with the values given;
// an item without a value reads as missing.
func Cells(shown []Item, values map[Item]string, memTotal uint64) []Cell {
	on := map[Item]bool{}
	for _, i := range shown {
		on[i] = true
	}
	var cells []Cell
	for _, i := range Order {
		if !on[i] {
			continue
		}
		v, ok := values[i]
		if !ok {
			v = format.Missing
		}
		cells = append(cells, Cell{Label: i.label(), Value: v, Sample: i.sample(memTotal)})
	}
	return cells
}

// Valid reports whether s names an item.
func Valid(s string) bool {
	for _, i := range Order {
		if string(i) == s {
			return true
		}
	}
	return false
}
