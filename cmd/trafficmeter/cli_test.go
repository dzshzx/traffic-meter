package main

import "testing"

func TestParse(t *testing.T) {
	for _, c := range []struct {
		args []string
		want route
		ok   bool
	}{
		{nil, route{cmd: cmdGUI}, true},
		{[]string{"--autostart"}, route{cmd: cmdGUI, autostart: true, noElevate: true}, true},
		{[]string{"--no-elevate"}, route{cmd: cmdGUI, noElevate: true}, true},
		{[]string{"--install"}, route{cmd: cmdInstall}, true},
		{[]string{"--uninstall"}, route{cmd: cmdUninstall}, true},
		{[]string{"--quit"}, route{cmd: cmdQuit}, true},
		{[]string{"--import", `C:\x\history_traffic.dat`}, route{cmd: cmdImport, path: `C:\x\history_traffic.dat`}, true},
		{[]string{"--probe"}, route{cmd: cmdProbe}, true},
		{[]string{"--probe", "p.txt"}, route{cmd: cmdProbe, path: "p.txt"}, true},
		{[]string{"--screenshot", "s.png"}, route{cmd: cmdScreenshot, path: "s.png"}, true},
		{[]string{"--import"}, route{}, false},
		{[]string{"--screenshot"}, route{}, false},
		{[]string{"--autostart", "--install"}, route{}, false},
		{[]string{"--frobnicate"}, route{}, false},
	} {
		got, ok := parse(c.args)
		if got != c.want || ok != c.ok {
			t.Errorf("parse(%q) = %+v, %v; want %+v, %v", c.args, got, ok, c.want, c.ok)
		}
	}
}
