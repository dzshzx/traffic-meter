package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// miuixPalette 保存 Miuix（HyperOS）浅色与深色两套配色，与 top.yukonga.miuix.kmp 保持一致：
// 浅色为 #F7F7F7 底配纯白圆角卡片，深色为纯黑底配 #242424 圆角卡片，主强调色为 HyperOS 蓝。
type miuixPalette struct {
	surface    s.Color // 页面底色（Miuix surface）
	card       s.Color // 分组卡片底色（Miuix surfaceContainer）
	ink        s.Color // 主文字（Miuix onSurface）
	inkBody    s.Color // 正文文字（Miuix onSurfaceSecondary）
	inkMuted   s.Color // 副标题与说明文字（Miuix onSurfaceVariantSummary）
	inkSubtle  s.Color // 弱提示文字（Miuix onSurfaceContainerVariant）
	divider    s.Color // 分隔线（Miuix dividerLine）
	accent     s.Color // 主题蓝填充（Miuix primary）
	accentText s.Color // 主题蓝文字（Miuix onTertiaryContainer）
	accentSoft s.Color // 主题蓝淡底容器（Miuix tertiaryContainer）
	button     s.Color // 次级按钮底色（Miuix secondaryVariant）
	track      s.Color // 分段控件轨道底色
	indicator  s.Color // 分段控件选中项底色
	danger     s.Color // 错误与红点色（Miuix error）
}

func argb(v uint32) s.Color {
	return s.RGBA(uint8(v>>16), uint8(v>>8), uint8(v), float32(uint8(v>>24))/255)
}

var (
	miuixLight = miuixPalette{
		surface:    argb(0xFFF7F7F7),
		card:       argb(0xFFFFFFFF),
		ink:        argb(0xFF000000),
		inkBody:    argb(0xCC000000),
		inkMuted:   argb(0x99000000),
		inkSubtle:  argb(0xFF959595),
		divider:    argb(0xFFE0E0E0),
		accent:     argb(0xFF3482FF),
		accentText: argb(0xFF3482FF),
		accentSoft: argb(0xFFEAF2FF),
		button:     argb(0xFFF0F0F0),
		track:      argb(0xFFEBEBEB),
		indicator:  argb(0xFFFFFFFF),
		danger:     argb(0xFFE94634),
	}
	miuixDark = miuixPalette{
		surface:    argb(0xFF000000),
		card:       argb(0xFF242424),
		ink:        argb(0xFFF2F2F2),
		inkBody:    argb(0xCCFFFFFF),
		inkMuted:   argb(0x80FFFFFF),
		inkSubtle:  argb(0xFF737373),
		divider:    argb(0xFF393939),
		accent:     argb(0xFF277AF7),
		accentText: argb(0xFF4788FF),
		accentSoft: argb(0xFF2B3B54),
		button:     argb(0xFF434343),
		track:      argb(0xFF1C1C1C),
		indicator:  argb(0xFF383838),
		danger:     argb(0xFFF12522),
	}

	miuixSurface    = s.LightDark(miuixLight.surface, miuixDark.surface)
	miuixCard       = s.LightDark(miuixLight.card, miuixDark.card)
	miuixInk        = s.LightDark(miuixLight.ink, miuixDark.ink)
	miuixInkBody    = s.LightDark(miuixLight.inkBody, miuixDark.inkBody)
	miuixInkMuted   = s.LightDark(miuixLight.inkMuted, miuixDark.inkMuted)
	miuixInkSubtle  = s.LightDark(miuixLight.inkSubtle, miuixDark.inkSubtle)
	miuixAccent     = s.LightDark(miuixLight.accent, miuixDark.accent)
	miuixAccentText = s.LightDark(miuixLight.accentText, miuixDark.accentText)
	miuixAccentSoft = s.LightDark(miuixLight.accentSoft, miuixDark.accentSoft)
	miuixButton     = s.LightDark(miuixLight.button, miuixDark.button)
	miuixTrack      = s.LightDark(miuixLight.track, miuixDark.track)
	miuixIndicator  = s.LightDark(miuixLight.indicator, miuixDark.indicator)
	miuixDanger     = s.LightDark(miuixLight.danger, miuixDark.danger)
	miuixWhite      = argb(0xFFFFFFFF)

	miuixAccentHover     = miuixAccent.Mix(miuixWhite, 0.08)
	miuixAccentPressed   = miuixAccent.Mix(miuixLight.ink, 0.14)
	miuixButtonHover     = miuixButton.Mix(miuixInk, 0.05)
	miuixButtonPressed   = miuixButton.Mix(miuixInk, 0.1)
	miuixButtonDisabled  = miuixButton.Alpha(float32(140) / 255)
	miuixIndicatorShadow = s.LightDark(argb(0x18000000), s.Transparent)

	miuixLightTheme = newMiuixTheme(ui.LightTheme(), miuixLight)
	miuixDarkTheme  = newMiuixTheme(ui.DarkTheme(), miuixDark)

	miuixPageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(miuixSurface),
		s.Padding(16),
		s.Gap(12),
	)
	miuixCardStyle = s.Of(
		s.Radius(miuixCardRadius),
		s.Background(miuixCard),
	)
	miuixSecondaryButtonStyle = s.Of(
		s.Height(38),
		s.Padding(0, 16, 0, 16),
		s.Radius(miuixButtonRadius),
		s.Justify(s.Center),
		s.Align(s.Center),
		s.Background(miuixButton),
		s.TextColor(miuixInk),
		s.Hover(s.Background(miuixButtonHover)),
		s.Pressed(s.Background(miuixButtonPressed)),
		s.Disabled(s.Background(miuixButtonDisabled), s.TextColor(miuixInkSubtle)),
	)
	miuixControlTextStyle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.SingleLine(true),
	)
	miuixSegmentedTrackStyle = s.Of(
		s.Padding(3),
		s.Gap(2),
		s.Radius(12),
		s.Background(miuixTrack),
		s.Align(s.Stretch),
	)
	miuixSegmentedItemStyle = s.Of(
		s.Padding(5, 14),
		s.Radius(9),
		s.TextColor(miuixInkMuted),
		s.Hover(s.TextColor(miuixInk)),
		s.Checked(
			s.Background(miuixIndicator),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: miuixIndicatorShadow}),
			s.TextColor(miuixInk),
		),
	)
)

const (
	miuixCardRadius   = 16
	miuixButtonRadius = 12
)

func newMiuixTheme(base *ui.Theme, p miuixPalette) *ui.Theme {
	t := *base.WithAccent(p.accent)
	t.Background = p.surface
	t.Surface = p.card
	t.SurfaceHover = p.button
	t.SurfacePressed = p.divider
	t.Border = p.divider
	t.Text = p.ink
	t.TextMuted = p.inkMuted
	t.Accent = p.accent
	t.AccentText = miuixWhite
	t.Danger = p.danger
	t.Radius = miuixButtonRadius
	t.DisableAutoDimming = true
	return &t
}

// applyMiuixTheme 将当前窗口的 mygo 主题对齐到 Miuix 浅色/深色配色并随系统外观自动切换，
// 确保表格、滚动条与文本选区外观一致。
func applyMiuixTheme() {
	ui.Current().SetThemes(miuixLightTheme, miuixDarkTheme)
}

// miuixSecondaryButton 绘制 Miuix 风格的灰底圆角次按钮。
func miuixSecondaryButton[D ui.BoolValue](label string, disabled D) ui.Element {
	return ui.ButtonBase().
		Disabled(disabled).
		FocusRing(false).
		Label(label).
		Style(miuixSecondaryButtonStyle).
		Children(func() {
			ui.Text(label).Style(miuixControlTextStyle)
		})
}

// miuixSegmented 绘制 Miuix 风格的分段切换器（圆角轨道 + 浮起卡片滑块）。
func miuixSegmented(label string, selected *ui.Signal[int], names ...string) ui.Element {
	parts := ui.SegmentedBase(selected)
	parts.Group.Label(label).Style(miuixSegmentedTrackStyle).Children(func() {
		for _, name := range names {
			parts.Segment().Label(name).FocusRing(false).Style(miuixSegmentedItemStyle).Children(func() {
				ui.Text(name).Style(miuixControlTextStyle)
			})
		}
	})
	return parts.Group
}
