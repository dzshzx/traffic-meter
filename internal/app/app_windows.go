//go:build windows

// Package app 负责运行流量监控程序：在非主线程每秒采集一次数据、绘制任务栏状态条、
// 管理托盘图标与菜单，以及展示历史流量窗口。
//
// 采集过程发现异常时绝不弹窗：读取失败的数据源会显示 "--"，并在悬停提示中说明原因，
// 后续由 sensors 包负责重试打开。仅当用户从菜单主动触发操作时才弹出对话框。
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

// saveEvery 是今日流量落盘的时间间隔：崩溃或断电时最多丢失该时长内的数据。
const saveEvery = 30 * time.Second

type app struct {
	paths Paths
	log   *eventLog
	store *history.Store
	// saveMu 隔离采集协程的定期保存与退出时的保存；
	// savedVersion 记录当前已落盘的 store 版本号。
	saveMu       sync.Mutex
	savedVersion uint64

	// connection 为采集协程读取的当前统计连接；由主线程随设置一并更新。
	connMu     sync.Mutex
	connection string

	// 以下字段仅在主线程访问。
	settings settings.Settings
	painter  strip.Painter
	host     *strip.Host
	tray     *mygo.Tray
	last     snapshot
	trayText string
	history  *historyWindow
	// autostartOn 为最近一次读取到的开机自启开关状态。
	autostartOn bool
	done        chan struct{}
	stopOnce    sync.Once
}

// Run 运行流量监控直至用户退出或 inst 收到退出请求，并返回退出码。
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
	// 启用 CPU 渲染器：状态条和历史窗口体积很小，而 Direct3D 设备会占用数十 MB 驱动内存。
	_ = os.Setenv("MYGO_GPU", "0")
	// 关闭历史窗口不应退出整个应用。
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

// stop 结束采集协程、保存数据并移除状态条；仅执行一次。
func (a *app) stop() {
	a.stopOnce.Do(func() {
		close(a.done)
		a.save()
		if a.host != nil {
			a.host.Close()
		}
	})
}

// sampler 统一读取网络计数与硬件传感器：界面采集与无界面查询命令共用同一实现。
type sampler struct {
	sources *sensors.Sources
	meter   netspeed.Meter
}

func newSampler() *sampler { return &sampler{sources: sensors.New()} }

func (p *sampler) close() { p.sources.Close() }

// read 在时刻 now 采集一次快照，统计连接 want 的流量增量并累加到 store 的今日记录中。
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

// capture 每秒采集一次直至程序退出，并将每次快照投递给主线程展示。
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

// present 更新状态条、状态条悬停提示与托盘提示，仅限主线程调用。
func (a *app) present(s snapshot, look strip.Look, ok bool) {
	a.last = s
	v := values(s)
	if ok && a.host != nil {
		a.host.Show(a.painter.Draw(strip.Cells(a.settings.Items, v, s.hw.MemTotal), look), tooltip(s))
	}
	// 每次修改都会向 Explorer 发送消息，仅在文本变化时更新。
	if tip := trayTip(v); a.tray != nil && tip != a.trayText {
		a.tray.SetToolTip(tip)
		a.trayText = tip
	}
	if a.history != nil {
		a.history.refresh()
	}
}

// trayTip 构造托盘图标的悬停提示（Windows 会在 127 个字符处截断），包含当前网速与今日流量。
func trayTip(v map[strip.Item]string) string {
	return "Traffic Meter\n上传 " + v[strip.Up] + "　下载 " + v[strip.Down] + "\n今日 " + v[strip.Today]
}

// save 在历史记录自上次保存后发生变更时写盘。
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

// loadHistory 读取历史流量文件；首次启动且尚无文件时，若存在 TrafficMonitor 历史则自动导入。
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

// importFrom 合并导入 path 处的 TrafficMonitor 历史文件、保存并写入日志（why 为日志前缀）。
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

// historyClosed 清空已关闭窗口的引用，并在 mygo 释放帧后归还内存给系统。
func (a *app) historyClosed() {
	a.history = nil
	time.AfterFunc(5*time.Second, debug.FreeOSMemory)
}

// openTaskManager 响应状态条双击打开任务管理器，沿用 TrafficMonitor 的交互习惯。
func openTaskManager() {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return
	}
	cmd := exec.Command(filepath.Join(dir, "Taskmgr.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	_ = cmd.Start()
}
