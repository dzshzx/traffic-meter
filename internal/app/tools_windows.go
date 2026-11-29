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

// captureFor 每隔一秒采样全部数据源共 n 次（统计连接 want），并返回最后一次快照，
// 供无界面命令行模式报告使用。今日流量为历史文件记录加上采样期间的新增流量，不会写盘保存。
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

// Probe 采样全部数据源三秒并将结果写入 w。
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

// Screenshot 使用实时数据在任务栏底色上绘制状态条，并输出为 path 处的 PNG 图片。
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

// Import 将 path 处的 TrafficMonitor 历史文件合并到应用历史记录中，供程序未运行时的命令行调用。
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
