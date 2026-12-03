package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/egoist/mygo/ui"
)

func TestMiuixViewsAndPreviews(t *testing.T) {
	sampleAvailable := updateViewModel{
		CurrentVersion: "0.1.0",
		LatestVersion:  "0.2.0",
		PublishedAt:    "2026-12-03 16:00",
		Changelog:      "主要更新：\n• 新增应用内自动与手动检查更新，支持多源下载与 SHA-256 校验\n• 界面升级为 Miuix 风格（浅色灰白卡片 / 深色纯黑卡片）\n• 优化任务栏状态条与历史流量统计细节",
		Phase:          updatePhaseAvailable,
	}
	sampleDownloading := sampleAvailable
	sampleDownloading.Phase = updatePhaseDownloading
	sampleDownloading.Progress = 0.62
	sampleDownloading.ProgressText = "62%"

	for _, tc := range []struct {
		name string
		m    updateViewModel
	}{
		{"available", sampleAvailable},
		{"downloading", sampleDownloading},
	} {
		for _, dark := range []bool{false, true} {
			m := tc.m
			tt := ui.NewTesterWith(func(c *ui.Context) { buildUpdateView(c, &m) },
				updateWinWidth, updateWinHeight, ui.TesterOptions{Dark: dark})
			tt.SetScale(1.75)
			tt.Frame()
			if !tt.HasText("发现新版本") {
				t.Fatalf("%s: missing title", tc.name)
			}
			savePreview(t, "update-"+tc.name, dark, tt)
		}
	}

	hist := historyViewState{
		period:  0,
		summary: "自 2026-11-01 起共 33 天　上传 42.60 GB　下载 198.40 GB　合计 241.00 GB",
		most:    18 << 30,
		rows: []history.Row{
			{Label: "2026-12-03", Up: 3 << 30, Down: 9 << 30},
			{Label: "2026-12-02", Up: 2 << 30, Down: 16 << 30},
			{Label: "2026-12-01", Up: 1 << 30, Down: 7 << 30},
			{Label: "2026-11-30", Up: 4 << 30, Down: 11 << 30},
		},
	}
	for _, dark := range []bool{false, true} {
		s := hist
		tt := ui.NewTesterWith(func(c *ui.Context) { buildHistoryView(c, &s, nil) },
			640, 560, ui.TesterOptions{Dark: dark})
		tt.SetScale(1.75)
		tt.Frame()
		savePreview(t, "history", dark, tt)
	}
}

func savePreview(t *testing.T, name string, dark bool, tt *ui.Tester) {
	t.Helper()
	dir := os.Getenv("TRAFFICMETER_PREVIEW_DIR")
	if dir == "" {
		return
	}
	mode := "light"
	if dark {
		mode = "dark"
	}
	f, err := os.Create(filepath.Join(dir, name+"-"+mode+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
