package history

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// ReadTrafficMonitor parses TrafficMonitor's history_traffic.dat into days,
// oldest first, with the rules TrafficMonitor reads it by. The first line
// ("lines: ...") is a count and is skipped. Each line after it is
// "YYYY/MM/DD up/down" in kilobytes of 1024 bytes; a line without the slash
// after the date is from versions that kept one total, which TrafficMonitor
// counts as received. Lines too short, with an impossible date or with no
// traffic are skipped, and days that appear twice are added up.
func ReadTrafficMonitor(r io.Reader) ([]Day, error) {
	s := New()
	sc := bufio.NewScanner(r)
	sc.Scan()
	for sc.Scan() {
		if d, ok := parseTrafficMonitorLine(strings.TrimRight(sc.Text(), "\r")); ok {
			s.Add(d.Date, d.Up, d.Down)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return s.Days(), nil
}

func parseTrafficMonitorLine(line string) (Day, bool) {
	if len(line) < 12 {
		return Day{}, false
	}
	year, err1 := strconv.Atoi(line[0:4])
	month, err2 := strconv.Atoi(line[5:7])
	day, err3 := strconv.Atoi(line[8:10])
	date := Date{year, time.Month(month), day}
	if err1 != nil || err2 != nil || err3 != nil || !date.valid() {
		return Day{}, false
	}
	rest := strings.TrimSpace(line[11:])
	var upKB, downKB uint64
	if up, down, split := strings.Cut(rest, "/"); split {
		upKB, err1 = strconv.ParseUint(strings.TrimSpace(up), 10, 64)
		downKB, err2 = strconv.ParseUint(strings.TrimSpace(down), 10, 64)
	} else {
		downKB, err2 = strconv.ParseUint(rest, 10, 64)
	}
	if err1 != nil || err2 != nil || upKB+downKB == 0 {
		return Day{}, false
	}
	return Day{Date: date, Up: upKB * 1024, Down: downKB * 1024}, true
}
