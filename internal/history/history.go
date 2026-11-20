// Package history keeps the traffic of each day: the bytes the counted
// connection sent and received, by local date. It reads and writes the
// app's own file, imports TrafficMonitor's history_traffic.dat, and adds
// days up into weeks, months, quarters and years for the history window.
//
// A Store is safe for use by several goroutines: the capture loop adds to
// today while the window reads.
package history

import (
	"sort"
	"sync"
	"time"
)

// Date is a calendar day.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// DateOf is the local calendar day of t.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{y, m, d}
}

// midnight is d at 00:00 UTC, for day arithmetic free of time zones.
func (d Date) midnight() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Weekday is the day of the week of d.
func (d Date) Weekday() time.Weekday { return d.midnight().Weekday() }

// YearDay is the day of the year, 1 on 1 January.
func (d Date) YearDay() int { return d.midnight().YearDay() }

// Before reports whether d comes before o.
func (d Date) Before(o Date) bool {
	if d.Year != o.Year {
		return d.Year < o.Year
	}
	if d.Month != o.Month {
		return d.Month < o.Month
	}
	return d.Day < o.Day
}

// String is the date as the file writes and reads it: 2026-11-20.
func (d Date) String() string { return d.midnight().Format(time.DateOnly) }

// valid reports whether d names a real day.
func (d Date) valid() bool {
	if d.Year < 1900 || d.Year > 3000 || d.Month < 1 || d.Month > 12 || d.Day < 1 {
		return false
	}
	return DateOf(d.midnight()) == d
}

// Day is one day's traffic in bytes.
type Day struct {
	Date     Date
	Up, Down uint64
}

// Total is what the day sent and received together.
func (d Day) Total() uint64 { return d.Up + d.Down }

// Store holds the traffic of each day.
type Store struct {
	mu   sync.Mutex
	days map[Date]Day
	// version counts the changes, so that a saver can tell whether there
	// is anything new to write.
	version uint64
}

// New is an empty store.
func New() *Store { return &Store{days: map[Date]Day{}} }

// Add counts traffic on date.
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

// Version changes whenever the store does.
func (s *Store) Version() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// Get is the traffic of date, zero when none was counted.
func (s *Store) Get(date Date) Day {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.days[date]; ok {
		return d
	}
	return Day{Date: date}
}

// Days is every day with traffic, oldest first.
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

// MergeResult counts what a merge changed.
type MergeResult struct {
	// Added days were not in the store; Raised days had less traffic in it
	// than in the merged data; Kept days had at least as much already.
	Added, Raised, Kept int
}

// Merge takes days from another record of the same connection. A day it
// already holds keeps the larger figure of each direction, so merging the
// same data twice changes nothing, and a day counted both by the other
// program and by this one (while both ran) is not counted twice.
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
