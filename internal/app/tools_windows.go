//go:build windows

package app

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/netspeed"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/settings"
	"github.com/dzshzx/traffic-meter/internal/strip"
	"github.com/dzshzx/traffic-meter/internal/winapp"
)

// capture reads every source n times a second apart and returns the last
// snapshot, for the commands that report without the GUI.
func captureFor(n int, report func(snapshot)) snapshot {
	sources := sensors.New()
	defer sources.Close()
	var meter netspeed.Meter
	want := settings.Load(DefaultPaths().Settings).Connection
	var s snapshot
	for i := 0; i < n; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		now := time.Now()
		s = snapshot{}
		if rows, err := netspeed.ReadTable(); err == nil {
			s.net = meter.Update(rows, want, now)
			s.conns = netspeed.Connections(rows)
		}
		s.hw = sources.Read(now)
		if report != nil {
			report(s)
		}
	}
	return s
}

// Probe reads every source for three seconds and writes what it found.
func Probe(w io.Writer) {
	fmt.Fprintf(w, "管理员：%v　PawnIO：%v\n", winapp.IsElevated(), sensors.PawnIOInstalled())
	if look, ok := strip.Taskbar(); ok {
		fmt.Fprintf(w, "任务栏：高 %d 像素，缩放 %.2f，深色 %v\n", look.Height, look.Scale, look.Dark)
	} else {
		fmt.Fprintln(w, "任务栏：没有找到")
	}
	s := captureFor(3, func(s snapshot) {
		fmt.Fprintf(w, "\n%s\n%s\n", time.Now().Format("15:04:05"), tooltip(s))
	})
	fmt.Fprintln(w, "\n可计数的连接（字节最多的在前）：")
	for _, c := range s.conns {
		fmt.Fprintf(w, "  %s　接收 %s　发送 %s\n", connectionName(c), format.Amount(c.In), format.Amount(c.Out))
	}
}

// Screenshot draws the strip with live figures over the taskbar's colour
// into a PNG at path.
func Screenshot(path string) error {
	look, ok := strip.Taskbar()
	if !ok {
		return errors.New("没有找到任务栏")
	}
	s := captureFor(2, nil)
	set := settings.Load(DefaultPaths().Settings)
	var p strip.Painter
	img := p.Draw(strip.Cells(set.Items, values(s), s.hw.MemTotal), look)
	bg := color.RGBA{0x20, 0x20, 0x20, 255}
	if !look.Dark {
		bg = color.RGBA{0xee, 0xee, 0xee, 255}
	}
	out := image.NewRGBA(image.Rect(0, 0, img.W, img.H))
	for i := 0; i < len(img.Pix); i += 4 {
		b, g, r, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		over := func(src, dst uint8) uint8 { return src + uint8(uint16(dst)*uint16(255-a)/255) }
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = over(r, bg.R), over(g, bg.G), over(b, bg.B), 255
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, out); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Import merges TrafficMonitor's history file at path into the app's
// history, for the command line while the app is not running.
func Import(path string) (string, error) {
	paths := DefaultPaths()
	s, _, err := history.Load(paths.History, time.Now())
	if err != nil {
		return "", err
	}
	r, err := importInto(s, path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(paths.History), 0o755); err != nil {
		return "", err
	}
	if err := history.Save(paths.History, s); err != nil {
		return "", err
	}
	msg := describeMerge(r)
	openEventLog(paths.Log).add("已从 " + path + " 导入 TrafficMonitor 历史流量：" + msg)
	return msg, nil
}
