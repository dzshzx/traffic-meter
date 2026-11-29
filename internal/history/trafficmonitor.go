package history

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// ReadTrafficMonitor 按 TrafficMonitor 的解析规则将 history_traffic.dat 解析为按日期升序排列的记录。
// 首行（"lines: ..."）为行数记录，直接跳过；其后每行格式为 "YYYY/MM/DD up/down"（单位为 1024 字节 KB）。
// 若日期后缺少斜杠，说明来自仅记录总量的旧版文件，TrafficMonitor 会将其整体计入接收流量。
// 过短、日期无效或流量为零的行会被跳过，同一天出现多次则累加合并。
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
