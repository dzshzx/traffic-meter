package strip

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// values is what the strip showed on the maintainer's taskbar.
func values() map[Item]string {
	return map[Item]string{
		Up: "21K/s", Down: "14K/s", CPUTemp: "51°C", GPUTemp: "31°C",
		Memory: "49.83GB", CPUFreq: "4.59GHz", CPUUsage: "12%", Today: "17.06GB",
	}
}

const memTotal = 64 << 30

func TestCellsFollowTheStripOrder(t *testing.T) {
	cells := Cells([]Item{CPUFreq, Up, Memory, Down}, values(), memTotal)
	want := []Cell{
		{"", "21K/s", "888.M/s"},
		{"", "14K/s", "888.M/s"},
		{"内存:", "49.83GB", "64.00GB"},
		{"CPU: ", "4.59GHz", "1.00GHz"},
	}
	if len(cells) != len(want) {
		t.Fatalf("got %+v", cells)
	}
	for i := range want {
		if cells[i] != want[i] {
			t.Errorf("cell %d: %+v, want %+v", i, cells[i], want[i])
		}
	}
	if c := Cells([]Item{GPUTemp}, nil, memTotal); c[0].Value != "--" {
		t.Errorf("missing value %+v", c[0])
	}
}

func TestDrawKeepsItsWidthAsFiguresChange(t *testing.T) {
	var p Painter
	look := Look{Scale: 1.5, Height: 72, Dark: true}
	a := p.Draw(Cells(Default, values(), memTotal), look)
	v := values()
	v[Up], v[Down], v[CPUFreq] = "1.5M/s", "0.0K/s", "0.80GHz"
	b := p.Draw(Cells(Default, v, memTotal), look)
	if a.W != b.W || a.H != 72 || b.H != 72 {
		t.Fatalf("sizes %dx%d and %dx%d", a.W, a.H, b.W, b.H)
	}
	if a.W < 60 || a.W > 600 {
		t.Fatalf("width %d", a.W)
	}
	// Fewer items: a narrower strip.
	c := p.Draw(Cells([]Item{Up, Down}, v, memTotal), look)
	if c.W >= a.W {
		t.Fatalf("two items %d wide, six %d", c.W, a.W)
	}
	inked, clear := 0, 0
	for i := 3; i < len(a.Pix); i += 4 {
		switch a.Pix[i] {
		case 0:
			t.Fatal("a pixel with alpha 0 would let clicks through")
		case 1:
			clear++
		default:
			inked++
		}
	}
	if inked == 0 || clear == 0 {
		t.Fatalf("inked %d clear %d", inked, clear)
	}
	writePreview(t, "strip-dark.png", a)
	look.Dark = false
	writePreview(t, "strip-light.png", p.Draw(Cells(Default, values(), memTotal), look))
}

// writePreview saves the drawing as a PNG over a taskbar-coloured
// background in TRAFFICMETER_PREVIEW_DIR, when it is set, for a look.
func writePreview(t *testing.T, name string, img Image) {
	dir := os.Getenv("TRAFFICMETER_PREVIEW_DIR")
	if dir == "" {
		return
	}
	bg := color.RGBA{0x1c, 0x1c, 0x1c, 255}
	if name == "strip-light.png" {
		bg = color.RGBA{0xee, 0xee, 0xee, 255}
	}
	out := image.NewRGBA(image.Rect(0, 0, img.W, img.H))
	for i := 0; i < len(img.Pix); i += 4 {
		b, g, r, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		blend := func(src, dst uint8) uint8 { return src + uint8(uint16(dst)*uint16(255-a)/255) }
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = blend(r, bg.R), blend(g, bg.G), blend(b, bg.B), 255
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}
