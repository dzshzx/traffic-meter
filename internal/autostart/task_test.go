package autostart

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestTaskXML(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	const command = `C:\Program Files\Traffic Meter\TrafficMeter.exe`
	text := TaskXML(sid, command)
	var task struct {
		Triggers struct {
			Logon struct {
				UserID string `xml:"UserId"`
			} `xml:"LogonTrigger"`
		}
		Principals struct {
			Principal struct {
				UserID    string `xml:"UserId"`
				LogonType string
				RunLevel  string
			}
		}
		Settings struct {
			MultipleInstancesPolicy    string
			DisallowStartIfOnBatteries bool
			ExecutionTimeLimit         string
		}
		Actions struct {
			Exec struct{ Command, Arguments string }
		}
	}
	// encoding/xml reads only UTF-8; the declaration is for the scheduler.
	if err := xml.Unmarshal([]byte(strings.Replace(text, `encoding="UTF-16"`, "", 1)), &task); err != nil {
		t.Fatal(err)
	}
	if task.Triggers.Logon.UserID != sid {
		t.Fatalf("trigger %+v", task.Triggers)
	}
	p := task.Principals.Principal
	if p.UserID != sid || p.LogonType != "InteractiveToken" || p.RunLevel != "HighestAvailable" {
		t.Fatalf("principal %+v", p)
	}
	s := task.Settings
	if s.MultipleInstancesPolicy != "IgnoreNew" || s.DisallowStartIfOnBatteries || s.ExecutionTimeLimit != "PT0S" {
		t.Fatalf("settings %+v", s)
	}
	if e := task.Actions.Exec; e.Command != command || e.Arguments != StartArg {
		t.Fatalf("action %+v", e)
	}
	if TaskName(sid) != "TrafficMeter.Logon."+sid {
		t.Fatal(TaskName(sid))
	}
}

func TestTaskXMLEscapes(t *testing.T) {
	if text := TaskXML("S-1", `C:\A & B\<x>.exe`); !strings.Contains(text, `C:\A &amp; B\&lt;x&gt;.exe`) {
		t.Fatal(text)
	}
}

func TestUTF16File(t *testing.T) {
	b := utf16File("流量a")
	if b[0] != 0xFF || b[1] != 0xFE || len(b) != 2+6 {
		t.Fatalf("% x", b)
	}
	units := make([]uint16, (len(b)-2)/2)
	for i := range units {
		units[i] = uint16(b[2+2*i]) | uint16(b[3+2*i])<<8
	}
	if string(utf16.Decode(units)) != "流量a" {
		t.Fatal("round trip")
	}
}
