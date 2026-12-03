// Command trafficmeter 是 Traffic Meter 的主程序：在 Windows 任务栏显示网速、
// CPU 与 GPU 温度、内存及 CPU 频率，并按天记录流量，支持按天、周、月、季度与年展示。
// 用于替代 TrafficMonitor，并支持导入其历史流量记录。
//
// 用法：
//
//	TrafficMeter.exe                                  启动；若已安装 PawnIO 则请求一次提权
//	TrafficMeter.exe --no-elevate                     启动时不请求提权
//	TrafficMeter.exe --autostart                      登录任务启动参数：不弹窗提示
//	TrafficMeter.exe --handoff                        等待旧实例退出后接管启动，不重复请求提权
//	TrafficMeter.exe --install                        （提权）复制到 Program Files、配置登录自启并立即启动
//	TrafficMeter.exe --uninstall                      （提权）停止运行、移除登录任务与程序副本
//	TrafficMeter.exe --apply-update <file> <sha256>   （提权）校验并替换受保护安装副本后重启
//	TrafficMeter.exe --quit                           请求正在运行的实例退出
//	TrafficMeter.exe --import <file>                  合并 TrafficMonitor 的 history_traffic.dat（需程序未运行）
//	TrafficMeter.exe --probe [file]                   采样全部数据源三秒并输出报告
//	TrafficMeter.exe --screenshot <png>               使用实时数据绘制状态条截图
//	TrafficMeter.exe --third-party-notices <out.txt>  导出第三方许可声明与 LGPL-2.1 全文
package main

import "github.com/dzshzx/traffic-meter/internal/autostart"

const (
	// noElevateArg 表示启动时不请求提权：提权重启后会传入该参数，
	// 以避免用户拒绝提权后再次弹窗询问。
	noElevateArg = "--no-elevate"
	// handoffArg 表示更新重启后等待旧实例释放单实例互斥锁再接管运行。
	handoffArg = "--handoff"
)

// command 表示命令行指定的子命令类型。
type command int

const (
	cmdGUI command = iota
	cmdInstall
	cmdUninstall
	cmdApplyUpdate
	cmdQuit
	cmdImport
	cmdProbe
	cmdScreenshot
	cmdThirdPartyNotices
)

// route 表示解析后的命令行路由信息。
type route struct {
	cmd command
	// path 为 --import、--probe、--screenshot、--apply-update 与 --third-party-notices 的路径；
	// --probe 为空时输出到标准输出。
	path string
	// sha256 为 --apply-update 期望的文件校验和。
	sha256 string
	// noElevate 为 true 时启动不请求提权。
	noElevate bool
	// handoff 为 true 时等待运行中的旧实例释放单实例锁后再接管。
	handoff bool
}

// parse 解析命令行参数；参数无效时 ok 为 false。
func parse(args []string) (r route, ok bool) {
	if len(args) == 0 {
		return route{cmd: cmdGUI}, true
	}
	switch args[0] {
	case autostart.StartArg, noElevateArg:
		return parseNoArg(route{cmd: cmdGUI, noElevate: true}, args)
	case handoffArg:
		return parseNoArg(route{cmd: cmdGUI, noElevate: true, handoff: true}, args)
	case "--install":
		return parseNoArg(route{cmd: cmdInstall}, args)
	case "--uninstall":
		return parseNoArg(route{cmd: cmdUninstall}, args)
	case "--quit":
		return parseNoArg(route{cmd: cmdQuit}, args)
	case "--import":
		return parseOnePath(cmdImport, args)
	case "--screenshot":
		return parseOnePath(cmdScreenshot, args)
	case "--third-party-notices":
		return parseOnePath(cmdThirdPartyNotices, args)
	case "--probe":
		return parseProbe(args)
	case "--apply-update":
		if len(args) == 3 && args[1] != "" && args[2] != "" {
			return route{cmd: cmdApplyUpdate, path: args[1], sha256: args[2]}, true
		}
	}
	return route{}, false
}

func parseNoArg(r route, args []string) (route, bool) {
	if len(args) == 1 {
		return r, true
	}
	return route{}, false
}

func parseOnePath(cmd command, args []string) (route, bool) {
	if len(args) == 2 && args[1] != "" {
		return route{cmd: cmd, path: args[1]}, true
	}
	return route{}, false
}

func parseProbe(args []string) (route, bool) {
	if len(args) == 1 {
		return route{cmd: cmdProbe}, true
	}
	if len(args) == 2 {
		return route{cmd: cmdProbe, path: args[1]}, true
	}
	return route{}, false
}
