package app

import "github.com/egoist/mygo/ui"

// miuixPalette 保存 Miuix（HyperOS）浅色与深色两套配色，与 top.yukonga.miuix.kmp 保持一致：
// 浅色为 #F7F7F7 底配纯白圆角卡片，深色为纯黑底配 #242424 圆角卡片，主强调色为 HyperOS 蓝。
type miuixPalette struct {
	dark       bool
	surface    ui.Color // 页面底色（Miuix surface）
	card       ui.Color // 分组卡片底色（Miuix surfaceContainer）
	inset      ui.Color // 卡片内次级底色
	ink        ui.Color // 主文字（Miuix onSurface）
	inkBody    ui.Color // 正文文字（Miuix onSurfaceSecondary）
	inkMuted   ui.Color // 副标题与说明文字（Miuix onSurfaceVariantSummary）
	inkSubtle  ui.Color // 弱提示文字（Miuix onSurfaceContainerVariant）
	divider    ui.Color // 分隔线（Miuix dividerLine）
	accent     ui.Color // 主题蓝填充（Miuix primary）
	accentText ui.Color // 主题蓝文字（Miuix onTertiaryContainer）
	accentSoft ui.Color // 主题蓝淡底容器（Miuix tertiaryContainer）
	button     ui.Color // 次级按钮底色（Miuix secondaryVariant）
	track      ui.Color // 分段控件轨道底色
	indicator  ui.Color // 分段控件选中项底色
	danger     ui.Color // 错误与红点色（Miuix error）
}

func argb(v uint32) ui.Color {
	return ui.Color{A: uint8(v >> 24), R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}
}

var (
	miuixLight = miuixPalette{
		surface:    argb(0xFFF7F7F7),
		card:       argb(0xFFFFFFFF),
		inset:      argb(0xFFF2F2F2),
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
		dark:       true,
		surface:    argb(0xFF000000),
		card:       argb(0xFF242424),
		inset:      argb(0xFF1A1A1A),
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
	miuixWhite = argb(0xFFFFFFFF)
)

const (
	miuixCardRadius   = 16
	miuixButtonRadius = 12
)

func miuixFor(c *ui.Context) *miuixPalette {
	if c.Theme().Dark {
		return &miuixDark
	}
	return &miuixLight
}

// applyMiuixTheme 将当前帧的 mygo 主题颜色对齐到 Miuix，确保表格、滚动条与文本选区外观一致。
func applyMiuixTheme(c *ui.Context) *miuixPalette {
	p := miuixFor(c)
	t := *c.Theme()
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
	c.SetTheme(&t)
	return p
}

// miuixSecondaryButton 绘制 Miuix 风格的灰底圆角次按钮。
func miuixSecondaryButton(c *ui.Context, p *miuixPalette, label string, disabled bool) ui.Element {
	fill := p.button
	color := p.ink
	if disabled {
		color = p.inkSubtle
		fill.A = 140
	}
	b := ui.ButtonBase(c).Height(38).Padding(0, 16, 0, 16).Radius(miuixButtonRadius).
		Justify(ui.Center).AlignItems(ui.Center).Disabled(disabled).DimDisabled(false).
		FocusRing(false).TextColor(color).Label(label)
	if !disabled {
		if b.Pressed() {
			fill = p.button.Mix(p.ink, 0.1)
		} else if b.Hovered() {
			fill = p.button.Mix(p.ink, 0.05)
		}
	}
	b.Background(fill)
	b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).SingleLine()
	})
	return b
}

// miuixSegmented 绘制 Miuix 风格的分段切换器（圆角轨道 + 浮起卡片滑块）。
func miuixSegmented(c *ui.Context, p *miuixPalette, key, label string, selected *int, names ...string) bool {
	parts := ui.SegmentedBase(c.Key(key), selected, len(names))
	track := parts.Track.Label(label).Padding(3).Gap(2).Radius(12).Background(p.track).AlignItems(ui.Stretch)
	track.Children(func() {
		for i, name := range names {
			seg := parts.Segment(i).Label(name).Padding(5, 14).Radius(9).FocusRing(false)
			color := p.inkMuted
			if i == *selected {
				seg.Background(p.indicator)
				if !p.dark {
					seg.Shadow(0, 1, 3, 0, argb(0x18000000))
				}
				color = p.ink
			} else if seg.Hovered() {
				color = p.ink
			}
			seg.Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(500).TextColor(color).SingleLine()
			})
		}
	})
	return track.Changed()
}
