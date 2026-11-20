//go:build windows

package strip

import (
	"os"
	"strconv"
	"testing"
	"time"
	"unsafe"
)

// TestLiveStrip shows the strip in the real taskbar for a while, for a
// look and a screenshot: TRAFFICMETER_LIVE=1, and TRAFFICMETER_LIVE_SECONDS
// for how long (default 8).
func TestLiveStrip(t *testing.T) {
	if os.Getenv("TRAFFICMETER_LIVE") != "1" {
		t.Skip("TRAFFICMETER_LIVE=1 shows the strip in the taskbar")
	}
	seconds := 8
	if s, err := strconv.Atoi(os.Getenv("TRAFFICMETER_LIVE_SECONDS")); err == nil {
		seconds = s
	}
	look, ok := Taskbar()
	if !ok {
		t.Fatal("no taskbar")
	}
	t.Logf("taskbar: %+v", look)
	h := Start(Callbacks{
		DoubleClick: func() { t.Log("double click") },
		RightClick:  func() { t.Log("right click") },
	})
	defer h.Close()
	var p Painter
	for i := 0; i < seconds; i++ {
		v := values()
		v[Up] = strconv.Itoa(i) + "K/s"
		img := p.Draw(Cells(Default, v, memTotal), look)
		h.Show(img, "Traffic Meter 实机测试\n第 "+strconv.Itoa(i)+" 秒")
		time.Sleep(time.Second)
		if i == 1 {
			var r rect
			_, _, _ = procGetWindowRect.Call(h.hwnd, uintptr(unsafe.Pointer(&r)))
			t.Logf("window %#x at %+v, picture %dx%d", h.hwnd, r, img.W, img.H)
			if h.hwnd == 0 || r.width() != int32(img.W) {
				t.Fatalf("window not placed: %+v", r)
			}
		}
	}
}
