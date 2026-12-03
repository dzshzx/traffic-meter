//go:build windows

package app

import (
	"fmt"
	"slices"

	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// historyWindow 按天、周、月、季度或年列出历史流量（最新的排在最前），
// 每行附带一条相对列表最大值的比例柱状图。
type historyWindow struct {
	a     *app
	win   *mygo.Window
	state historyViewState
}

func newHistoryWindow(a *app) *historyWindow {
	h := &historyWindow{a: a, state: historyViewState{period: slices.Index(history.Periods, a.settings.Period)}}
	h.recompute()
	h.win = mygo.NewWindow(mygo.WindowOptions{
		Title:          "历史流量 - Traffic Meter",
		Content:        ui.View(h.view),
		Width:          640,
		Height:         560,
		UseContentSize: true,
	})
	_ = h.win.SetIcon(AppIcon(256))
	h.win.OnClose(func(*mygo.CloseEvent) { a.historyClosed() })
	return h
}

func (h *historyWindow) show() {
	h.win.Show()
	if h.win.IsMinimized() {
		h.win.Restore()
	}
	h.win.Focus()
}

// refresh 取含今日在内的最新流量刷新列表。仅限主线程调用。
func (h *historyWindow) refresh() {
	h.recompute()
	h.win.Invalidate()
}

func (h *historyWindow) recompute() {
	days := h.a.store.Days()
	h.state.rows = history.Group(days, history.Periods[h.state.period], h.a.settings.WeekStartsSunday)
	h.state.most = 0
	for _, r := range h.state.rows {
		h.state.most = max(h.state.most, r.Total())
	}
	if len(days) == 0 {
		h.state.summary = "还没有记录"
		return
	}
	var up, down uint64
	for _, d := range days {
		up += d.Up
		down += d.Down
	}
	h.state.summary = fmt.Sprintf("自 %s 起共 %d 天　上传 %s　下载 %s　合计 %s",
		days[0].Date, len(days), format.Amount(up), format.Amount(down), format.Amount(up+down))
}

func (h *historyWindow) view(c *ui.Context) {
	buildHistoryView(c, &h.state, func(period int) {
		h.state.period = period
		h.recompute()
		s := h.a.settings
		s.Period = history.Periods[period]
		h.a.setSettings(s)
	})
}
