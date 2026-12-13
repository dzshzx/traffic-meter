package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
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

// updateViewState 保存更新窗口渲染所需的全部状态，与平台 API 解耦以便在 Linux 上做测试和预览。
type updateViewState struct {
	CurrentVersion string
	LatestVersion  string
	PublishedAt    string
	Changelog      string
	Phase          updatePhase
	Progress       float32 // [0, 1]；小于 0 表示长度未知
	ProgressText   string
	ErrorText      string
}

// updateActions 定义更新窗口底部的交互回调。
type updateActions struct {
	OnStart func()
	OnSkip  func()
	OnLater func()
}

func (m updateViewState) busy() bool {
	return m.Phase == updatePhaseDownloading || m.Phase == updatePhaseVerifying || m.Phase == updatePhaseInstalling
}

const (
	updateWinWidth  = 440
	updateWinHeight = 400
)

var (
	miuixAccentHover   = miuixAccent.Mix(miuixWhite, 0.08)
	miuixAccentPressed = miuixAccent.Mix(argb(0xFF000000), 0.14)

	updatePageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(miuixSurface),
		s.Padding(16),
		s.Gap(12),
	)
	updateInfoCardStyle = s.Of(
		s.Radius(miuixCardRadius),
		s.Background(miuixCard),
		s.Padding(16, 18, 16, 18),
		s.Gap(6),
	)
	updateHeaderRowStyle = s.Of(
		s.Align(s.Center),
		s.Gap(8),
	)
	updateTitleTextStyle = s.Of(
		s.FontSize(17),
		s.FontWeight(s.Semibold),
		s.TextColor(miuixInk),
		s.SingleLine(true),
	)
	updateBadgeStyle = s.Of(
		s.Padding(3, 10, 3, 10),
		s.Radius(999),
		s.Background(miuixAccentSoft),
	)
	updateBadgeTextStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(miuixAccentText),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
	)
	updateMutedTextStyle = s.Of(
		s.FontSize(12),
		s.TextColor(miuixInkMuted),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
	)
	updateNotesCardStyle = s.Of(
		s.Grow(1),
		s.Radius(miuixCardRadius),
		s.Background(miuixCard),
		s.Padding(14, 18, 14, 18),
		s.Gap(8),
	)
	updateSectionTitleStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(miuixInkMuted),
		s.SingleLine(true),
	)
	updateNotesTextStyle = s.Of(
		s.FontSize(13),
		s.LineHeight(1.6),
		s.TextColor(miuixInkBody),
	)
	updateErrorTextStyle = s.Of(
		s.FontSize(12),
		s.LineHeight(1.45),
		s.TextColor(miuixDanger),
	)
	updateFooterStyle = s.Of(
		s.Height(38),
		s.Align(s.Center),
		s.Gap(10),
	)
	updatePrimaryBtnStyle = s.Of(
		s.Width(140),
		s.Height(38),
		s.Radius(miuixButtonRadius),
		s.Justify(s.Center),
		s.Align(s.Center),
	)
	updatePrimaryTextStyle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
	)
)

func buildUpdateView(state *ui.Signal[updateViewState], actions updateActions) {
	applyMiuixTheme()
	busy := ui.NewMemo(func() bool { return state.Get().busy() })
	ui.Column().Style(updatePageStyle).Children(func() {
		// Miuix 顶部版本信息卡片
		ui.Column().Style(updateInfoCardStyle).Children(func() {
			ui.Row().Style(updateHeaderRowStyle).Children(func() {
				ui.Text("发现新版本").Style(updateTitleTextStyle)
				ui.Row().Style(updateBadgeStyle).Children(func() {
					ui.Text(func() string {
						m := state.Get()
						if m.CurrentVersion != "" {
							return "v" + m.CurrentVersion + " → v" + m.LatestVersion
						}
						return "v" + m.LatestVersion
					}).Style(updateBadgeTextStyle)
				})
			})
			ui.Show(func() bool { return state.Get().PublishedAt != "" }, func() {
				ui.Text(func() string { return "发布时间：" + state.Get().PublishedAt }).Style(updateMutedTextStyle)
			})
		})

		// Miuix 更新说明卡片（可滚动，确保底部按钮始终固定可见）
		ui.Column().Style(updateNotesCardStyle).Children(func() {
			ui.Text("更新内容").Style(updateSectionTitleStyle)
			ui.ScrollView().Key("update-notes").Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(func() string {
						if notes := state.Get().Changelog; notes != "" {
							return notes
						}
						return "暂无更新说明。"
					}).Style(updateNotesTextStyle)
					ui.Show(func() bool { return state.Get().ErrorText != "" }, func() {
						ui.Text(func() string { return state.Get().ErrorText }).Style(updateErrorTextStyle)
					})
				})
			})
		})

		// 底部固定操作栏：Miuix 灰底圆角次按钮 + 固定宽度蓝底圆角主按钮
		ui.Row().Style(updateFooterStyle).Children(func() {
			miuixSecondaryButton("跳过此版本", busy).Key("update-skip").OnClick(func() {
				if !busy.Peek() && actions.OnSkip != nil {
					actions.OnSkip()
				}
			})
			miuixSecondaryButton("稍后", busy).Key("update-later").OnClick(func() {
				if !busy.Peek() && actions.OnLater != nil {
					actions.OnLater()
				}
			})
			ui.Spacer()
			buildUpdatePrimaryButton(state, busy, actions.OnStart)
		})
	})
}

func buildUpdatePrimaryButton(state *ui.Signal[updateViewState], busy *ui.Memo[bool], onStart func()) {
	label := ui.NewMemo(func() string { return updatePrimaryLabel(state.Get()) })
	btn := ui.ButtonBase().
		Key("update-primary").
		Disabled(busy).
		DimDisabled(false).
		FocusRing(false).
		Label(label).
		Style(updatePrimaryBtnStyle)
	btn.Draw(func(pt *ui.Painter, r ui.Rect) {
		m := state.Peek()
		bg := miuixAccent
		switch {
		case m.busy():
			bg = miuixAccentSoft
		case pt.Pressed():
			bg = miuixAccentPressed
		case pt.Hovered():
			bg = miuixAccentHover
		}
		pt.Fill(r, bg, miuixButtonRadius)
		if m.Phase == updatePhaseDownloading && m.Progress > 0 {
			w := r.W * min(max(m.Progress, 0), 1)
			if w < miuixButtonRadius*2 {
				w = min(r.W, miuixButtonRadius*2)
			}
			pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, miuixAccent, miuixButtonRadius)
		} else if m.Phase == updatePhaseVerifying || m.Phase == updatePhaseInstalling {
			pt.Fill(r, miuixAccent, miuixButtonRadius)
		}
	})
	ui.Effect(func() {
		state.Get()
		btn.Repaint()
	})
	btn.Children(func() {
		ui.Text(label).Style(
			updatePrimaryTextStyle,
			s.TextColor(func() s.Color {
				m := state.Get()
				if m.Phase == updatePhaseDownloading && m.Progress < 0.5 {
					return miuixAccentText
				}
				return miuixWhite
			}),
		)
	})
	btn.OnClick(func() {
		if !busy.Peek() && onStart != nil {
			onStart()
		}
	})
}

func updatePrimaryLabel(m updateViewState) string {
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
