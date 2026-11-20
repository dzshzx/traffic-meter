// Command trafficmeter is Traffic Meter: network speed, CPU and GPU
// temperature, memory and CPU frequency in the Windows taskbar, with the
// daily traffic kept and shown by day, week, month, quarter and year. It
// replaces TrafficMonitor and imports its history.
//
// Usage:
//
//	TrafficMeter.exe                  start; asks for elevation once when PawnIO is installed
//	TrafficMeter.exe --no-elevate     start without asking
//	TrafficMeter.exe --autostart      the sign-in task's start: no prompt
//	TrafficMeter.exe --install        (elevated) copy to Program Files, start at sign-in, start now
//	TrafficMeter.exe --uninstall      (elevated) stop, remove the sign-in task and the copy
//	TrafficMeter.exe --quit           ask the running instance to quit
//	TrafficMeter.exe --import <file>  merge a TrafficMonitor history_traffic.dat (app not running)
//	TrafficMeter.exe --probe [file]   read every source for three seconds and report
//	TrafficMeter.exe --screenshot <png>  draw the strip with live figures
package main

import "github.com/dzshzx/traffic-meter/internal/autostart"

// noElevateArg starts without asking for elevation: the elevated restart
// passes it, so that a declined prompt is not asked again.
const noElevateArg = "--no-elevate"

// command is what the command line asks for.
type command int

const (
	cmdGUI command = iota
	cmdInstall
	cmdUninstall
	cmdQuit
	cmdImport
	cmdProbe
	cmdScreenshot
)

// route is a parsed command line.
type route struct {
	cmd command
	// path is the file of --import, --probe and --screenshot; "" for
	// --probe writes to standard output.
	path string
	// noElevate starts without asking for elevation.
	noElevate bool
}

// parse reads the command line; ok is false when it makes no sense.
func parse(args []string) (r route, ok bool) {
	switch {
	case len(args) == 0:
		return route{cmd: cmdGUI}, true
	case len(args) == 1 && (args[0] == autostart.StartArg || args[0] == noElevateArg):
		// The sign-in task starts the app elevated already, and a
		// sign-in is no time for a prompt.
		return route{cmd: cmdGUI, noElevate: true}, true
	case len(args) == 1 && args[0] == "--install":
		return route{cmd: cmdInstall}, true
	case len(args) == 1 && args[0] == "--uninstall":
		return route{cmd: cmdUninstall}, true
	case len(args) == 1 && args[0] == "--quit":
		return route{cmd: cmdQuit}, true
	case len(args) == 2 && args[0] == "--import" && args[1] != "":
		return route{cmd: cmdImport, path: args[1]}, true
	case len(args) <= 2 && args[0] == "--probe":
		r := route{cmd: cmdProbe}
		if len(args) == 2 {
			r.path = args[1]
		}
		return r, true
	case len(args) == 2 && args[0] == "--screenshot" && args[1] != "":
		return route{cmd: cmdScreenshot, path: args[1]}, true
	}
	return route{}, false
}
