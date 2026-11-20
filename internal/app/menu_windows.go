//go:build windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dzshzx/traffic-meter/internal/autostart"
	"github.com/dzshzx/traffic-meter/internal/strip"
	"github.com/egoist/mygo"
)

// popupMenu shows the menu at the pointer: the tray icon's and the
// strip's right click. Main thread only; it returns once the menu closes.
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
		mygo.Separator(),
		{Label: "退出", Click: click(mygo.App.Quit)},
	}
}

// itemMenu turns the strip's items on and off.
func (a *app) itemMenu() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, it := range strip.Order {
		it := it
		items = append(items, &mygo.MenuItem{
			Label: it.Name(), Type: mygo.MenuItemCheckbox, Checked: a.settings.Shows(it),
			Click: click(func() {
				s := a.settings
				s.Items = append([]strip.Item(nil), s.Items...)
				s.Toggle(it)
				a.setSettings(s)
			}),
		})
	}
	return items
}

// connectionMenu picks the counted connection: the busiest, or one of
// those connected now.
func (a *app) connectionMenu() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, c := range connectionChoices(a.last, a.settings.Connection) {
		desc := c.desc
		items = append(items, &mygo.MenuItem{
			Label: c.label, Type: mygo.MenuItemRadio, Checked: c.checked,
			Click: click(func() {
				s := a.settings
				s.Connection = desc
				a.setSettings(s)
			}),
		})
	}
	return items
}

// refreshAutostart reads the sign-in switch off the main thread: it asks
// the task scheduler.
func (a *app) refreshAutostart() {
	go func() {
		on := autostart.Enabled()
		mygo.RunOnMain(func() { a.autostartOn = on })
	}()
}

// autostartItem is the sign-in switch. Changing it needs an elevated
// process, as the task it registers runs elevated.
func (a *app) autostartItem() *mygo.MenuItem {
	on := a.autostartOn
	item := &mygo.MenuItem{Label: "开机自动启动", Type: mygo.MenuItemCheckbox, Checked: on}
	if !a.opts.Elevated {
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

// importDialog asks for a TrafficMonitor history file and merges it in.
func (a *app) importDialog() {
	start := TrafficMonitorHistory()
	if start == "" {
		if base, err := os.UserConfigDir(); err == nil {
			start = filepath.Join(base, "TrafficMonitor")
		}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择 TrafficMonitor 的 history_traffic.dat",
		DefaultPath: start,
		Filters:     []mygo.FileFilter{{Name: "TrafficMonitor 历史流量", Extensions: []string{"dat"}}, {Name: "所有文件", Extensions: []string{"*"}}},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	r, err := importInto(a.store, paths[0])
	if err != nil {
		a.message(mygo.MessageError, "导入失败", err.Error())
		return
	}
	a.save()
	a.log.add("已从 " + paths[0] + " 导入 TrafficMonitor 历史流量：" + describeMerge(r))
	a.message(mygo.MessageInfo, "导入完成", describeMerge(r)+"。\n同一天两边都有记录时取较大的一方，重复导入不会多算。")
	if a.history != nil {
		a.history.refresh()
	}
}

func (a *app) openDataFolder() {
	_ = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), filepath.Dir(a.paths.History)).Start()
}

func (a *app) message(kind mygo.MessageType, title, text string) {
	var parent *mygo.Window
	if a.history != nil {
		parent = a.history.win
	}
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Type: kind, Title: title, Message: text})
}
