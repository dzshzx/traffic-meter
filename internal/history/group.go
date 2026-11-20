package history

import (
	"fmt"
	"slices"
	"time"
)

// Period is how the history window adds days up.
type Period int

// The periods, in the order the window offers them.
const (
	ByDay Period = iota
	ByWeek
	ByMonth
	ByQuarter
	ByYear
)

// Periods lists every period.
var Periods = []Period{ByDay, ByWeek, ByMonth, ByQuarter, ByYear}

// Valid reports whether p is one of Periods.
func (p Period) Valid() bool { return slices.Contains(Periods, p) }

// Name is the period's name in the window.
func (p Period) Name() string {
	return [...]string{"日", "周", "月", "季", "年"}[p]
}

// Row is one line of the history list: a day or the days of one period.
type Row struct {
	Label    string
	Up, Down uint64
}

// Total is what the row sent and received together.
func (r Row) Total() uint64 { return r.Up + r.Down }

var weekdays = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

// Group adds days (oldest first, as Store.Days returns them) up by period
// and lists the rows newest first. A week stays within its year and is
// numbered from the week holding 1 January, starting on Sunday or Monday.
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

// Label names the period d falls in: "2026/11/20 (星期五)", "2026/第 47 周",
// "2026/11", "2026/Q4" or "2026".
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

// Week is the week of the year d falls in, 1 for the week holding
// 1 January.
func Week(d Date, startsSunday bool) int {
	jan1 := Date{d.Year, time.January, 1}.Weekday()
	offset := int(jan1)
	if !startsSunday {
		offset = (offset + 6) % 7
	}
	return (d.YearDay()-1+offset)/7 + 1
}
