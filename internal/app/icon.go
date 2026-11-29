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

// icons 缓存每种尺寸只绘制一次的图标：mygo 的 ui.Render 每次调用都会创建新的文本系统且不释放。
var icons sync.Map

// AppIcon 返回指定像素尺寸的应用图标 PNG：蓝色圆角底块上的白色上下箭头。
// 可执行文件图标也由此生成（见 tools/icon）。
func AppIcon(size int) []byte {
	if b, ok := icons.Load(size); ok {
		return b.([]byte)
	}
	b := drawIcon(size)
	icons.Store(size, b)
	return b
}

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

// arrow 在左半块绘制向上箭头，或在右半块绘制向下箭头：圆角箭杆配三角形箭头。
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
