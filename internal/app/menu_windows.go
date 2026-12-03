//go:build windows

package app

import (
	"path/filepath"

	"github.com/dzshzx/traffic-meter/internal/autostart"
	"github.com/dzshzx/traffic-meter/internal/strip"
	"github.com/dzshzx/traffic-meter/internal/updater"
	"github.com/dzshzx/traffic-meter/internal/winapp"
	"github.com/egoist/mygo"
)

// popupMenu 在光标位置弹出右键菜单（供托盘图标与状态条右键共用）。仅限主线程调用，菜单关闭后返回。
func (a *app) popupMenu() {
	mygo.NewMenu(a.menuItems()).Popup(nil)
}

func click(fn func()) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) { fn() }
}

func (a *app) menuItems() []*mygo.MenuItem {
	return []*mygo.MenuItem{
		{Label: "历史流量…", Click: click(a.showHistory)},
		mygo.Separator(),
		{Label: "显示项目", Submenu: a.itemMenu()},
		{Label: "网络连接", Submenu: a.connectionMenu()},
		mygo.Separator(),
		a.autostartItem(),
		{Label: "导入 TrafficMonitor 历史流量…", Click: click(a.importDialog)},
		{Label: "打开数据文件夹", Click: click(a.openDataFolder)},
		a.updateItem(),
		mygo.Separator(),
		{Label: "退出", Click: click(mygo.App.Quit)},
	}
}

// itemMenu 切换状态条各监控项的显示状态。
func (a *app) itemMenu() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, it := range strip.Order {
		items = append(items, &mygo.MenuItem{
			Label: it.Name(), Type: mygo.MenuItemCheckbox, Checked: a.settings.Shows(it),
			Click: click(func() {
				s := a.settings
				s.Toggle(it)
				a.setSettings(s)
			}),
		})
	}
	return items
}

// connectionMenu 选择要统计的网络连接：最繁忙的连接或当前已连接的网卡之一。
func (a *app) connectionMenu() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, c := range connectionChoices(a.last, a.settings.Connection) {
		items = append(items, &mygo.MenuItem{
			Label: c.label, Type: mygo.MenuItemRadio, Checked: c.checked,
			Click: click(func() {
				s := a.settings
				s.Connection = c.desc
				a.setSettings(s)
			}),
		})
	}
	return items
}

// refreshAutostart 在非主线程查询任务计划程序，读取开机自启开关状态。
func (a *app) refreshAutostart() {
	go func() {
		on := autostart.Enabled()
		mygo.RunOnMain(func() { a.autostartOn = on })
	}()
}

// autostartItem 生成开机自启菜单项。由于注册的任务以提权方式运行，修改开关需要管理员权限。
func (a *app) autostartItem() *mygo.MenuItem {
	on := a.autostartOn
	item := &mygo.MenuItem{Label: "开机自动启动", Type: mygo.MenuItemCheckbox, Checked: on}
	if !winapp.IsElevated() {
		item.Label += "（需以管理员身份运行本程序）"
		item.Disabled = true
		return item
	}
	item.Click = click(func() {
		change, verb := autostart.Enable, "开启"
		if on {
			change, verb = autostart.Disable, "关闭"
		}
		go func() {
			err := change()
			a.refreshAutostart()
			if err != nil {
				a.log.add(verb + "开机自动启动失败：" + err.Error())
				mygo.RunOnMain(func() { a.message(mygo.MessageError, verb+"开机自动启动失败", err.Error()) })
				return
			}
			a.log.add("已" + verb + "开机自动启动")
		}()
	})
	return item
}

// importDialog 弹窗选择 TrafficMonitor 历史文件并合并导入。
func (a *app) importDialog() {
	start := TrafficMonitorHistory()
	if start == "" {
		start = trafficMonitorDir()
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择 TrafficMonitor 的 history_traffic.dat",
		DefaultPath: start,
		Filters:     []mygo.FileFilter{{Name: "TrafficMonitor 历史流量", Extensions: []string{"dat"}}, {Name: "所有文件", Extensions: []string{"*"}}},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	r, err := a.importFrom(paths[0], "")
	if err != nil {
		a.message(mygo.MessageError, "导入失败", err.Error())
		return
	}
	a.message(mygo.MessageInfo, "导入完成", describeMerge(r)+"。\n同一天两边都有记录时取较大的一方，重复导入不会多算。")
	if a.history != nil {
		a.history.refresh()
	}
}

func (a *app) openDataFolder() {
	_ = mygo.Shell.OpenPath(filepath.Dir(a.paths.History))
}

// updateItem 按当前自更新状态生成菜单项：检查中禁用，有新版时标红点直接打开更新窗口，其余触发手动检查。
func (a *app) updateItem() *mygo.MenuItem {
	snap := a.updater.Snapshot()
	if snap.State == updater.StateChecking {
		return &mygo.MenuItem{Label: "正在检查更新…", Disabled: true}
	}
	if snap.Available {
		return &mygo.MenuItem{Label: "● 发现新版本 v" + snap.LatestVersion + "…", Click: click(a.showUpdate)}
	}
	return &mygo.MenuItem{Label: "检查更新…", Click: click(a.updater.CheckManual)}
}

func (a *app) message(kind mygo.MessageType, title, text string) {
	var parent *mygo.Window
	if a.history != nil {
		parent = a.history.win
	}
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Type: kind, Title: title, Message: text})
}
