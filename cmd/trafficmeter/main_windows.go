//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/dzshzx/traffic-meter/internal/app"
	"github.com/dzshzx/traffic-meter/internal/autostart"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/updater"
	"github.com/dzshzx/traffic-meter/internal/winapp"
	thirdparty "github.com/dzshzx/traffic-meter/third_party"
)

const handoffTimeout = 15 * time.Second

func main() {
	os.Exit(run(os.Args[1:]))
}

// run 执行一次命令行调用并返回退出码：参数无效返回 2，执行失败返回 1。
func run(args []string) int {
	r, ok := parse(args)
	if !ok {
		fmt.Fprintln(os.Stderr, "用法见 TrafficMeter.exe 的说明（README）")
		return 2
	}
	var err error
	switch r.cmd {
	case cmdGUI:
		return runGUI(r)
	case cmdInstall:
		err = install()
	case cmdUninstall:
		err = uninstall()
	case cmdApplyUpdate:
		err = updater.ApplyElevatedUpdate(r.path, r.sha256)
	case cmdQuit:
		err = stopRunning()
	case cmdImport:
		err = importHistory(r.path)
	case cmdProbe:
		err = probe(r.path)
	case cmdScreenshot:
		err = app.Screenshot(r.path)
	case cmdThirdPartyNotices:
		err = thirdparty.WriteNotices(r.path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// runGUI 启动流量监控界面。已安装 PawnIO 时，在普通权限令牌下手动启动会弹窗请求一次提权，
// 因为读取 CPU 温度需要管理员权限；用户拒绝提权则以普通权限继续启动。
func runGUI(r route) int {
	elevated := winapp.IsElevated()
	if !elevated && !r.noElevate && sensors.PawnIOInstalled() {
		if winapp.Elevate(noElevateArg) {
			return 0
		}
	}
	var (
		inst *winapp.Instance
		ok   bool
		err  error
	)
	if r.handoff {
		inst, ok, err = winapp.AcquireWait(handoffTimeout)
	} else {
		inst, ok, err = winapp.Acquire()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !ok {
		return 0
	}
	defer inst.Close()
	return app.Run(inst)
}

// stopRunning 请求正在运行的实例退出并等待其结束。
func stopRunning() error {
	if !winapp.RequestQuit(15 * time.Second) {
		return errors.New("正在运行的 Traffic Meter 没有退出")
	}
	return nil
}

// stopForChange 是变更登录自启前的准备步骤：必须处于提权进程中，
// 且需先退出正在运行的实例，因为其程序副本可能会被替换。未提权时不执行停止操作。
func stopForChange() error {
	if !winapp.IsElevated() {
		return autostart.ErrNotElevated
	}
	return stopRunning()
}

// install 在退出运行中的实例后，将受保护副本放到安装目录并注册登录自启任务，
// 随后通过该任务启动安装副本。
func install() error {
	if err := stopForChange(); err != nil {
		return err
	}
	if err := autostart.Enable(); err != nil {
		return err
	}
	return autostart.Start()
}

func uninstall() error {
	if err := stopForChange(); err != nil {
		return err
	}
	return autostart.Disable()
}

// importHistory 在程序未运行时合并导入 TrafficMonitor 历史文件：
// 运行中的实例会在内存中缓存历史记录并覆写导入结果；运行时需通过菜单导入。
func importHistory(path string) error {
	inst, ok, err := winapp.Acquire()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("程序正在运行，会覆盖本次导入：请通过菜单里的「导入 TrafficMonitor 历史流量…」导入，或先退出程序")
	}
	defer inst.Close()
	msg, err := app.Import(path)
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return nil
}

func probe(path string) error {
	if path == "" {
		app.Probe(os.Stdout)
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	app.Probe(f)
	return f.Close()
}
