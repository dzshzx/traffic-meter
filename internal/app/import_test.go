package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/netspeed"
)

func TestImportInto(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history_traffic.dat")
	data := "lines: \"2\"\r\n2026/11/20 10/20\r\n2026/11/19 1/2\r\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s := history.New()
	r, err := importInto(s, path)
	if err != nil || r.Added != 2 || len(s.Days()) != 2 {
		t.Fatalf("import %+v %v", r, err)
	}
	if describeMerge(r) != "新增 2 天，更新 0 天，0 天已有不变" {
		t.Fatal(describeMerge(r))
	}
	if e := importedEvent(path, r); e != "已从 "+path+" 导入 TrafficMonitor 历史流量：新增 2 天，更新 0 天，0 天已有不变" {
		t.Fatal(e)
	}
	if r, _ := importInto(s, path); r.Kept != 2 {
		t.Fatalf("second import %+v", r)
	}
	empty := filepath.Join(dir, "empty.dat")
	if err := os.WriteFile(empty, []byte("lines: \"0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := importInto(s, empty); err == nil {
		t.Fatal("an empty file imported")
	}
	if _, err := importInto(s, filepath.Join(dir, "missing.dat")); err == nil {
		t.Fatal("a missing file imported")
	}
}

func TestEventLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "events.log")
	l := openEventLog(path)
	l.add("first")
	l.add("second")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "  first") || !strings.HasSuffix(lines[1], "  second") {
		t.Fatalf("log %q", data)
	}
}

func TestConnectionChoices(t *testing.T) {
	wifi := netspeed.Interface{Alias: "WLAN", Description: "Intel(R) Wi-Fi 6 AX201 160MHz"}
	tun := netspeed.Interface{Alias: "Tailscale", Description: "Tailscale Tunnel"}
	s := snapshot{net: netspeed.Reading{OK: true, Interface: wifi}, conns: []netspeed.Interface{wifi, tun}}
	got := connectionChoices(s, "")
	want := []connectionChoice{
		{"", "自动选择（当前：WLAN（Intel(R) Wi-Fi 6 AX201 160MHz））", true},
		{wifi.Description, "WLAN（Intel(R) Wi-Fi 6 AX201 160MHz）", false},
		{tun.Description, "Tailscale（Tailscale Tunnel）", false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("auto: %+v", got)
	}
	got = connectionChoices(s, "Realtek Gaming 2.5GbE Family Controller")
	if len(got) != 4 || got[0].checked || !got[3].checked || got[3].label != "Realtek Gaming 2.5GbE Family Controller（未连接）" {
		t.Fatalf("chosen but gone: %+v", got)
	}
}
