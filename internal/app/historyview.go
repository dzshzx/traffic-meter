package app

import (
	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/egoist/mygo/ui"
)

var historyColumns = []ui.TableColumn{
	{Title: "时间", Width: 166},
	{Title: "上传", Width: 94, Align: ui.End},
	{Title: "下载", Width: 94, Align: ui.End},
	{Title: "合计"},
}

type historyViewState struct {
	period  int
	list    ui.ListState
	rows    []history.Row
	most    uint64
	summary string
}

// buildHistoryView 按 Miuix 风格绘制历史流量页面：顶部分段切换器与统计卡片，下方为表格卡片。
func buildHistoryView(c *ui.Context, s *historyViewState, onPeriodChange func(int)) {
	p := applyMiuixTheme(c)
	ui.Column(c).Fill().Background(p.surface).Padding(16).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			names := make([]string, len(history.Periods))
			for i, pr := range history.Periods {
				names[i] = pr.Name()
			}
			if miuixSegmented(c, p, "history-period", "汇总方式", &s.period, names...) && onPeriodChange != nil {
				onPeriodChange(s.period)
			}
			ui.Spacer(c)
		})
		ui.Row(c).Radius(miuixCardRadius).Background(p.card).Padding(12, 16, 12, 16).Children(func() {
			ui.Text(c, s.summary).FontSize(13).TextColor(p.inkMuted).FontFeatures("tnum")
		})
		ui.Column(c).Grow(1).Radius(miuixCardRadius).Background(p.card).Padding(8, 12, 10, 12).Children(func() {
			ui.Table(c, &s.list, historyColumns, len(s.rows), func(row, col int) {
				r := s.rows[row]
				switch col {
				case 0:
					ui.Text(c, r.Label).TextColor(p.ink).SingleLine()
				case 1:
					ui.Text(c, format.Amount(r.Up)).TextColor(p.inkBody).FontFeatures("tnum").SingleLine()
				case 2:
					ui.Text(c, format.Amount(r.Down)).TextColor(p.inkBody).FontFeatures("tnum").SingleLine()
				case 3:
					drawHistoryBar(c, p, r, s.most)
				}
			}).Grow(1)
		})
	})
}

func drawHistoryBar(c *ui.Context, p *miuixPalette, r history.Row, most uint64) {
	share := float32(0)
	if most > 0 {
		share = float32(float64(r.Total()) / float64(most))
	}
	fill := p.accent
	fill.A = 64
	if p.dark {
		fill.A = 96
	}
	ink := p.ink
	label := format.Amount(r.Total())
	ui.Row(c).Height(22).Grow(1).Draw(func(pt *ui.Painter, rect ui.Rect) {
		if w := rect.W * share; w >= 1 {
			pt.Fill(ui.Rect{X: rect.X, Y: rect.Y + 2, W: w, H: rect.H - 4}, fill, 5)
		}
		sp := ui.Span{Text: label, Size: 13, Color: ink}
		_, th := pt.MeasureText(0, sp)
		pt.RichText(rect.X+6, rect.Y+(rect.H-th)/2, 0, sp)
	})
}
