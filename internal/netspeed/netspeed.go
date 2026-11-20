// Package netspeed turns the system's interface counters into the upload
// and download speed of one connection and the bytes to add to today's
// traffic. Which connection counts is TrafficMonitor's rule: the one the
// user picked, or else the connected interface that has moved the most
// bytes since it started, which is the one carrying the internet traffic.
//
// Counters are 64 bits wide (GetIfTable2), so they do not wrap in practice;
// a counter that goes back means the interface restarted and counts as
// nothing moved.
package netspeed

import (
	"sort"
	"time"
)

// Interface is one row of the system's interface table.
type Interface struct {
	// LUID identifies the interface across restarts of the app.
	LUID        uint64
	Alias       string
	Description string
	// Type is the IANA interface type.
	Type uint32
	Up   bool
	// Filter marks a filter driver's layer over another interface: it
	// repeats that interface's counters and is never counted.
	Filter bool
	// In and Out are the bytes received and sent since the interface
	// started.
	In, Out uint64
}

const typeSoftwareLoopback = 24

// candidate reports whether an interface can be the counted connection.
func (i Interface) candidate() bool {
	return i.Up && !i.Filter && i.Type != typeSoftwareLoopback
}

// Connections lists the interfaces that can be counted, the busiest first,
// for the menu that picks one: those that have moved some traffic, and
// the chosen one even before it has.
func Connections(rows []Interface, chosen string) []Interface {
	var out []Interface
	for _, r := range rows {
		if r.candidate() && (r.In+r.Out > 0 || r.Description == chosen) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].In+out[i].Out > out[j].In+out[j].Out })
	return out
}

// Select picks the counted interface: the one whose description is want
// when it is connected, else the busiest connected one. ok is false when no
// interface is connected.
func Select(rows []Interface, want string) (Interface, bool) {
	if want != "" {
		for _, r := range rows {
			if r.candidate() && r.Description == want {
				return r, true
			}
		}
	}
	var best Interface
	found := false
	for _, r := range rows {
		if r.candidate() && (!found || r.In+r.Out > best.In+best.Out) {
			best, found = r, true
		}
	}
	return best, found
}

// Reading is one step of the meter.
type Reading struct {
	// Interface is the counted connection; OK is false when there is none.
	Interface Interface
	OK        bool
	// UpSpeed and DownSpeed are bytes a second since the last reading; zero
	// on the first.
	UpSpeed, DownSpeed uint64
	// Sent and Received are the bytes moved since the last reading, to add
	// to today's traffic.
	Sent, Received uint64
}

type counters struct{ in, out uint64 }

// Meter remembers every interface's counters from one reading to the next,
// so that switching the counted connection keeps both speed and traffic
// right from the first reading after the switch.
type Meter struct {
	last map[uint64]counters
	at   time.Time
}

// Update takes the interface table read at now.
func (m *Meter) Update(rows []Interface, want string, now time.Time) Reading {
	prev, prevAt := m.last, m.at
	m.last = make(map[uint64]counters, len(rows))
	for _, r := range rows {
		m.last[r.LUID] = counters{r.In, r.Out}
	}
	m.at = now

	sel, ok := Select(rows, want)
	if !ok {
		return Reading{}
	}
	out := Reading{Interface: sel, OK: true}
	before, seen := prev[sel.LUID]
	if !seen || sel.In < before.in || sel.Out < before.out {
		return out
	}
	out.Received = sel.In - before.in
	out.Sent = sel.Out - before.out
	if seconds := now.Sub(prevAt).Seconds(); seconds > 0 {
		out.DownSpeed = uint64(float64(out.Received)/seconds + 0.5)
		out.UpSpeed = uint64(float64(out.Sent)/seconds + 0.5)
	}
	return out
}
