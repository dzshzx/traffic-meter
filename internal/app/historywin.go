//go:build windows

package app

import (
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// historyWindow 按天、周、月、季度或年列出历史流量（最新的排在最前），
// 每行附带一条相对列表最大值的比例柱状图。
type historyWindow struct {
	a                    *app
	win                  *mygo.Window
	state                *historyViewState
	lastVersion          uint64
	lastWeekStartsSunday bool
}

func newHistoryWindow(a *app) *historyWindow {
	// 先读版本号再取切片，确保两者之间若发生并发写入，下一次 refresh 仍能检测到新版本。
	ver := a.store.Version()
	h := &historyWindow{
		a: a,
		state: newHistoryViewState(
			a.store.Days(),
			a.settings.Period,
			a.settings.WeekStartsSunday,
		),
		lastVersion:          ver,
		lastWeekStartsSunday: a.settings.WeekStartsSunday,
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

// refresh 在历史数据或周起始日变化时同步快照信号；未变化时按 O(1) 版本号与本地影子值直接跳过，
// 避免空闲秒克隆天数切片、派发空帧请求，或在异步 Update 尚未出队时误判周起始日未变化。仅限主线程调用。
func (h *historyWindow) refresh() {
	ver := h.a.store.Version()
	weekStartsSunday := h.a.settings.WeekStartsSunday
	daysChanged := ver != h.lastVersion
	weekChanged := weekStartsSunday != h.lastWeekStartsSunday
	if !daysChanged && !weekChanged {
		return
	}
	var days []history.Day
	if daysChanged {
		days = h.a.store.Days()
	}
	h.lastVersion = ver
	h.lastWeekStartsSunday = weekStartsSunday
	h.win.Update(func() {
		if daysChanged {
			h.state.days.Set(days)
		}
		if weekChanged {
			h.state.weekStartsSunday.Set(weekStartsSunday)
		}
	})
}

func (h *historyWindow) view() {
	buildHistoryView(h.state, func(p history.Period) {
		if !p.Valid() {
			return
		}
		s := h.a.settings
		s.Period = p
		h.a.setSettings(s)
	})
}
