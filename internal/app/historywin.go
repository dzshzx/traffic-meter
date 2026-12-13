//go:build windows

package app

import (
	"slices"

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
		a: a,
		state: newHistoryViewState(
			a.store.Days(),
			slices.Index(history.Periods, a.settings.Period),
			a.settings.WeekStartsSunday,
		),
	}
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

// refresh 在历史数据或周起始日变化时同步快照信号；未变化时直接跳过，避免空闲秒派发空帧请求。仅限主线程调用。
func (h *historyWindow) refresh() {
	days := h.a.store.Days()
	weekStartsSunday := h.a.settings.WeekStartsSunday
	if slices.Equal(days, h.state.days.Peek()) && weekStartsSunday == h.state.weekStartsSunday.Peek() {
		return
	}
	h.win.Update(func() {
		h.state.days.Set(days)
		h.state.weekStartsSunday.Set(weekStartsSunday)
	})
}

func (h *historyWindow) view() {
	buildHistoryView(h.state, func(period int) {
		if period < 0 || period >= len(history.Periods) {
			return
		}
		h.a.setHistoryPeriod(history.Periods[period])
	})
}
