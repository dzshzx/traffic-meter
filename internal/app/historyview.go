package app

import (
	"fmt"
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
	days             *ui.Signal[[]history.Day]
	period           *ui.Signal[int]
	weekStartsSunday *ui.Signal[bool]
}

func periodIndex(p history.Period) int {
	if i := slices.Index(history.Periods, p); i >= 0 {
		return i
	}
	return 0
}

func newHistoryViewState(days []history.Day, period history.Period, weekStartsSunday bool) *historyViewState {
	return &historyViewState{
		days:             ui.NewSignalFunc(slices.Clone(days), slices.Equal),
		period:           ui.NewSignal(periodIndex(period)),
		weekStartsSunday: ui.NewSignal(weekStartsSunday),
	}
}

var (
	historyToolbarStyle = s.Of(
		s.Align(s.Center),
		s.Gap(12),
	)
	historySummaryCardStyle = s.Of(
		miuixCardStyle,
		s.Padding(12, 16, 12, 16),
	)
	historySummaryTextStyle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.FontFeatures("tnum"),
	)
	historyTableCardStyle = s.Of(
		s.Grow(1),
		miuixCardStyle,
		s.Padding(8, 12, 10, 12),
	)
	historyCellPrimaryStyle = s.Of(
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	historyCellNumericStyle = s.Of(
		s.TextColor(miuixInkBody),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
	)
	historyBarStyle     = s.Of(s.Height(22), s.Grow(1))
	historyBarTextStyle = s.FontSize(13)
	historyBarFill      = s.LightDark(s.Palette.Accent.Alpha(float32(64)/255), s.Palette.Accent.Alpha(float32(96)/255))

	historyPeriodNames = func() []string {
		names := make([]string, len(history.Periods))
		for i, pr := range history.Periods {
			names[i] = pr.Name()
		}
		return names
	}()
)

func historySummary(days []history.Day) string {
	if len(days) == 0 {
		return "还没有记录"
	}
	var up, down uint64
	for _, d := range days {
		up += d.Up
		down += d.Down
	}
	return fmt.Sprintf("自 %s 起共 %d 天　上传 %s　下载 %s　合计 %s",
		days[0].Date, len(days), format.Amount(up), format.Amount(down), format.Amount(up+down))
}

// buildHistoryView 按 Miuix 风格绘制历史流量页面：顶部分段切换器与统计卡片，下方为表格卡片。
func buildHistoryView(st *historyViewState, onPeriodChange func(history.Period)) {
	applyMiuixTheme()
	rows := ui.NewMemoFunc(func() []history.Row {
		p := st.period.Get()
		if p < 0 || p >= len(history.Periods) {
			p = 0
		}
		period := history.Periods[p]
		weekStartsSunday := false
		if period == history.ByWeek {
			weekStartsSunday = st.weekStartsSunday.Get()
		}
		return history.Group(st.days.Get(), period, weekStartsSunday)
	}, slices.Equal)
	most := ui.NewMemo(func() uint64 {
		var m uint64
		for _, r := range rows.Get() {
			m = max(m, r.Total())
		}
		return m
	})
	summary := ui.NewMemo(func() string {
		return historySummary(st.days.Get())
	})
	ui.Column().Style(miuixPageStyle).Children(func() {
		ui.Row().Style(historyToolbarStyle).Children(func() {
			seg := miuixSegmented("汇总方式", st.period, historyPeriodNames...).Key("history-period")
			if onPeriodChange != nil {
				seg.OnChange(func() {
					if idx := st.period.Peek(); idx >= 0 && idx < len(history.Periods) {
						onPeriodChange(history.Periods[idx])
					}
				})
			}
			ui.Spacer()
		})
		ui.Row().Style(historySummaryCardStyle).Children(func() {
			ui.Text(summary).Style(historySummaryTextStyle)
		})
		ui.Column().Style(historyTableCardStyle).Children(func() {
			ui.Table(rows, func(r history.Row) string { return r.Label }, historyColumns, func(r history.Row, col int) {
				switch col {
				case 0:
					ui.Text(r.Label).Style(historyCellPrimaryStyle)
				case 1:
					ui.Text(format.Amount(r.Up)).Style(historyCellNumericStyle)
				case 2:
					ui.Text(format.Amount(r.Down)).Style(historyCellNumericStyle)
				case 3:
					drawHistoryBar(r, most)
				}
			}).Style(s.Grow(1))
		})
	})
}

func drawHistoryBar(r history.Row, most *ui.Memo[uint64]) {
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
		pt.Text(l, rect.X+6, rect.Y+(rect.H-l.Height)/2, pt.Theme().Text)
	})
	ui.Effect(func() {
		most.Get()
		bar.Repaint()
	})
}
