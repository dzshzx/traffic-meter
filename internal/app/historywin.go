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

// historyWindow lists the traffic of each day, week, month, quarter or
// year, newest first, each with a bar against the largest in the list.
type historyWindow struct {
	a   *app
	win *mygo.Window

	period int
	list   ui.ListState
	rows   []history.Row
	most   uint64
	// summary says what the history holds: since when, how much.
	summary string
}

func newHistoryWindow(a *app) *historyWindow {
	h := &historyWindow{a: a, period: slices.Index(history.Periods, a.settings.Period)}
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

// refresh takes the latest traffic, today's included. Main thread only.
func (h *historyWindow) refresh() {
	h.recompute()
	h.win.Invalidate()
}

func (h *historyWindow) recompute() {
	days := h.a.store.Days()
	h.rows = history.Group(days, history.Periods[h.period], h.a.settings.WeekStartsSunday)
	h.most = 0
	for _, r := range h.rows {
		h.most = max(h.most, r.Total())
	}
	if len(days) == 0 {
		h.summary = "还没有记录"
		return
	}
	var up, down uint64
	for _, d := range days {
		up += d.Up
		down += d.Down
	}
	h.summary = fmt.Sprintf("自 %s 起共 %d 天　上传 %s　下载 %s　合计 %s",
		days[0].Date, len(days), format.Amount(up), format.Amount(down), format.Amount(up+down))
}

var historyColumns = []ui.TableColumn{
	{Title: "时间", Width: 170},
	{Title: "上传", Width: 96, Align: ui.End},
	{Title: "下载", Width: 96, Align: ui.End},
	{Title: "合计"},
}

func (h *historyWindow) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			names := make([]string, len(history.Periods))
			for i, p := range history.Periods {
				names[i] = p.Name()
			}
			if ui.Segmented(c, &h.period, names...).Label("汇总方式").Changed() {
				h.recompute()
				s := h.a.settings
				s.Period = history.Periods[h.period]
				h.a.setSettings(s)
			}
			ui.Spacer(c)
		})
		ui.Text(c, h.summary).TextColor(t.TextMuted).FontFeatures("tnum")
		ui.Table(c, &h.list, historyColumns, len(h.rows), func(row, col int) {
			r := h.rows[row]
			switch col {
			case 0:
				ui.Text(c, r.Label).SingleLine()
			case 1:
				ui.Text(c, format.Amount(r.Up)).FontFeatures("tnum").SingleLine()
			case 2:
				ui.Text(c, format.Amount(r.Down)).FontFeatures("tnum").SingleLine()
			case 3:
				h.bar(c, r)
			}
		}).Grow(1)
	})
}

// bar is the total with a bar behind it, as long against the column as
// the row's total against the largest in the list.
func (h *historyWindow) bar(c *ui.Context, r history.Row) {
	t := c.Theme()
	share := float32(0)
	if h.most > 0 {
		share = float32(float64(r.Total()) / float64(h.most))
	}
	fill := t.Accent
	fill.A = 70
	ink := t.Text
	label := format.Amount(r.Total())
	ui.Row(c).Height(20).Grow(1).Draw(func(pt *ui.Painter, rect ui.Rect) {
		if w := rect.W * share; w >= 1 {
			pt.Fill(ui.Rect{X: rect.X, Y: rect.Y + 2, W: w, H: rect.H - 4}, fill, 3)
		}
		s := ui.Span{Text: label, Size: 13, Color: ink}
		_, th := pt.MeasureText(0, s)
		pt.RichText(rect.X+6, rect.Y+(rect.H-th)/2, 0, s)
	})
}
