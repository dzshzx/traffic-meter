//go:build windows

package strip

import "testing"

// 在任务栏字体下，状态条实际显示的各类数值都不会超出样本宽度，因此数值变化时状态条宽度保持不变：
// Microsoft YaHei 与 Segoe UI 的数字字符均为等宽。仅 Windows 系统自带这些字体；
// 其他系统上会回退为替代字体，数字未必等宽。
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
