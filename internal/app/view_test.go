package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/netspeed"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/strip"
)

func sample() snapshot {
	return snapshot{
		net: netspeed.Reading{
			OK:        true,
			Interface: netspeed.Interface{Alias: "WLAN", Description: "Intel(R) Wi-Fi 6 AX201 160MHz"},
			UpSpeed:   21 * 1024, DownSpeed: 14 * 1024,
		},
		hw: sensors.Reading{
			CPUTemp:    sensors.Value{V: 51.5, OK: true},
			CPUTempMax: sensors.Value{V: 60, OK: true},
			GPUTemp:    sensors.Value{Reason: "没有显卡报告温度"},
			CPUFreq:    sensors.Value{V: 4.594, OK: true},
			CPUUsage:   sensors.Value{V: 12.2, OK: true},
			MemUsed:    4983 * (1 << 30) / 100, MemTotal: 64 << 30, MemOK: true,
		},
		today: history.Day{Up: 3 << 30, Down: 5 << 30},
	}
}

func TestValues(t *testing.T) {
	v := values(sample())
	want := map[strip.Item]string{
		strip.Up: "21K/s", strip.Down: "14K/s", strip.CPUTemp: "51°C", strip.GPUTemp: "--°C",
		strip.Memory: "49.83GB", strip.CPUFreq: "4.59GHz", strip.CPUUsage: "12%", strip.Today: "8.00GB",
	}
	for k, w := range want {
		if v[k] != w {
			t.Errorf("%s: %q, want %q", k, v[k], w)
		}
	}
}

func TestTooltip(t *testing.T) {
	got := tooltip(sample())
	for _, line := range []string{
		"今日流量：8.00 GB（上传 3.00 GB / 下载 5.00 GB）",
		"网络连接：WLAN（Intel(R) Wi-Fi 6 AX201 160MHz）",
		"CPU 温度：平均 51°C，最高 60°C",
		"显卡温度：--（没有显卡报告温度）",
		"内存：49.83 GB / 64.00 GB（78%）",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("tooltip lacks %q:\n%s", line, got)
		}
	}
	s := sample()
	s.net = netspeed.Reading{}
	if !strings.Contains(tooltip(s), "没有已连接的网络") {
		t.Error("no connection not said")
	}
}

func TestAppIcon(t *testing.T) {
	b := AppIcon(64)
	if len(b) < 100 || string(b[1:4]) != "PNG" {
		t.Fatalf("icon %d bytes", len(b))
	}
	if &AppIcon(64)[0] != &b[0] {
		t.Fatal("icon drawn twice")
	}
	if dir := os.Getenv("TRAFFICMETER_PREVIEW_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "icon.png"), AppIcon(256), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
