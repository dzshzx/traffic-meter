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
	state *historyViewState
}

func newHistoryWindow(a *app) *historyWindow {
	h := &historyWindow{
		a:     a,
		state: newHistoryViewState(slices.Index(history.Periods, a.settings.Period)),
	}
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
	h.win.Update(h.recompute)
}

func (h *historyWindow) recompute() {
	days := h.a.store.Days()
	rows := history.Group(days, history.Periods[h.state.period.Peek()], h.a.settings.WeekStartsSunday)
	var most uint64
	for _, r := range rows {
		most = max(most, r.Total())
	}
	summary := "还没有记录"
	if len(days) > 0 {
		var up, down uint64
		for _, d := range days {
			up += d.Up
			down += d.Down
		}
		summary = fmt.Sprintf("自 %s 起共 %d 天　上传 %s　下载 %s　合计 %s",
			days[0].Date, len(days), format.Amount(up), format.Amount(down), format.Amount(up+down))
	}
	h.state.rows.Set(rows)
	h.state.most.Set(most)
	h.state.summary.Set(summary)
}

func (h *historyWindow) view() {
	buildHistoryView(h.state, func(period int) {
		s := h.a.settings
		s.Period = history.Periods[period]
		h.a.setSettings(s)
		h.recompute()
	})
}
