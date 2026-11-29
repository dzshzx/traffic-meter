// Command trafficmeter 是 Traffic Meter 的主程序：在 Windows 任务栏显示网速、
// CPU 与 GPU 温度、内存及 CPU 频率，并按天记录流量，支持按天、周、月、季度与年展示。
// 用于替代 TrafficMonitor，并支持导入其历史流量记录。
//
// 用法：
//
//	TrafficMeter.exe                  启动；若已安装 PawnIO 则请求一次提权
//	TrafficMeter.exe --no-elevate     启动时不请求提权
//	TrafficMeter.exe --autostart      登录任务启动参数：不弹窗提示
//	TrafficMeter.exe --install        （提权）复制到 Program Files、配置登录自启并立即启动
//	TrafficMeter.exe --uninstall      （提权）停止运行、移除登录任务与程序副本
//	TrafficMeter.exe --quit           请求正在运行的实例退出
//	TrafficMeter.exe --import <file>  合并 TrafficMonitor 的 history_traffic.dat（需程序未运行）
//	TrafficMeter.exe --probe [file]   采样全部数据源三秒并输出报告
//	TrafficMeter.exe --screenshot <png>  使用实时数据绘制状态条截图
package main

import "github.com/dzshzx/traffic-meter/internal/autostart"

// noElevateArg 表示启动时不请求提权：提权重启后会传入该参数，
// 以避免用户拒绝提权后再次弹窗询问。
const noElevateArg = "--no-elevate"

// command 表示命令行指定的子命令类型。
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

// route 表示解析后的命令行路由信息。
type route struct {
	cmd command
	// path 为 --import、--probe 与 --screenshot 的文件路径；--probe 为空时输出到标准输出。
	path string
	// noElevate 为 true 时启动不请求提权。
	noElevate bool
}

// parse 解析命令行参数；参数无效时 ok 为 false。
func parse(args []string) (r route, ok bool) {
	switch {
	case len(args) == 0:
		return route{cmd: cmdGUI}, true
	case len(args) == 1 && (args[0] == autostart.StartArg || args[0] == noElevateArg):
		// 登录任务本身已以提权方式启动程序，且登录阶段不宜弹窗提示。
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
