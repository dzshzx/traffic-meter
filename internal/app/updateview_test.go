package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/egoist/mygo/ui"
)

func assertCleanGraph(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Fatalf("owned writes: %v", ow)
	}
}

func TestMiuixViewsAndPreviews(t *testing.T) {
	sampleAvailable := updateViewState{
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
		m    updateViewState
	}{
		{"available", sampleAvailable},
		{"downloading", sampleDownloading},
	} {
		for _, dark := range []bool{false, true} {
			state := ui.NewSignal(tc.m)
			tt := ui.NewTesterWith(func() { buildUpdateView(state, updateActions{}) },
				updateWinWidth, updateWinHeight, ui.TesterOptions{Dark: dark})
			tt.SetScale(1.75)
			tt.Frame()
			if !tt.HasText("发现新版本") {
				t.Fatalf("%s: missing title", tc.name)
			}
			savePreview(t, "update-"+tc.name, dark, tt)
			assertCleanGraph(t, tt)
			tt.Close()
		}
	}

	histRows := []history.Row{
		{Label: "2026-12-03", Up: 3 << 30, Down: 9 << 30},
		{Label: "2026-12-02", Up: 2 << 30, Down: 16 << 30},
		{Label: "2026-12-01", Up: 1 << 30, Down: 7 << 30},
		{Label: "2026-11-30", Up: 4 << 30, Down: 11 << 30},
	}
	for _, dark := range []bool{false, true} {
		st := newHistoryViewState(0)
		st.summary.Set("自 2026-11-01 起共 33 天　上传 42.60 GB　下载 198.40 GB　合计 241.00 GB")
		st.most.Set(18 << 30)
		st.rows.Set(histRows)
		tt := ui.NewTesterWith(func() { buildHistoryView(st, nil) },
			640, 560, ui.TesterOptions{Dark: dark})
		tt.SetScale(1.75)
		tt.Frame()
		if !tt.HasText("2026-12-03") {
			t.Fatal("history: missing row")
		}
		savePreview(t, "history", dark, tt)
		assertCleanGraph(t, tt)
		tt.Close()
	}
}

func TestUpdateViewReactiveSignals(t *testing.T) {
	state := ui.NewSignal(updateViewState{
		CurrentVersion: "0.1.0",
		LatestVersion:  "0.2.0",
		PublishedAt:    "2026-12-03 16:00",
		Changelog:      "更新日志",
		Phase:          updatePhaseAvailable,
	})
	var starts, skips, laters int
	tt := ui.NewTester(func() {
		buildUpdateView(state, updateActions{
			OnStart: func() { starts++ },
			OnSkip:  func() { skips++ },
			OnLater: func() { laters++ },
		})
	}, updateWinWidth, updateWinHeight)
	t.Cleanup(tt.Close)

	if err := tt.Click("跳过此版本"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("下载并安装"); err != nil {
		t.Fatal(err)
	}
	if starts != 1 || skips != 1 || laters != 1 {
		t.Fatalf("unexpected clicks: starts=%d skips=%d laters=%d", starts, skips, laters)
	}

	// 进入下载阶段：按钮文字更新且次按钮禁用
	next := state.Peek()
	next.Phase = updatePhaseDownloading
	next.Progress = 0.25
	next.ProgressText = "25%"
	state.Set(next)
	tt.Frame()
	if !tt.HasText("下载中 25%") {
		t.Fatalf("missing downloading progress, got %q", tt.Texts())
	}
	_ = tt.Click("跳过此版本")
	_ = tt.Click("稍后")
	_ = tt.Click("下载中 25%")
	if starts != 1 || skips != 1 || laters != 1 {
		t.Fatalf("disabled buttons clicked while downloading: starts=%d skips=%d laters=%d", starts, skips, laters)
	}

	// 校验与安装阶段
	next.Phase = updatePhaseVerifying
	next.Progress = 1
	next.ProgressText = "100%"
	state.Set(next)
	tt.Frame()
	if !tt.HasText("正在校验…") {
		t.Fatalf("missing verifying label, got %q", tt.Texts())
	}

	next.Phase = updatePhaseInstalling
	state.Set(next)
	tt.Frame()
	if !tt.HasText("正在安装…") {
		t.Fatalf("missing installing label, got %q", tt.Texts())
	}

	// 下载/安装失败：展示错误提示并允许重试；同时验证条件分支与主题切换
	next.Phase = updatePhaseError
	next.ErrorText = "校验失败"
	next.PublishedAt = ""
	next.Changelog = ""
	state.Set(next)
	tt.Frame()
	if !tt.HasText("校验失败") || !tt.HasText("重试下载") || !tt.HasText("暂无更新说明。") {
		t.Fatalf("missing error state texts, got %q", tt.Texts())
	}
	if tt.HasText("发布时间：") {
		t.Fatalf("expected published time to hide when empty, got %q", tt.Texts())
	}
	if err := tt.Click("重试下载"); err != nil {
		t.Fatal(err)
	}
	if starts != 2 {
		t.Fatalf("retry click not triggered: starts=%d", starts)
	}

	tt.SetDark(true)
	tt.SetDark(false)
	assertCleanGraph(t, tt)
}

func TestHistoryViewReactiveSignals(t *testing.T) {
	st := newHistoryViewState(0)
	st.summary.Set("自 2026-12-01 起共 2 天　上传 1.00 GB　下载 2.00 GB　合计 3.00 GB")
	st.most.Set(2 << 30)
	st.rows.Set([]history.Row{
		{Label: "2026-12-02", Up: 1 << 30, Down: 1 << 30},
		{Label: "2026-12-01", Up: 0, Down: 1 << 30},
	})

	var periods []int
	tt := ui.NewTester(func() {
		buildHistoryView(st, func(p int) {
			periods = append(periods, p)
			st.summary.Set("按周汇总")
			st.most.Set(5 << 30)
			st.rows.Set([]history.Row{
				{Label: "2026/第 49 周", Up: 2 << 30, Down: 3 << 30},
			})
		})
	}, 640, 560)
	t.Cleanup(tt.Close)

	if err := tt.Click("周"); err != nil {
		t.Fatal(err)
	}
	if len(periods) != 1 || periods[0] != 1 {
		t.Fatalf("unexpected period changes: %v", periods)
	}
	if !tt.HasText("按周汇总") || !tt.HasText("2026/第 49 周") || !tt.HasText("5.00 GB") {
		t.Fatalf("missing updated weekly rows, got %q", tt.Texts())
	}

	// 模拟后台每秒刷新今日流量与最大值
	st.summary.Set("按周汇总（已更新）")
	st.most.Set(8 << 30)
	st.rows.Set([]history.Row{
		{Label: "2026/第 49 周", Up: 3 << 30, Down: 5 << 30},
	})
	tt.Frame()
	if !tt.HasText("按周汇总（已更新）") || !tt.HasText("8.00 GB") {
		t.Fatalf("missing refreshed row, got %q", tt.Texts())
	}

	tt.SetDark(true)
	tt.SetDark(false)
	assertCleanGraph(t, tt)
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
