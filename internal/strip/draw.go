package strip

import (
	"image"
	"image/color"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Look 描述状态条绘制所需的任务栏参数：每 DIP 像素数（缩放比）、像素高度与是否为深色模式。
type Look struct {
	Scale  float32
	Height int
	Dark   bool
}

// Image 是供分层窗口使用的图像数据：BGRA 预乘 Alpha 格式，首行为顶部像素。
type Image struct {
	Pix  []byte
	W, H int
}

const (
	// fontFamily 与 fontSize 采用 TrafficMonitor 任务栏字体：8 磅 Microsoft YaHei。
	fontFamily = "Microsoft YaHei UI, Microsoft YaHei, Segoe UI"
	fontSize   = 8 * 96.0 / 72
	// space 为列间距与两端留白（单位为 DIP），沿用 TrafficMonitor 的项目间距。
	space = 3
	// rowHeight 为上下两行各自的高度（单位为 DIP），文字在行内垂直居中；
	// 在此字体下 TrafficMonitor 两行共占 32 DIP。
	rowHeight = 16
)

var (
	white         = s.RGB(255, 255, 255)
	black         = s.RGB(0, 0, 0)
	stripTextAttr = s.Of(s.Font(fontFamily), s.FontSize(fontSize))
	stripBgStyle  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent))
)

type sampleKey struct {
	label, sample string
}

// Painter 负责绘制状态条，通过 ui.ShapeText 预先测量精确宽度并由单次 ui.Render 光栅化，
// 同时在实例上缓存行高、样本列宽与上一帧图像以跳过空闲重绘。仅限主线程单协程使用。
type Painter struct {
	// lineH 与 sampleW 缓存常量行高与样本列宽，减少每秒热路径文本塑形次数。
	lineH   float32
	sampleW map[sampleKey]float32
	// 上一帧输入与渲染结果：内容与样式未变化时直接复用，跳过光栅化与像素转码。
	lastCells []Cell
	lastLook  Look
	lastImage Image
}

// Draw 按 look 样式绘制 cells，按内容实际宽度精确分配单帧画布并复用预塑形结果。
func (p *Painter) Draw(cells []Cell, look Look) Image {
	if look.Height <= 0 || look.Scale <= 0 || math.IsNaN(float64(look.Scale)) || math.IsInf(float64(look.Scale), 0) {
		return Image{}
	}
	if p.lastLook != (Look{}) && look == p.lastLook && slices.Equal(cells, p.lastCells) {
		return p.lastImage
	}
	width, paint := p.layout(cells, look.Dark)
	dipW := max(1, int(math.Ceil(float64(width))))
	dipH := max(1, int(math.Ceil(float64(float32(look.Height)/look.Scale))))
	rgba := ui.Render(func() { stripView(paint) }, dipW, dipH, look.Scale)
	w := int(math.Ceil(float64(width * look.Scale)))
	img := toBGRA(rgba, w, look.Height)
	p.lastCells = slices.Clone(cells)
	p.lastLook = look
	p.lastImage = img
	return img
}

func stripView(paint func(*ui.Painter, ui.Rect)) {
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(stripBgStyle).Draw(paint)
}

// layout 按每列两项布局并预塑形各个单元格（标签紧接数值），每列宽度取该列单元格按样本值
// （或实际值，若实际值更宽）测得的最大宽度，确保数值变化时各列位置稳定，并返回总宽度与绘制回调。
func (p *Painter) layout(cells []Cell, dark bool) (float32, func(*ui.Painter, ui.Rect)) {
	ink := black
	if dark {
		ink = white
	}
	if p.lineH == 0 {
		p.lineH = ui.ShapeText("8", stripTextAttr, 0).Height
	}
	if p.sampleW == nil {
		p.sampleW = make(map[sampleKey]float32, len(cells))
	} else if len(p.sampleW) > 64 {
		clear(p.sampleW)
	}
	draws := make([]func(*ui.Painter, float32, float32), 0, len(cells))
	x := float32(space)
	for col := 0; col*2 < len(cells); col++ {
		colW := float32(0)
		for row := 0; row < 2 && col*2+row < len(cells); row++ {
			// 标签与数值合并测量：若单独测量标签，末尾空格会被忽略不计。
			c := cells[col*2+row]
			vl := ui.ShapeText(c.Label+c.Value, stripTextAttr, 0)
			dx := x
			dy := float32(row) * rowHeight
			draws = append(draws, func(pt *ui.Painter, originX, top float32) {
				pt.Text(vl, originX+dx, top+dy, ink)
			})
			key := sampleKey{c.Label, c.Sample}
			sw, ok := p.sampleW[key]
			if !ok {
				sw = ui.ShapeText(c.Label+c.Sample, stripTextAttr, 0).Width
				p.sampleW[key] = sw
			}
			colW = max(colW, vl.Width, sw)
		}
		x += colW + space
	}
	lineH := p.lineH
	return x, func(pt *ui.Painter, r ui.Rect) {
		top := r.Y + (r.H-2*rowHeight)/2 + (rowHeight-lineH)/2
		for _, draw := range draws {
			draw(pt, r.X, top)
		}
	}
}

// toBGRA 将绘制结果裁剪为 w×h 像素并转换为分层窗口格式。
// 无像素绘制处的 Alpha 设为 1/255：视觉上保持透明，但分层窗口在 Alpha 为 0 处会穿透鼠标点击，
// 设为 1 可保证状态条整块区域都能响应点击。
func toBGRA(img *image.RGBA, w, h int) Image {
	if img == nil {
		return Image{}
	}
	w = max(0, min(w, img.Rect.Dx()))
	h = max(0, min(h, img.Rect.Dy()))
	if w == 0 || h == 0 {
		return Image{}
	}
	out := Image{Pix: make([]byte, w*h*4), W: w, H: h}
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+w*4]
		dst := out.Pix[y*w*4 : (y+1)*w*4]
		for x := 0; x < w*4; x += 4 {
			r, g, b, a := src[x], src[x+1], src[x+2], src[x+3]
			if a == 0 {
				a = 1
			}
			dst[x], dst[x+1], dst[x+2], dst[x+3] = b, g, r, a
		}
	}
	return out
}

// Over 将状态条图像叠加到不透明底色上（模拟任务栏实际显示效果），供截图与预览使用。
func (img Image) Over(bg color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, img.W, img.H))
	for i := 0; i < len(img.Pix); i += 4 {
		b, g, r, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		over := func(src, dst uint8) uint8 { return src + uint8(uint16(dst)*uint16(255-a)/255) }
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = over(r, bg.R), over(g, bg.G), over(b, bg.B), 255
	}
	return out
}
