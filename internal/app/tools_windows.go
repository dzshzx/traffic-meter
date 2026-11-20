//go:build windows

package app

import (
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"os"
	"time"

	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/settings"
	"github.com/dzshzx/traffic-meter/internal/strip"
	"github.com/dzshzx/traffic-meter/internal/winapp"
)

// captureFor reads every source n times a second apart, counting the
// connection want, and returns the last snapshot, for the commands that
// report without the GUI. Today's traffic is the history file's, plus
// what moved meanwhile; nothing is saved.
func captureFor(n int, want string, report func(snapshot)) snapshot {
	p := newSampler()
	defer p.close()
	store, _, err := history.Load(DefaultPaths().History, time.Now())
	if err != nil {
		store = history.New()
	}
	var s snapshot
	for i := 0; i < n; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		s = p.read(time.Now(), want, store)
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
	want := settings.Load(DefaultPaths().Settings).Connection
	s := captureFor(3, want, func(s snapshot) {
		fmt.Fprintf(w, "\n%s\n%s\n", time.Now().Format(time.TimeOnly), tooltip(s))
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
	set := settings.Load(DefaultPaths().Settings)
	s := captureFor(2, set.Connection, nil)
	var p strip.Painter
	img := p.Draw(strip.Cells(set.Items, values(s), s.hw.MemTotal), look)
	bg := color.RGBA{0x20, 0x20, 0x20, 255}
	if !look.Dark {
		bg = color.RGBA{0xee, 0xee, 0xee, 255}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img.Over(bg)); err != nil {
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
	if err := history.Save(paths.History, s); err != nil {
		return "", err
	}
	openEventLog(paths.Log).add(importedEvent(path, r))
	return describeMerge(r), nil
}
