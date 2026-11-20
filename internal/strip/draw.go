package strip

import (
	"image"
	"math"
	"sync"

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
	// canvasWidth is the width the strip is drawn into before it is cut to
	// what it holds; no strip of the eight items comes near it.
	canvasWidth = 800
)

var (
	white = ui.RGB(255, 255, 255)
	black = ui.RGB(0, 0, 0)
)

// Painter draws the strip, each time as another frame of one mygo
// renderer kept for the process: a renderer holds a text system of its
// own, and the strip is drawn every second. It is for one goroutine at a
// time, the main thread's.
type Painter struct {
	mu     sync.Mutex
	tester *ui.Tester
	cells  []Cell
	look   Look
	// width is the drawing's width in DIPs, found as it is painted.
	width float32
}

// Draw draws cells for look.
func (p *Painter) Draw(cells []Cell, look Look) Image {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cells, p.look = cells, look
	heightDIP := int(math.Ceil(float64(float32(look.Height) / look.Scale)))
	if p.tester == nil {
		p.tester = ui.NewTester(p.view, canvasWidth, heightDIP)
	} else {
		p.tester.SetSize(canvasWidth, heightDIP)
	}
	p.tester.SetScale(look.Scale)
	p.tester.Frame()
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
