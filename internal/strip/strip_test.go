package strip

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// values 取自维护者真实任务栏上的显示数据。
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

// with 返回副本切片，并用 value 函数生成的新值替换每个单元格的显示值。
func with(cells []Cell, value func(Cell) string) []Cell {
	out := slices.Clone(cells)
	for i := range out {
		out[i].Value = value(out[i])
	}
	return out
}

// 只要所有显示值都不超出各自样本宽度，状态条宽度就等于样本总宽；一旦有值超出便随之变宽。
// 本测试中的对比值均由样本构造（原样本、去掉首字符的样本、双倍样本），因此无论当前机器使用何种字体，
// 宽度比较结果都一致。实际显示数值能否装入各自样本取决于任务栏字体，仅 Windows 环境具备该字体（见 width_windows_test.go）。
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
	// 显示项更少时，状态条应更窄。
	if two := p.Draw(Cells([]Item{Up, Down}, values(), memTotal), look); two.W >= a.W {
		t.Fatalf("two items %d wide, six %d", two.W, a.W)
	}
	shown := p.Draw(cells, look)
	v2 := values()
	v2[Up], v2[Down] = "99K/s", "88K/s"
	updated := p.Draw(Cells(Default, v2, memTotal), look)
	if updated.W != shown.W || updated.H != shown.H {
		t.Fatalf("updated size %dx%d, want %dx%d", updated.W, updated.H, shown.W, shown.H)
	}
	if bytes.Equal(updated.Pix, shown.Pix) {
		t.Fatal("consecutive Draw with changed cell values produced identical pixels")
	}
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
	light := p.Draw(cells, look)
	writePreview(t, "strip-light.png", light, color.RGBA{0xee, 0xee, 0xee, 255})
	cached := p.Draw(slices.Clone(cells), look)
	if len(cached.Pix) == 0 || &cached.Pix[0] != &light.Pix[0] {
		t.Fatal("idle frame cache did not reuse lastImage")
	}
}

func TestDrawWideValuesWithoutClippingAndShrinksBack(t *testing.T) {
	var p Painter
	look := Look{Scale: 1.5, Height: 72, Dark: true}
	cells := with(Cells(Default, values(), memTotal), func(c Cell) string {
		return strings.Repeat(c.Sample, 3)
	})
	img := p.Draw(cells, look)
	// 验证超出常规 256 DIP 宽度的右侧区域确实有像素被绘制（未被裁剪）。
	startX := int(256 * look.Scale)
	if img.W <= startX {
		t.Fatalf("expected image wider than %d px, got %d", startX, img.W)
	}
	inkedRight := 0
	for y := 0; y < img.H; y++ {
		for x := startX; x < img.W; x++ {
			if a := img.Pix[(y*img.W+x)*4+3]; a > 1 {
				inkedRight++
			}
		}
	}
	if inkedRight == 0 {
		t.Fatalf("expected inked pixels past x=%d for wide cells", startX)
	}
	// 内容变窄后应随实际宽度收缩，不滞留历史峰值宽度。
	narrow := p.Draw(Cells([]Item{Up, Down}, values(), memTotal), look)
	if narrow.W >= startX {
		t.Fatalf("expected narrow cells to shrink below %d px, got %d", startX, narrow.W)
	}
}

func TestStripViewCleanGraph(t *testing.T) {
	var p Painter
	cells := Cells(Default, values(), memTotal)
	width, paint := p.layout(cells, true)
	if width <= 0 {
		t.Fatalf("expected positive strip width, got %v", width)
	}
	tt := ui.NewTester(func() { stripView(paint) }, max(1, float32(math.Ceil(float64(width)))), 48)
	t.Cleanup(tt.Close)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Fatalf("owned writes: %v", ow)
	}
}

func TestDrawIgnoresInvalidLook(t *testing.T) {
	var p Painter
	cells := Cells(Default, values(), memTotal)
	for _, look := range []Look{
		{},
		{Scale: 1, Height: 0},
		{Scale: 1, Height: -10},
		{Scale: -1, Height: 48},
		{Scale: float32(math.NaN()), Height: 48},
		{Scale: float32(math.Inf(1)), Height: 48},
	} {
		if img := p.Draw(cells, look); img.W != 0 || img.H != 0 || len(img.Pix) != 0 {
			t.Fatalf("Draw(%+v) = %dx%d (%d bytes), want empty", look, img.W, img.H, len(img.Pix))
		}
	}
	if img := p.Draw(cells, Look{Scale: 1.5, Height: 72, Dark: true}); img.W <= 0 || img.H != 72 {
		t.Fatalf("Draw after invalid looks = %dx%d, want valid strip", img.W, img.H)
	}
}

// writePreview 在设置了 TRAFFICMETER_PREVIEW_DIR 时将绘制结果叠加任务栏底色 bg 保存为 PNG，供外观确认。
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
