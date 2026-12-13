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
	// canvasStep 是画布宽度（单位为 DIP）向上取整的步长：画布略宽于状态条，
	// 仅在状态条超出或明显缩小时才调整画布尺寸。
	canvasStep = 64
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

// Painter 负责绘制状态条，在主线程复用同一个 mygo 渲染器渲染每一帧，
// 避免状态条每秒重绘时反复创建和回收画布与文本系统。仅限主线程单协程使用。
type Painter struct {
	tester *ui.Tester
	canvas ui.Element
	cells  []Cell
	look   Look
	// width 为绘制时测得的状态条宽度（单位为 DIP）。
	width float32
	// 渲染器画布的 DIP 尺寸与缩放比例。
	canvasW, canvasH int
	scale            float32
	// lineH 与 sampleW 缓存常量行高与样本列宽，减少每秒热路径文本塑形次数。
	lineH   float32
	sampleW map[sampleKey]float32
	// 上一帧输入与渲染结果：内容与样式未变化时直接复用，跳过光栅化与像素转码。
	lastCells []Cell
	lastLook  Look
	lastImage Image
}

// Draw 按 look 样式绘制 cells。通常渲染一帧；若画布宽度需要调整，则会再渲染一帧。
func (p *Painter) Draw(cells []Cell, look Look) Image {
	if p.tester != nil && look == p.lastLook && slices.Equal(cells, p.lastCells) {
		return p.lastImage
	}
	p.cells, p.look = cells, look
	h := int(math.Ceil(float64(float32(look.Height) / look.Scale)))
	if p.tester == nil {
		p.canvasW, p.canvasH, p.scale = 4*canvasStep, h, 1
		p.tester = ui.NewTester(p.view, float32(p.canvasW), float32(h))
		if look.Scale == 1 {
			goto fitCanvas
		}
	}
	// Repaint 标记画布重绘以读取最新 cells 与深浅模式；
	// SetScale、Resize 与 Frame 每次调用都会推进一帧渲染。
	p.canvas.Repaint()
	{
		rendered := false
		if look.Scale != p.scale {
			p.scale = look.Scale
			p.tester.SetScale(look.Scale)
			rendered = true
		}
		if h != p.canvasH {
			p.canvasH = h
			p.tester.Resize(float32(p.canvasW), float32(h))
			rendered = true
		}
		if !rendered {
			p.tester.Frame()
		}
	}
fitCanvas:
	if fit := (int(p.width)/canvasStep + 1) * canvasStep; fit != p.canvasW {
		p.canvasW = fit
		p.tester.Resize(float32(fit), float32(h))
	}
	w := int(math.Ceil(float64(p.width * look.Scale)))
	img := toBGRA(p.tester.Image(), w, look.Height)
	p.lastCells = slices.Clone(cells)
	p.lastLook = look
	p.lastImage = img
	return img
}

func (p *Painter) view() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	p.canvas = ui.Column().Style(stripBgStyle).Draw(func(pt *ui.Painter, r ui.Rect) {
		p.width = p.paint(pt, r, p.cells, p.look.Dark)
	})
}

// paint 按每列两项布局各个单元格（标签紧接数值），每列宽度取该列单元格按样本值
// （或实际值，若实际值更宽）测得的最大宽度，确保数值变化时各列位置稳定，并返回总宽度。
func (p *Painter) paint(pt *ui.Painter, r ui.Rect, cells []Cell, dark bool) float32 {
	ink := black
	if dark {
		ink = white
	}
	if p.lineH == 0 {
		p.lineH = pt.ShapeText("8", stripTextAttr, 0).Height
	}
	if p.sampleW == nil {
		p.sampleW = make(map[sampleKey]float32, len(cells))
	} else if len(p.sampleW) > 64 {
		clear(p.sampleW)
	}
	top := r.Y + (r.H-2*rowHeight)/2 + (rowHeight-p.lineH)/2
	x := r.X + space
	for col := 0; col*2 < len(cells); col++ {
		colW := float32(0)
		for row := 0; row < 2 && col*2+row < len(cells); row++ {
			// 标签与数值合并测量：若单独测量标签，末尾空格会被忽略不计。
			c := cells[col*2+row]
			y := top + float32(row)*rowHeight
			vl := pt.ShapeText(c.Label+c.Value, stripTextAttr, 0)
			pt.Text(vl, x, y, ink)
			key := sampleKey{c.Label, c.Sample}
			sw, ok := p.sampleW[key]
			if !ok {
				sw = pt.ShapeText(c.Label+c.Sample, stripTextAttr, 0).Width
				p.sampleW[key] = sw
			}
			colW = max(colW, vl.Width, sw)
		}
		x += colW + space
	}
	return x - r.X
}

// toBGRA 将绘制结果裁剪为 w×h 像素并转换为分层窗口格式。
// 无像素绘制处的 Alpha 设为 1/255：视觉上保持透明，但分层窗口在 Alpha 为 0 处会穿透鼠标点击，
// 设为 1 可保证状态条整块区域都能响应点击。
func toBGRA(img *image.RGBA, w, h int) Image {
	w = min(w, img.Rect.Dx())
	h = min(h, img.Rect.Dy())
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
