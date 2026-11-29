// Package history 按本地日期维护每日流量记录（统计连接发送与接收的字节数），
// 负责读写本应用历史文件、导入 TrafficMonitor 的 history_traffic.dat，
// 以及按周、月、季度和年汇总供历史窗口展示。
//
// Store 支持多协程并发安全使用：采集循环向今日累加流量时，历史窗口可同时读取。
package history

import (
	"sort"
	"sync"
	"time"
)

// Date 表示一个日历日期。
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// DateOf 返回时间 t 对应的本地日历日期。
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{y, m, d}
}

// midnight 返回 d 对应日期的 UTC 00:00，以便在不受时区影响下计算星期与年积日。
func (d Date) midnight() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Weekday 返回 d 对应的星期几。
func (d Date) Weekday() time.Weekday { return d.midnight().Weekday() }

// YearDay 返回 d 在一年中的第几天，1 月 1 日为 1。
func (d Date) YearDay() int { return d.midnight().YearDay() }

// Before 报告日期 d 是否早于 o。
func (d Date) Before(o Date) bool {
	if d.Year != o.Year {
		return d.Year < o.Year
	}
	if d.Month != o.Month {
		return d.Month < o.Month
	}
	return d.Day < o.Day
}

// String 返回历史文件读写所用的日期格式（例如 2026-11-20）。
func (d Date) String() string { return d.midnight().Format(time.DateOnly) }

// valid 报告 d 是否为合法的公历日期。
func (d Date) valid() bool {
	if d.Year < 1900 || d.Year > 3000 || d.Month < 1 || d.Month > 12 || d.Day < 1 {
		return false
	}
	return DateOf(d.midnight()) == d
}

// Day 表示单日流量（单位为字节）。
type Day struct {
	Date     Date
	Up, Down uint64
}

// Total 返回该日上传与下载字节数之和。
func (d Day) Total() uint64 { return d.Up + d.Down }

// Store 保存每日流量记录。
type Store struct {
	mu   sync.Mutex
	days map[Date]Day
	// version 记录变更次数，供保存逻辑判断是否有新内容需要写盘。
	version uint64
}

// New 创建一个空的 Store。
func New() *Store { return &Store{days: map[Date]Day{}} }

// Add 向指定日期累加流量。
func (s *Store) Add(date Date, up, down uint64) {
	if up == 0 && down == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.days[date]
	d.Date = date
	d.Up += up
	d.Down += down
	s.days[date] = d
	s.version++
}

// Version 随 Store 内容每次变化而递增。
func (s *Store) Version() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// Get 返回指定日期的流量记录；无记录时返回零值。
func (s *Store) Get(date Date) Day {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.days[date]; ok {
		return d
	}
	return Day{Date: date}
}

// Days 返回所有包含流量的日期记录，按日期从早到晚排序。
func (s *Store) Days() []Day {
	s.mu.Lock()
	out := make([]Day, 0, len(s.days))
	for _, d := range s.days {
		out = append(out, d)
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// MergeResult 统计一次合并操作带来的变更。
type MergeResult struct {
	// Added 为原记录中不存在的新增天数；Raised 为原记录小于导入值而被更新的天数；
	// Kept 为原记录已不小于导入值而保持不变的天数。
	Added, Raised, Kept int
}

// Merge 合并同一连接的另一份历史记录。若某天已有记录，则上下行分别取较大值；
// 因此重复合并相同数据不会产生变化，两款程序同时运行时同一天的流量也不会被重复累加。
func (s *Store) Merge(days []Day) MergeResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r MergeResult
	for _, in := range days {
		if in.Total() == 0 {
			continue
		}
		have, ok := s.days[in.Date]
		switch {
		case !ok:
			s.days[in.Date] = in
			r.Added++
		case in.Up > have.Up || in.Down > have.Down:
			have.Up = max(have.Up, in.Up)
			have.Down = max(have.Down, in.Down)
			s.days[in.Date] = have
			r.Raised++
		default:
			r.Kept++
		}
	}
	if r.Added+r.Raised > 0 {
		s.version++
	}
	return r
}
