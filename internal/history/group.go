package history

import (
	"fmt"
	"slices"
	"time"
)

// Period 表示历史窗口按日期汇总的时间粒度。
type Period int

// 历史窗口提供的汇总粒度，按界面展示顺序排列。
const (
	ByDay Period = iota
	ByWeek
	ByMonth
	ByQuarter
	ByYear
)

// Periods 列出所有支持的时间粒度。
var Periods = []Period{ByDay, ByWeek, ByMonth, ByQuarter, ByYear}

// Valid 报告 p 是否为有效的汇总粒度。
func (p Period) Valid() bool { return slices.Contains(Periods, p) }

// Name 返回该汇总粒度在界面上的显示名称。
func (p Period) Name() string {
	return [...]string{"日", "周", "月", "季", "年"}[p]
}

// Row 表示历史列表中的一行：单日或同一时间周期的汇总流量。
type Row struct {
	Label    string
	Up, Down uint64
}

// Total 返回该行上传与下载字节数之和。
func (r Row) Total() uint64 { return r.Up + r.Down }

var weekdays = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

// Group 将按日期升序排列的 days（即 Store.Days 的返回值）按 p 汇总，
// 并按时间倒序返回结果行。周编号不跨年，包含 1 月 1 日的那一周为第 1 周，
// 可配置以周日或周一开始。
func Group(days []Day, p Period, weekStartsSunday bool) []Row {
	var rows []Row
	for i := len(days) - 1; i >= 0; i-- {
		d := days[i]
		label := Label(d.Date, p, weekStartsSunday)
		if n := len(rows); n > 0 && rows[n-1].Label == label {
			rows[n-1].Up += d.Up
			rows[n-1].Down += d.Down
			continue
		}
		rows = append(rows, Row{Label: label, Up: d.Up, Down: d.Down})
	}
	return rows
}

// Label 返回日期 d 在指定汇总粒度下的显示标签：例如 "2026/11/20 (星期五)"、
// "2026/第 47 周"、"2026/11"、"2026/Q4" 或 "2026"。
func Label(d Date, p Period, weekStartsSunday bool) string {
	switch p {
	case ByWeek:
		return fmt.Sprintf("%04d/第 %d 周", d.Year, Week(d, weekStartsSunday))
	case ByMonth:
		return fmt.Sprintf("%04d/%02d", d.Year, int(d.Month))
	case ByQuarter:
		return fmt.Sprintf("%04d/Q%d", d.Year, (int(d.Month)+2)/3)
	case ByYear:
		return fmt.Sprintf("%04d", d.Year)
	}
	return fmt.Sprintf("%04d/%02d/%02d (%s)", d.Year, int(d.Month), d.Day, weekdays[d.Weekday()])
}

// Week 返回日期 d 在所属年份中的周序号，包含 1 月 1 日的一周为第 1 周。
func Week(d Date, startsSunday bool) int {
	jan1 := Date{d.Year, time.January, 1}.Weekday()
	offset := int(jan1)
	if !startsSunday {
		offset = (offset + 6) % 7
	}
	return (d.YearDay()-1+offset)/7 + 1
}
