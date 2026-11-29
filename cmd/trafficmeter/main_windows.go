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
	"github.com/dzshzx/traffic-meter/internal/winapp"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// run carries out one command line and returns the exit code: 2 for one
// that makes no sense, 1 for a failure.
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
	case cmdQuit:
		err = stopRunning()
	case cmdImport:
		err = importHistory(r.path)
	case cmdProbe:
		err = probe(r.path)
	case cmdScreenshot:
		err = app.Screenshot(r.path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// runGUI starts the meter. A start by hand on an ordinary token asks for
// elevation once when PawnIO is installed, since the CPU temperature
// needs it; declining starts without it.
func runGUI(r route) int {
	elevated := winapp.IsElevated()
	if !elevated && !r.noElevate && sensors.PawnIOInstalled() {
		if winapp.Elevate(noElevateArg) {
			return 0
		}
	}
	inst, ok, err := winapp.Acquire()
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

// stopRunning asks a running instance to quit and waits for it to go.
func stopRunning() error {
	if !winapp.RequestQuit(15 * time.Second) {
		return errors.New("正在运行的 Traffic Meter 没有退出")
	}
	return nil
}

// stopForChange is the start of the sign-in changes: they need an elevated
// process, and the running instance must quit first, as its copy may be
// replaced. A process that is not elevated stops nothing.
func stopForChange() error {
	if !winapp.IsElevated() {
		return autostart.ErrNotElevated
	}
	return stopRunning()
}

// install puts the protected copy in place and registers the sign-in
// task, then starts the copy through the task, after a running instance
// has quit.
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

// importHistory merges a TrafficMonitor history file while the app is not
// running: a running app keeps the history in memory and would write over
// the import. Its menu imports while it runs.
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
