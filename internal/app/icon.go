package app

import (
	"bytes"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

var (
	iconTile = ui.RGB(0x1f, 0x6f, 0xeb)
	iconInk  = ui.RGB(255, 255, 255)
)

// icons keeps each size drawn once: mygo's ui.Render makes a text system
// for every call and does not free it.
var icons sync.Map

// appIcon is the app's mark at size pixels, as PNG: an up and a down
// arrow, white on a blue rounded tile.
func appIcon(size int) []byte {
	if b, ok := icons.Load(size); ok {
		return b.([]byte)
	}
	b := drawIcon(size)
	icons.Store(size, b)
	return b
}

// AppIconPNG is the app's mark at size pixels, for the executable's icon.
func AppIconPNG(size int) []byte { return appIcon(size) }

func drawIcon(size int) []byte {
	img := ui.Render(func(c *ui.Context) {
		t := *c.Theme()
		t.Background = ui.Transparent
		c.SetTheme(&t)
		ui.Column(c).Fill().Background(ui.Transparent).Draw(func(pt *ui.Painter, r ui.Rect) {
			inset := r.W / 32
			tile := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
			pt.Fill(tile, iconTile, tile.W*0.22)
			arrow(pt, tile, true)
			arrow(pt, tile, false)
		})
	}, size, size, 1)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// arrow draws the up arrow in the tile's left half or the down arrow in
// its right half: a rounded shaft under a triangular head.
func arrow(pt *ui.Painter, tile ui.Rect, up bool) {
	cx := tile.X + tile.W*0.35
	if !up {
		cx = tile.X + tile.W*0.65
	}
	shaftW, headW, headH := tile.W*0.10, tile.W*0.32, tile.H*0.22
	top, bottom := tile.Y+tile.H*0.20, tile.Y+tile.H*0.80
	head := new(ui.Path)
	if up {
		r := shaftW / 2
		pt.FillRadii(ui.Rect{X: cx - shaftW/2, Y: top + headH/2, W: shaftW, H: bottom - top - headH/2}, [4]float32{0, 0, r, r}, iconInk)
		head.MoveTo(cx, top).LineTo(cx+headW/2, top+headH).LineTo(cx-headW/2, top+headH).Close()
	} else {
		r := shaftW / 2
		pt.FillRadii(ui.Rect{X: cx - shaftW/2, Y: top, W: shaftW, H: bottom - top - headH/2}, [4]float32{r, r, 0, 0}, iconInk)
		head.MoveTo(cx, bottom).LineTo(cx-headW/2, bottom-headH).LineTo(cx+headW/2, bottom-headH).Close()
	}
	pt.FillPath(head, iconInk)
}
