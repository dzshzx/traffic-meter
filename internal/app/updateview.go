package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// updatePhase 表示更新窗口的展示阶段。
type updatePhase uint8

const (
	updatePhaseAvailable updatePhase = iota
	updatePhaseDownloading
	updatePhaseVerifying
	updatePhaseInstalling
	updatePhaseError
)

// updateViewModel 保存更新窗口渲染所需的全部状态，与平台 API 解耦以便在 Linux 上做测试和预览。
type updateViewModel struct {
	CurrentVersion string
	LatestVersion  string
	PublishedAt    string
	Changelog      string
	Phase          updatePhase
	Progress       float32 // [0, 1]；小于 0 表示长度未知
	ProgressText   string
	ErrorText      string

	OnStart func()
	OnSkip  func()
	OnLater func()
}

func (m updateViewModel) busy() bool {
	return m.Phase == updatePhaseDownloading || m.Phase == updatePhaseVerifying || m.Phase == updatePhaseInstalling
}

const (
	updateWinWidth  = 440
	updateWinHeight = 400
)

func buildUpdateView(c *ui.Context, m *updateViewModel) {
	p := applyMiuixTheme(c)
	busy := m.busy()
	ui.Column(c).Fill().Background(p.surface).Padding(16).Gap(12).Children(func() {
		// Miuix 顶部版本信息卡片
		ui.Column(c).Radius(miuixCardRadius).Background(p.card).Padding(16, 18, 16, 18).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "发现新版本").FontSize(17).FontWeight(600).TextColor(p.ink).SingleLine()
				ver := "v" + m.LatestVersion
				if m.CurrentVersion != "" {
					ver = "v" + m.CurrentVersion + " → v" + m.LatestVersion
				}
				ui.Row(c).Padding(3, 10, 3, 10).Radius(999).Background(p.accentSoft).Children(func() {
					ui.Text(c, ver).FontSize(12).FontWeight(500).TextColor(p.accentText).FontFeatures("tnum").SingleLine()
				})
			})
			if m.PublishedAt != "" {
				ui.Text(c, "发布时间："+m.PublishedAt).FontSize(12).TextColor(p.inkMuted).FontFeatures("tnum").SingleLine()
			}
		})

		// Miuix 更新说明卡片（可滚动，确保底部按钮始终固定可见）
		notes := m.Changelog
		if notes == "" {
			notes = "暂无更新说明。"
		}
		ui.Column(c).Grow(1).Radius(miuixCardRadius).Background(p.card).Padding(14, 18, 14, 18).Gap(8).Children(func() {
			ui.Text(c, "更新内容").FontSize(12).FontWeight(500).TextColor(p.inkMuted).SingleLine()
			ui.Scroll(c.Key("update-notes")).Grow(1).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					ui.Text(c, notes).FontSize(13).LineHeight(1.6).TextColor(p.inkBody)
					if m.ErrorText != "" {
						ui.Text(c, m.ErrorText).FontSize(12).LineHeight(1.45).TextColor(p.danger)
					}
				})
			})
		})

		// 底部固定操作栏：Miuix 灰底圆角次按钮 + 固定宽度蓝底圆角主按钮
		ui.Row(c).Height(38).AlignItems(ui.Center).Gap(10).Children(func() {
			skipBtn := miuixSecondaryButton(c.Key("update-skip"), p, "跳过此版本", busy)
			if skipBtn.Clicked() && !busy && m.OnSkip != nil {
				m.OnSkip()
			}
			laterBtn := miuixSecondaryButton(c.Key("update-later"), p, "稍后", busy)
			if laterBtn.Clicked() && !busy && m.OnLater != nil {
				m.OnLater()
			}
			ui.Spacer(c)
			buildUpdatePrimaryButton(c, p, m, busy)
		})
	})
}

func buildUpdatePrimaryButton(c *ui.Context, p *miuixPalette, m *updateViewModel, busy bool) {
	label := updatePrimaryLabel(*m)
	btn := ui.ButtonBase(c.Key("update-primary")).Width(140).Height(38).Radius(miuixButtonRadius).
		Justify(ui.Center).AlignItems(ui.Center).Disabled(busy).DimDisabled(false).FocusRing(false).Label(label)
	bg := p.accent
	switch {
	case busy:
		bg = p.accentSoft
	case btn.Pressed():
		bg = p.accent.Mix(argb(0xFF000000), 0.14)
	case btn.Hovered():
		bg = p.accent.Mix(miuixWhite, 0.08)
	}
	btn.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(r, bg, miuixButtonRadius)
		if m.Phase == updatePhaseDownloading && m.Progress > 0 {
			w := r.W * min(max(m.Progress, 0), 1)
			if w < miuixButtonRadius*2 {
				w = min(r.W, miuixButtonRadius*2)
			}
			pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, p.accent, miuixButtonRadius)
		} else if m.Phase == updatePhaseVerifying || m.Phase == updatePhaseInstalling {
			pt.Fill(r, p.accent, miuixButtonRadius)
		}
	})
	textColor := miuixWhite
	if m.Phase == updatePhaseDownloading && m.Progress < 0.5 {
		textColor = p.accentText
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(textColor).FontFeatures("tnum").SingleLine()
	})
	if btn.Clicked() && !busy && m.OnStart != nil {
		m.OnStart()
	}
}

func updatePrimaryLabel(m updateViewModel) string {
	switch m.Phase {
	case updatePhaseDownloading:
		if m.ProgressText != "" {
			return fmt.Sprintf("下载中 %s", m.ProgressText)
		}
		return "下载中…"
	case updatePhaseVerifying:
		return "正在校验…"
	case updatePhaseInstalling:
		return "正在安装…"
	case updatePhaseError:
		return "重试下载"
	default:
		return "下载并安装"
	}
}
