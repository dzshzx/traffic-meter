package netspeed

import (
	"testing"
	"time"
)

// rows is the shape of a real table: a Wi-Fi adapter with filter layers
// over it repeating its counters, a tunnel, loopback and a disconnected
// Ethernet port.
func rows(wifiIn, wifiOut uint64) []Interface {
	return []Interface{
		{LUID: 1, Description: "Software Loopback Interface 1", Type: 24, Up: true, In: 9e12, Out: 9e12},
		{LUID: 2, Description: "Intel(R) Wi-Fi 6 AX201 160MHz-QoS Packet Scheduler-0000", Type: 71, Up: true, Filter: true, In: wifiIn, Out: wifiOut},
		{LUID: 3, Description: "Tailscale Tunnel", Type: 53, Up: true, In: 2646182502, Out: 351037119},
		{LUID: 4, Description: "Intel(R) Wi-Fi 6 AX201 160MHz", Type: 71, Up: true, In: wifiIn, Out: wifiOut},
		{LUID: 5, Description: "Realtek Gaming 2.5GbE Family Controller", Type: 6, Up: false, In: 7e12},
	}
}

func TestSelectPicksTheBusiestConnectedInterface(t *testing.T) {
	got, ok := Select(rows(124956992577, 93895055093), "")
	if !ok || got.LUID != 4 {
		t.Fatalf("auto picked %+v", got)
	}
	got, ok = Select(rows(124956992577, 93895055093), "Tailscale Tunnel")
	if !ok || got.LUID != 3 {
		t.Fatalf("chosen picked %+v", got)
	}
	// A chosen connection that is gone falls back to the automatic pick.
	got, ok = Select(rows(1, 1), "Realtek Gaming 2.5GbE Family Controller")
	if !ok || got.LUID != 3 {
		t.Fatalf("fallback picked %+v", got)
	}
	if _, ok := Select(nil, ""); ok {
		t.Fatal("picked from nothing")
	}
}

func TestConnectionsListsCandidatesBusiestFirst(t *testing.T) {
	rs := append(rows(10, 10), Interface{LUID: 6, Description: "WAN Miniport (IP)", Type: 6, Up: true})
	got := Connections(rs, "")
	if len(got) != 2 || got[0].LUID != 3 || got[1].LUID != 4 {
		t.Fatalf("got %+v", got)
	}
	if got := Connections(rs, "WAN Miniport (IP)"); len(got) != 3 || got[2].LUID != 6 {
		t.Fatalf("the chosen idle connection: %+v", got)
	}
}

func TestMeter(t *testing.T) {
	var m Meter
	const in0, out0 = 9e11, 8e11
	t0 := time.Unix(1_700_000_000, 0)
	if r := m.Update(rows(in0, out0), "", t0); !r.OK || r.Interface.LUID != 4 || r.DownSpeed != 0 || r.Received != 0 {
		t.Fatalf("first reading %+v", r)
	}
	r := m.Update(rows(in0+21*1024, out0+14*1024), "", t0.Add(time.Second))
	if r.Received != 21*1024 || r.Sent != 14*1024 || r.DownSpeed != 21*1024 || r.UpSpeed != 14*1024 {
		t.Fatalf("second reading %+v", r)
	}
	// Two seconds for 4 KiB: 2 KiB a second; the traffic is all 4 KiB.
	r = m.Update(rows(in0+25*1024, out0+14*1024), "", t0.Add(3*time.Second))
	if r.Received != 4*1024 || r.DownSpeed != 2*1024 || r.UpSpeed != 0 {
		t.Fatalf("third reading %+v", r)
	}
	// The adapter restarted: its counters went back. Nothing is counted.
	r = m.Update(rows(in0-1, out0-1), "", t0.Add(4*time.Second))
	if r.Interface.LUID != 4 || r.Received != 0 || r.Sent != 0 || r.DownSpeed != 0 {
		t.Fatalf("after restart %+v", r)
	}
}

func TestMeterSwitchingConnectionsCountsFromTheFirstReading(t *testing.T) {
	var m Meter
	t0 := time.Unix(1_700_000_000, 0)
	m.Update(rows(9e11, 9e11), "", t0)
	r := m.Update(func() []Interface {
		rs := rows(9e11, 9e11)
		rs[2].In += 3000
		return rs
	}(), "Tailscale Tunnel", t0.Add(time.Second))
	if r.Interface.LUID != 3 || r.Received != 3000 || r.DownSpeed != 3000 {
		t.Fatalf("switched reading %+v", r)
	}
}
