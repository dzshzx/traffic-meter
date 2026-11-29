// Package autostart 负责开机登录自动启动：为当前登录用户注册任务计划程序任务，
// 以提权身份直接启动并进驻任务栏，从而无需 UAC 弹窗即可通过 PawnIO 读取 CPU 温度。
//
// 提权任务绝不能启动普通权限令牌可替换的文件，否则文件被替换后会在下次登录时无提示提权运行。
// 因此任务指向仅管理员可写的 Program Files 下的副本，且只有提权进程才能创建该副本与任务。
// 本文件定义任务配置结构并支持全平台测试，Windows 专属文件负责执行注册与安装。
package autostart

import (
	"encoding/xml"
	"strings"
	"unicode/utf16"
)

// FolderName 是程序在 Program Files 下的安装目录名。
const FolderName = "Traffic Meter"

// ExeName 是安装副本的可执行文件名。
const ExeName = "TrafficMeter.exe"

// StartArg 是登录任务启动程序时传入的参数：直接进入任务栏且不弹窗提示。
const StartArg = "--autostart"

// TaskName 返回指定用户 SID 对应的计划任务名称。
func TaskName(sid string) string { return "TrafficMeter.Logon." + sid }

// TaskXML 生成任务定义 XML：用户登录时以最高可用权限运行 command，永不超时终止，
// 并在已有实例运行时忽略重复启动请求。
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

// utf16File 将文本编码为任务计划程序所需的 XML 文件格式：带字节序标记（BOM）的 UTF-16。
func utf16File(text string) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 2, 2+2*len(units))
	out[0], out[1] = 0xFF, 0xFE
	for _, u := range units {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}
