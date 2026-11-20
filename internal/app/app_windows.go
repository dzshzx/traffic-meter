//go:build windows

// Package app runs the meter: a capture a second off the main thread, the
// strip in the taskbar, the tray icon and its menu, and the history
// window.
//
// Nothing the capture finds ever opens a dialog: a source that fails
// shows "--" with its reason in the tooltip, and is opened again later
// (package sensors). Dialogs open only for what the user asked for from
// the menu.
package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/netspeed"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/settings"
	"github.com/dzshzx/traffic-meter/internal/strip"
	"github.com/dzshzx/traffic-meter/internal/winapp"
	"github.com/egoist/mygo"
)

// saveEvery is how often today's traffic goes to disk: a crash or a power
// cut loses at most this much of it.
const saveEvery = 30 * time.Second

// Options are what the command line and the elevation decision gave.
type Options struct {
	Elevated bool
	Instance *winapp.Instance
}

type app struct {
	opts  Options
	paths Paths
	log   *eventLog
	store *history.Store

	// connection is the counted connection the capture reads; the main
	// thread writes it with the settings.
	connMu     sync.Mutex
	connection string

	// The rest belongs to the main thread.
	settings settings.Settings
	painter  strip.Painter
	host     *strip.Host
	tray     *mygo.Tray
	last     snapshot
	history  *historyWindow
	// autostartOn is the sign-in switch as last read.
	autostartOn bool
	done        chan struct{}
	stopOnce    sync.Once
}

// Run shows the meter until the user quits and returns the exit code.
func Run(o Options) int {
	paths := DefaultPaths()
	a := &app{
		opts:     o,
		paths:    paths,
		log:      openEventLog(paths.Log),
		settings: settings.Load(paths.Settings),
		done:     make(chan struct{}),
	}
	a.connection = a.settings.Connection
	a.store = a.loadHistory()
	// The CPU renderer: the strip and the history window are small, and
	// a Direct3D device would keep tens of megabytes of driver memory.
	_ = os.Setenv("MYGO_GPU", "0")
	// Closing the history window must not end the app.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.stop() })
	mygo.App.WhenReady(a.start)
	if o.Instance != nil {
		o.Instance.OnQuitRequest(func() { mygo.RunOnMain(mygo.App.Quit) })
	}
	code := 0
	if err := mygo.App.Run(); err != nil {
		a.log.add("界面启动失败：" + err.Error())
		code = 1
	}
	a.stop()
	return code
}

func (a *app) start() {
	a.host = strip.Start(strip.Callbacks{
		DoubleClick: openTaskManager,
		RightClick:  func() { mygo.RunOnMain(a.popupMenu) },
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "traffic-meter", Icon: appIcon(64), ToolTip: "Traffic Meter"})
	if err == nil {
		a.tray = tray
		tray.OnClick(a.showHistory)
		tray.OnRightClick(a.popupMenu)
	}
	a.log.add("启动" + map[bool]string{true: "（管理员）", false: ""}[a.opts.Elevated])
	a.refreshAutostart()
	go a.capture()
}

// stop ends the capture, saves and removes the strip; it runs once.
func (a *app) stop() {
	a.stopOnce.Do(func() {
		close(a.done)
		a.save()
		if a.host != nil {
			a.host.Close()
		}
	})
}

// capture reads the counters and sensors once a second until the app
// quits, and hands each reading to the main thread.
func (a *app) capture() {
	sources := sensors.New()
	defer sources.Close()
	var meter netspeed.Meter
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	lastSave := time.Now()
	for {
		now := time.Now()
		s := snapshot{}
		if rows, err := netspeed.ReadTable(); err == nil {
			s.net = meter.Update(rows, a.countedConnection(), now)
			s.conns = netspeed.Connections(rows)
		}
		today := history.DateOf(now)
		if s.net.OK {
			a.store.Add(today, s.net.Sent, s.net.Received)
		}
		s.today = a.store.Get(today)
		s.hw = sources.Read(now)
		look, ok := strip.Taskbar()
		mygo.RunOnMain(func() { a.present(s, look, ok) })
		if now.Sub(lastSave) >= saveEvery {
			a.save()
			lastSave = now
		}
		select {
		case <-a.done:
			return
		case <-tick.C:
		}
	}
}

func (a *app) countedConnection() string {
	a.connMu.Lock()
	defer a.connMu.Unlock()
	return a.connection
}

// present shows a snapshot: the strip, its tooltip and the tray's. Main
// thread only.
func (a *app) present(s snapshot, look strip.Look, ok bool) {
	a.last = s
	if ok && a.host != nil {
		cells := strip.Cells(a.settings.Items, values(s), s.hw.MemTotal)
		a.host.Show(a.painter.Draw(cells, look), tooltip(s))
	}
	if a.tray != nil {
		a.tray.SetToolTip(trayTip(s))
	}
	if a.history != nil {
		a.history.refresh()
	}
}

// trayTip is the tray icon's tooltip, which Windows cuts at 127
// characters: the speeds and today's traffic.
func trayTip(s snapshot) string {
	v := values(s)
	return "Traffic Meter\n上传 " + v[strip.Up] + "　下载 " + v[strip.Down] + "\n今日 " + v[strip.Today]
}

func (a *app) save() {
	if err := os.MkdirAll(filepath.Dir(a.paths.History), 0o755); err != nil {
		a.log.add("保存历史流量失败：" + err.Error())
		return
	}
	if err := history.Save(a.paths.History, a.store); err != nil {
		a.log.add("保存历史流量失败：" + err.Error())
	}
}

// loadHistory reads the history file. On the first start, with no file
// yet, it imports TrafficMonitor's history when that is there.
func (a *app) loadHistory() *history.Store {
	s, src, err := history.Load(a.paths.History, time.Now())
	switch {
	case err != nil:
		a.log.add("历史流量文件读不出，已另存为 .broken-* 并从空记录开始：" + err.Error())
	case src == history.Backup:
		a.log.add("历史流量文件缺失或损坏，已从 .bak 备份恢复")
	case src == history.Empty:
		if path := TrafficMonitorHistory(); path != "" {
			if r, err := importInto(s, path); err == nil {
				a.log.add("首次启动，已从 " + path + " 导入 TrafficMonitor 历史流量：" + describeMerge(r))
				if err := history.Save(a.paths.History, s); err != nil {
					a.log.add("保存历史流量失败：" + err.Error())
				}
			} else {
				a.log.add("导入 TrafficMonitor 历史流量失败：" + err.Error())
			}
		}
	}
	return s
}

func (a *app) setSettings(s settings.Settings) {
	a.settings = s
	a.connMu.Lock()
	a.connection = s.Connection
	a.connMu.Unlock()
	if err := settings.Save(a.paths.Settings, s); err != nil {
		a.log.add("保存设置失败：" + err.Error())
	}
	look, ok := strip.Taskbar()
	a.present(a.last, look, ok)
}

func (a *app) showHistory() {
	if a.history == nil {
		a.history = newHistoryWindow(a)
	}
	a.history.show()
}

// historyClosed forgets the closed window and gives back what it drew
// with once mygo has freed its frame.
func (a *app) historyClosed() {
	a.history = nil
	time.AfterFunc(5*time.Second, debug.FreeOSMemory)
}

// openTaskManager is the strip's double click, as TrafficMonitor's was set.
func openTaskManager() {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "Taskmgr.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	_ = cmd.Start()
}
