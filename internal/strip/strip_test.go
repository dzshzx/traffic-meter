package strip

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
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

// with is the cells with each value replaced by what value makes of its
// cell.
func with(cells []Cell, value func(Cell) string) []Cell {
	out := slices.Clone(cells)
	for i := range out {
		out[i].Value = value(out[i])
	}
	return out
}

// The strip is as wide as its samples while every value fits its own, and
// wider once one does not. The values here are made from the samples (the
// sample, the sample less its first character, the sample twice): they
// compare the same way in whatever font this machine draws with. Whether
// the figures the strip really shows fit their samples depends on the
// taskbar's fonts, which only Windows has: width_windows_test.go.
func TestDrawKeepsItsWidthWhileValuesFitTheirSamples(t *testing.T) {
	var p Painter
	look := Look{Scale: 1.5, Height: 72, Dark: true}
	cells := Cells(Default, values(), memTotal)
	a := p.Draw(with(cells, func(c Cell) string { return c.Sample }), look)
	b := p.Draw(with(cells, func(c Cell) string { return c.Sample[1:] }), look)
	if a.W != b.W || a.H != 72 || b.H != 72 {
		t.Fatalf("sizes %dx%d and %dx%d", a.W, a.H, b.W, b.H)
	}
	if a.W < 60 || a.W > 600 {
		t.Fatalf("width %d", a.W)
	}
	if wide := p.Draw(with(cells, func(c Cell) string { return c.Sample + c.Sample }), look); wide.W <= a.W {
		t.Fatalf("values twice their samples %d wide, the samples %d", wide.W, a.W)
	}
	// Fewer items: a narrower strip.
	if two := p.Draw(Cells([]Item{Up, Down}, values(), memTotal), look); two.W >= a.W {
		t.Fatalf("two items %d wide, six %d", two.W, a.W)
	}
	shown := p.Draw(cells, look)
	inked, clear := 0, 0
	for i := 3; i < len(shown.Pix); i += 4 {
		switch shown.Pix[i] {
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
	writePreview(t, "strip-dark.png", shown, color.RGBA{0x1c, 0x1c, 0x1c, 255})
	look.Dark = false
	writePreview(t, "strip-light.png", p.Draw(cells, look), color.RGBA{0xee, 0xee, 0xee, 255})
}

// writePreview saves the drawing as a PNG over the taskbar's colour bg in
// TRAFFICMETER_PREVIEW_DIR, when it is set, for a look.
func writePreview(t *testing.T, name string, img Image, bg color.RGBA) {
	dir := os.Getenv("TRAFFICMETER_PREVIEW_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img.Over(bg)); err != nil {
		t.Fatal(err)
	}
}
