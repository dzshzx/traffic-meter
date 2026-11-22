//go:build windows

package strip

import "testing"

// In the taskbar's fonts the figures the strip really shows fit their
// samples, so the strip keeps its width as they change: the digits of
// Microsoft YaHei and of Segoe UI are all one width. Only Windows has
// these fonts; elsewhere another font stands in, and its digits may not
// be.
func TestRealFiguresFitTheirSamplesInTheTaskbarFonts(t *testing.T) {
	var p Painter
	look := Look{Scale: 1.5, Height: 72, Dark: true}
	a := p.Draw(Cells(Default, values(), memTotal), look)
	v := values()
	v[Up], v[Down], v[CPUFreq] = "1.5M/s", "0.0K/s", "0.80GHz"
	b := p.Draw(Cells(Default, v, memTotal), look)
	if a.W != b.W {
		t.Fatalf("widths %d and %d", a.W, b.W)
	}
}
