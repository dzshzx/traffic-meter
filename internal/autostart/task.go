// Package autostart starts the app at sign-in: a Task Scheduler task for
// the signed-in user that runs the app elevated, straight into the
// taskbar, so that it can read the CPU temperature through PawnIO without
// a UAC prompt.
//
// An elevated task must never run a file the user's ordinary token can
// replace: a replaced file would start elevated at the next sign-in
// without a prompt. So the task runs a copy under Program Files, which
// only administrators can write, and only an elevated process makes that
// copy or the task. The task's shape is here, tested on every platform;
// the Windows file carries it out.
package autostart

import (
	"encoding/xml"
	"strings"
	"unicode/utf16"
)

// FolderName is the app's folder under Program Files.
const FolderName = "Traffic Meter"

// ExeName is the copy's file name.
const ExeName = "TrafficMeter.exe"

// StartArg is the argument the task starts the app with: into the taskbar
// with no prompt.
const StartArg = "--autostart"

// TaskName is the task's name for the user with the given SID.
func TaskName(sid string) string { return "TrafficMeter.Logon." + sid }

// TaskXML is the task's definition: at the user's sign-in, run command
// with the highest privileges the user has, never stop it, and ignore a
// second start while it runs.
func TaskXML(sid, command string) string {
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Traffic Meter: network speed, temperatures and memory in the taskbar.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + esc(sid) + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + esc(sid) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <Enabled>true</Enabled>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + esc(command) + `</Command>
      <Arguments>` + StartArg + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// utf16File is text as Task Scheduler reads an XML file: UTF-16 with a
// byte order mark.
func utf16File(text string) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 2, 2+2*len(units))
	out[0], out[1] = 0xFF, 0xFE
	for _, u := range units {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}
