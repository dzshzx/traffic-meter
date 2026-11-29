// Package netspeed 将系统网卡计数器转换为单个统计连接的上传/下载速率及今日流量增量。
// 连接选择沿用 TrafficMonitor 规则：若用户指定了连接且该连接已连接则选用它，
// 否则自动选择自启动以来收发总字节数最多的已连接网卡（即承载互联网流量的连接）。
//
// 计数器来自 64 位接口（GetIfTable2），实际使用中不会回绕；若计数器数值回退，
// 说明网卡已重启，该次采样计为零增量。
package netspeed

import (
	"sort"
	"time"
)

// Interface 表示系统网卡表中的一行记录。
type Interface struct {
	// LUID 用于在程序重启之间持久标识网卡。
	LUID        uint64
	Alias       string
	Description string
	// Type 为 IANA 接口类型编码。
	Type uint32
	Up   bool
	// Filter 标记叠加在物理网卡之上的过滤驱动层：它会重复上报底层网卡的计数器，不参与统计。
	Filter bool
	// In 与 Out 分别为网卡启动以来的累计接收与发送字节数。
	In, Out uint64
}

const typeSoftwareLoopback = 24

// candidate 报告网卡是否可作为统计连接候选。
func (i Interface) candidate() bool {
	return i.Up && !i.Filter && i.Type != typeSoftwareLoopback
}

// Connections 列出可参与统计的连接供选择菜单展示（总流量最大的排在最前）：
// 包含已产生流量的候选连接，以及尚未产生流量但已被用户选中的连接。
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

// Select 选定要统计的网卡：若描述为 want 的网卡已连接则优先返回它，
// 否则返回流量最大的已连接网卡；没有任何已连接网卡时 ok 为 false。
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

// Reading 表示一次流量采样结果。
type Reading struct {
	// Interface 为本次统计的连接；无可用连接时 OK 为 false。
	Interface Interface
	OK        bool
	// UpSpeed 与 DownSpeed 为距上次采样的每秒字节速率；首次采样时为零。
	UpSpeed, DownSpeed uint64
	// Sent 与 Received 为距上次采样新增的字节数，用于累加今日流量。
	Sent, Received uint64
}

type counters struct{ in, out uint64 }

// Meter 在相邻采样间记录每块网卡的计数器快照，以确保切换统计连接后，
// 从切换后的第一次读数起即可得到准确的速率与流量增量。
type Meter struct {
	last map[uint64]counters
	at   time.Time
}

// Update 根据时刻 now 读取的网卡表计算本次采样结果。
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
