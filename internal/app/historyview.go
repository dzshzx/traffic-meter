package app

import (
	"slices"

	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var historyColumns = []ui.TableColumn{
	{Title: "时间", Width: 166},
	{Title: "上传", Width: 94, Align: s.End},
	{Title: "下载", Width: 94, Align: s.End},
	{Title: "合计"},
}

type historyViewState struct {
	period  *ui.Signal[int]
	rows    *ui.Signal[[]history.Row]
	most    *ui.Signal[uint64]
	summary *ui.Signal[string]
}

func newHistoryViewState(period int) *historyViewState {
	return &historyViewState{
		period:  ui.NewSignal(period),
		rows:    ui.NewSignalFunc([]history.Row(nil), slices.Equal),
		most:    ui.NewSignal(uint64(0)),
		summary: ui.NewSignal(""),
	}
}

var (
	historyPageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(miuixSurface),
		s.Padding(16),
		s.Gap(12),
	)
	historyToolbarStyle = s.Of(
		s.Align(s.Center),
		s.Gap(12),
	)
	historySummaryCardStyle = s.Of(
		s.Radius(miuixCardRadius),
		s.Background(miuixCard),
		s.Padding(12, 16, 12, 16),
	)
	historySummaryTextStyle = s.Of(
		s.FontSize(13),
		s.TextColor(miuixInkMuted),
		s.FontFeatures("tnum"),
	)
	historyTableCardStyle = s.Of(
		s.Grow(1),
		s.Radius(miuixCardRadius),
		s.Background(miuixCard),
		s.Padding(8, 12, 10, 12),
	)
	historyCellPrimaryStyle = s.Of(
		s.TextColor(miuixInk),
		s.SingleLine(true),
	)
	historyCellNumericStyle = s.Of(
		s.TextColor(miuixInkBody),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
	)
	historyBarStyle     = s.Of(s.Height(22), s.Grow(1))
	historyBarTextStyle = s.FontSize(13)
	historyBarFill      = s.LightDark(miuixLight.accent.Alpha(float32(64)/255), miuixDark.accent.Alpha(float32(96)/255))

	historyPeriodNames = func() []string {
		names := make([]string, len(history.Periods))
		for i, pr := range history.Periods {
			names[i] = pr.Name()
		}
		return names
	}()
)

// buildHistoryView 按 Miuix 风格绘制历史流量页面：顶部分段切换器与统计卡片，下方为表格卡片。
func buildHistoryView(st *historyViewState, onPeriodChange func(int)) {
	applyMiuixTheme()
	ui.Column().Style(historyPageStyle).Children(func() {
		ui.Row().Style(historyToolbarStyle).Children(func() {
			seg := miuixSegmented("汇总方式", st.period, historyPeriodNames...).Key("history-period")
			if onPeriodChange != nil {
				seg.OnChange(func() {
					onPeriodChange(st.period.Peek())
				})
			}
			ui.Spacer()
		})
		ui.Row().Style(historySummaryCardStyle).Children(func() {
			ui.Text(st.summary).Style(historySummaryTextStyle)
		})
		ui.Column().Style(historyTableCardStyle).Children(func() {
			ui.Table(st.rows, func(r history.Row) string { return r.Label }, historyColumns, func(r history.Row, col int) {
				switch col {
				case 0:
					ui.Text(r.Label).Style(historyCellPrimaryStyle)
				case 1:
					ui.Text(format.Amount(r.Up)).Style(historyCellNumericStyle)
				case 2:
					ui.Text(format.Amount(r.Down)).Style(historyCellNumericStyle)
				case 3:
					drawHistoryBar(r, st.most)
				}
			}).Style(s.Grow(1))
		})
	})
}

func drawHistoryBar(r history.Row, most *ui.Signal[uint64]) {
	total := r.Total()
	label := format.Amount(total)
	bar := ui.Row().Label(label).Style(historyBarStyle)
	bar.Draw(func(pt *ui.Painter, rect ui.Rect) {
		if m := most.Peek(); m > 0 {
			share := float32(float64(total) / float64(m))
			if w := rect.W * share; w >= 1 {
				pt.Fill(ui.Rect{X: rect.X, Y: rect.Y + 2, W: w, H: rect.H - 4}, historyBarFill, 5)
			}
		}
		l := pt.ShapeText(label, historyBarTextStyle, 0)
		pt.Text(l, rect.X+6, rect.Y+(rect.H-l.Height)/2, miuixInk)
	})
	ui.Effect(func() {
		most.Get()
		bar.Repaint()
	})
}
