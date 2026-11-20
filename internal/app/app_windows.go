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

type app struct {
	paths Paths
	log   *eventLog
	store *history.Store
	// saveMu keeps the capture's periodic save and the one at quit apart;
	// savedVersion is the store's version the file holds.
	saveMu       sync.Mutex
	savedVersion uint64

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
	trayText string
	history  *historyWindow
	// autostartOn is the sign-in switch as last read.
	autostartOn bool
	done        chan struct{}
	stopOnce    sync.Once
}

// Run shows the meter until the user quits, or inst is asked to quit, and
// returns the exit code.
func Run(inst *winapp.Instance) int {
	paths := DefaultPaths()
	a := &app{
		paths:    paths,
		log:      openEventLog(paths.Log),
		settings: settings.Load(paths.Settings),
		done:     make(chan struct{}),
	}
	a.connection = a.settings.Connection
	a.loadHistory()
	// The CPU renderer: the strip and the history window are small, and
	// a Direct3D device would keep tens of megabytes of driver memory.
	_ = os.Setenv("MYGO_GPU", "0")
	// Closing the history window must not end the app.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.stop() })
	mygo.App.WhenReady(a.start)
	inst.OnQuitRequest(func() { mygo.RunOnMain(mygo.App.Quit) })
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
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "traffic-meter", Icon: AppIcon(64), ToolTip: "Traffic Meter"})
	if err == nil {
		a.tray = tray
		tray.OnClick(a.showHistory)
		tray.OnRightClick(a.popupMenu)
	}
	a.log.add("启动" + map[bool]string{true: "（管理员）", false: ""}[winapp.IsElevated()])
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

// sampler reads the counters and the sensors: the GUI's capture and the
// commands that report without it read through one.
type sampler struct {
	sources *sensors.Sources
	meter   netspeed.Meter
}

func newSampler() *sampler { return &sampler{sources: sensors.New()} }

func (p *sampler) close() { p.sources.Close() }

// read takes a snapshot at now, counting the connection want, and adds
// what it moved to today's traffic in store.
func (p *sampler) read(now time.Time, want string, store *history.Store) snapshot {
	var s snapshot
	if rows, err := netspeed.ReadTable(); err == nil {
		s.net = p.meter.Update(rows, want, now)
		s.conns = netspeed.Connections(rows, want)
	}
	today := history.DateOf(now)
	if s.net.OK {
		store.Add(today, s.net.Sent, s.net.Received)
	}
	s.today = store.Get(today)
	s.hw = p.sources.Read(now)
	return s
}

// capture reads once a second until the app quits, and hands each
// snapshot to the main thread.
func (a *app) capture() {
	p := newSampler()
	defer p.close()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	lastSave := time.Now()
	for {
		now := time.Now()
		s := p.read(now, a.countedConnection(), a.store)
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
	v := values(s)
	if ok && a.host != nil {
		a.host.Show(a.painter.Draw(strip.Cells(a.settings.Items, v, s.hw.MemTotal), look), tooltip(s))
	}
	// Each change is a message to Explorer: send only a new text.
	if tip := trayTip(v); a.tray != nil && tip != a.trayText {
		a.tray.SetToolTip(tip)
		a.trayText = tip
	}
	if a.history != nil {
		a.history.refresh()
	}
}

// trayTip is the tray icon's tooltip, which Windows cuts at 127
// characters: the speeds and today's traffic.
func trayTip(v map[strip.Item]string) string {
	return "Traffic Meter\n上传 " + v[strip.Up] + "　下载 " + v[strip.Down] + "\n今日 " + v[strip.Today]
}

// save writes the history when it changed since the last save.
func (a *app) save() {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	v := a.store.Version()
	if v == a.savedVersion {
		return
	}
	if err := history.Save(a.paths.History, a.store); err != nil {
		a.log.add("保存历史流量失败：" + err.Error())
		return
	}
	a.savedVersion = v
}

// loadHistory reads the history file. On the first start, with no file
// yet, it imports TrafficMonitor's history when that is there.
func (a *app) loadHistory() {
	s, src, err := history.Load(a.paths.History, time.Now())
	a.store = s
	switch {
	case err != nil:
		a.log.add("历史流量文件读不出，已另存为 .broken-* 并从空记录开始：" + err.Error())
	case src == history.Backup:
		a.log.add("历史流量文件缺失或损坏，已从 .bak 备份恢复")
	case src == history.Empty:
		if path := TrafficMonitorHistory(); path != "" {
			if _, err := a.importFrom(path, "首次启动，"); err != nil {
				a.log.add("导入 TrafficMonitor 历史流量失败：" + err.Error())
			}
		}
	}
}

// importFrom merges TrafficMonitor's history file at path, saves the
// history and logs it, why first.
func (a *app) importFrom(path, why string) (history.MergeResult, error) {
	r, err := importInto(a.store, path)
	if err != nil {
		return r, err
	}
	a.save()
	a.log.add(why + importedEvent(path, r))
	return r, nil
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
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return
	}
	cmd := exec.Command(filepath.Join(dir, "Taskmgr.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	_ = cmd.Start()
}
