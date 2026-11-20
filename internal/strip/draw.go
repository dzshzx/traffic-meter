package strip

import (
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo/ui"
)

// Look is what the strip is drawn for: the taskbar's pixels per DIP, its
// height in pixels, and whether it is dark.
type Look struct {
	Scale  float32
	Height int
	Dark   bool
}

// Image is a drawing as a layered window takes it: BGRA with premultiplied
// alpha, the top row first.
type Image struct {
	Pix  []byte
	W, H int
}

const (
	// fontFamily and fontSize are TrafficMonitor's taskbar font: Microsoft
	// YaHei at 8 points.
	fontFamily = "Microsoft YaHei UI, Microsoft YaHei, Segoe UI"
	fontSize   = 8 * 96.0 / 72
	// space is the room between columns and at the ends, in DIPs:
	// TrafficMonitor's item spacing.
	space = 3
	// rowHeight is each of the two rows' height in DIPs, the text centred
	// in it: TrafficMonitor's two rows at this font take 32 DIPs.
	rowHeight = 16
	// canvasStep is what the canvas width, in DIPs, is rounded up to: the
	// canvas is a little wider than the strip and changes size only when
	// the strip outgrows it or shrinks well inside it.
	canvasStep = 64
)

var (
	white = ui.RGB(255, 255, 255)
	black = ui.RGB(0, 0, 0)
)

// Painter draws the strip, each time as another frame of one mygo
// renderer kept for the process: a renderer holds a text system of its
// own, and the strip is drawn every second. It is for one goroutine, the
// main thread's.
type Painter struct {
	tester *ui.Tester
	cells  []Cell
	look   Look
	// width is the drawing's width in DIPs, found as it is painted.
	width float32
	// The renderer's canvas: its size in DIPs and its scale.
	canvasW, canvasH int
	scale            float32
}

// Draw draws cells for look. It renders one frame, and one more when the
// canvas has to change width.
func (p *Painter) Draw(cells []Cell, look Look) Image {
	p.cells, p.look = cells, look
	h := int(math.Ceil(float64(float32(look.Height) / look.Scale)))
	if p.tester == nil {
		p.canvasW, p.canvasH = 4*canvasStep, h
		p.tester = ui.NewTester(p.view, p.canvasW, h)
	}
	// Each of SetScale, SetSize and Frame renders a frame.
	rendered := false
	if look.Scale != p.scale {
		p.scale = look.Scale
		p.tester.SetScale(look.Scale)
		rendered = true
	}
	if h != p.canvasH {
		p.canvasH = h
		p.tester.SetSize(p.canvasW, h)
		rendered = true
	}
	if !rendered {
		p.tester.Frame()
	}
	if fit := (int(p.width)/canvasStep + 1) * canvasStep; fit != p.canvasW {
		p.canvasW = fit
		p.tester.SetSize(fit, h)
	}
	w := int(math.Ceil(float64(p.width * look.Scale)))
	return toBGRA(p.tester.Image(), w, look.Height)
}

func (p *Painter) view(c *ui.Context) {
	t := *c.Theme()
	t.Background = ui.Transparent
	c.SetTheme(&t)
	ui.Column(c).Fill().Background(ui.Transparent).Draw(func(pt *ui.Painter, r ui.Rect) {
		p.width = paint(pt, r, p.cells, p.look.Dark)
	})
}

// paint lays the cells out two to a column, each its label followed by its
// value, every column as wide as its widest cell measured with the sample
// value (or the real one, where that is wider) so that the columns keep
// their places as the figures change, and returns the width they take.
func paint(pt *ui.Painter, r ui.Rect, cells []Cell, dark bool) float32 {
	ink := black
	if dark {
		ink = white
	}
	span := func(s string) ui.Span { return ui.Span{Text: s, Font: fontFamily, Size: fontSize, Color: ink} }
	_, lineH := pt.MeasureText(0, span("8"))
	top := r.Y + (r.H-2*rowHeight)/2 + (rowHeight-lineH)/2
	x := r.X + space
	for col := 0; col*2 < len(cells); col++ {
		colW := float32(0)
		for row := 0; row < 2 && col*2+row < len(cells); row++ {
			// Label and value are one run: a label's trailing space would
			// not count in a width measured alone.
			c := cells[col*2+row]
			y := top + float32(row)*rowHeight
			vw, _ := pt.RichText(x, y, 0, span(c.Label+c.Value))
			sw, _ := pt.MeasureText(0, span(c.Label+c.Sample))
			colW = max(colW, vw, sw)
		}
		x += colW + space
	}
	return x - r.X
}

// toBGRA cuts the drawing to w×h pixels and turns it into a layered
// window's pixels. Where nothing was drawn the alpha becomes 1 of 255: the
// strip stays invisible there, but a layered window lets the mouse through
// where alpha is 0, and the strip should take clicks across its width.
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

// Over lays the drawing over an opaque background, as the taskbar shows
// it, for screenshots and previews.
func (img Image) Over(bg color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, img.W, img.H))
	for i := 0; i < len(img.Pix); i += 4 {
		b, g, r, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		over := func(src, dst uint8) uint8 { return src + uint8(uint16(dst)*uint16(255-a)/255) }
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = over(r, bg.R), over(g, bg.G), over(b, bg.B), 255
	}
	return out
}
