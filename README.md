# Traffic Meter

Windows 任务栏里的网速与硬件监视器，用 Go 与 mygo 写成，取代 TrafficMonitor：
任务栏通知区左边显示上传、下载速度、CPU 与显卡温度、内存已用和 CPU 频率，
按天记下流量，可按日、周、月、季、年查看，并能导入 TrafficMonitor 的历史流量。

## 功能

- 任务栏里两行一列地显示所选项目，默认是 TrafficMonitor 原来的六项：上传、下载、
  CPU 温度、显卡温度、内存已用、CPU 频率；另有 CPU 使用率与今日流量可选。
  格式与 TrafficMonitor 的任务栏一致（`21K/s`、`51°C`、`49.83GB`、`4.59GHz`），
  每列按样例数值留宽，数字变化时位置不跳。
- 字色跟随任务栏的深浅色；双击打开任务管理器；悬停显示今日流量、所计的连接和每项
  的完整读数，读不到的项写明原因。
- 右键任务栏条或托盘图标弹出菜单：历史流量、显示项目、网络连接（自动或指定）、
  开机自动启动、导入 TrafficMonitor 历史流量、打开数据文件夹、检查更新、退出。单击托盘图标
  打开历史流量。
- 历史流量与更新窗口采用 Miuix 风格的圆角卡片排版，自动跟随系统浅色与深色模式。
- 应用内自更新：正式版启动后延迟 3 秒静默检查更新，发现新版本时绝不主动弹窗，仅在右键菜单
  标出「● 发现新版本 vX.Y.Z…」；也可随时手动点击「检查更新…」。下载支持多源镜像自动切换与
  SHA-256 严格核验，更新已安装的受保护副本时经由已受信任的本体提权原子替换并平滑重启。
- 网速按 TrafficMonitor 的规则选连接：用户指定的那个，或已连接、累计字节最多的那个；
  过滤驱动层与回环不计。计数器是 64 位的（GetIfTable2），不会在 4 GB 处回绕。
- 历史流量每 30 秒落盘一次，先写临时文件再改名，上一版留作 `.bak`；文件损坏时
  另存为 `.broken-*` 并从备份恢复，不会被新数据盖掉。

## 显卡驱动更新后不再报错

TrafficMonitor 经 LibreHardwareMonitor 读显卡，驱动更新后句柄失效，它在每秒的采样
里直接弹模态错误框，点掉立刻再弹，任务栏也跟着卡住（上游 issue #1997、#2000、#2255）。
本程序：

- 显卡温度取自 Windows 图形内核（D3DKMT 的适配器性能数据，任务管理器用的同一来源），
  不在进程里加载 NVIDIA 或 AMD 的驱动库。
- 每个硬件传感器都由守护机制管理：读取失败就关闭并定时重连（2 秒、5 秒、15 秒、
  30 秒、之后每分钟），重连时重新枚举显卡，所以驱动装完后自动接上新驱动的适配器；
  正常工作时也会每分钟重新打开一次显卡传感器。失败只表现为该项显示 `--`，原因写在悬停提示里。
- 采样、绘制、任务栏窗口各在自己的线程上，任务栏窗口所在的线程只做摆放和贴图，
  不会因为别处等待而让任务栏卡住。

## CPU 温度与 PawnIO

CPU 温度逐个核心读 Intel 的数字温度传感器（`IA32_THERM_STATUS`），取平均值显示，
最高值写在悬停提示里，与 TrafficMonitor 设成「平均温度」时一致。读寄存器需要
PawnIO 驱动（官方签名，取代 TrafficMonitor 自带的 WinRing0 驱动，后者在微软的
易受攻击驱动名单里）和管理员权限：

```
winget install namazso.PawnIO
```

本程序不会自己安装驱动。没装 PawnIO 时 CPU 温度显示 `--`，其余各项照常。装了
PawnIO 时，手动启动会请求一次提权（取消则以普通权限运行）；开机自启的计划任务以
最高权限运行，不弹 UAC。所用的 PawnIO 模块 `IntelMSR.bin` 见
`third_party/NOTICE.md`。

## 导入 TrafficMonitor 的历史流量

首次启动时，如果还没有本程序的历史文件，而 `%APPDATA%\TrafficMonitor\history_traffic.dat`
存在，就自动导入。之后可以用菜单「导入 TrafficMonitor 历史流量…」选其他文件（如便携版
TrafficMonitor 目录下的那份），或在程序未运行时用命令行：

```
TrafficMeter.exe --import "D:\...\history_traffic.dat"
```

同一天两边都有记录时，上传、下载各取较大的一方，所以重复导入不会多算。结果记在
`events.log`。

## 运行与安装

```
TrafficMeter.exe                                  启动；装了 PawnIO 时请求一次提权
TrafficMeter.exe --no-elevate                     不请求提权直接启动
TrafficMeter.exe --handoff                        等待旧实例退出后接管启动，不重复请求提权
TrafficMeter.exe --install                        （管理员）复制到 Program Files、登记开机自启并立即启动
TrafficMeter.exe --uninstall                      （管理员）退出运行中的实例，删除开机自启与副本
TrafficMeter.exe --apply-update <file> <sha256>   （管理员）校验并替换受保护安装副本后重启
TrafficMeter.exe --quit                           让运行中的实例退出
TrafficMeter.exe --probe [文件]                    读取三秒各项传感器并报告（诊断用）
TrafficMeter.exe --screenshot <png>               用实时读数画一张任务栏条
TrafficMeter.exe --third-party-notices <out.txt>  导出第三方许可声明与 LGPL-2.1 全文
```

开机自启是当前用户登录时的计划任务 `TrafficMeter.Logon.<SID>`，以最高权限运行
`C:\Program Files\Traffic Meter\TrafficMeter.exe --autostart`。计划任务只运行
Program Files 下的副本：那里只有管理员能写，普通权限换不掉被提权运行的文件。

## 数据文件

都在 `%APPDATA%\Traffic Meter\`：

| 文件              | 内容                                                       |
| ----------------- | ---------------------------------------------------------- |
| `history.csv`     | 每天的流量：`date,up_bytes,down_bytes`，字节数，按日期升序 |
| `history.csv.bak` | 上一次保存的版本                                           |
| `settings.json`   | 显示项目、所计的连接、历史窗口的汇总方式、已跳过版本       |
| `events.log`      | 导入、从备份恢复、保存失败、更新记录等事件                 |
| `updates/`        | 自更新下载缓存目录                                         |

## 从源码构建与发版

在 Linux 上构建，只发 windows/amd64（仓内 `mygo.json` 固定保持占位版本号 `0.0.0`，正式版由发版工作流通过 `-version` 写入 PE 版本资源）：

```
go tool mygo build -platform windows/amd64 -skip-installer   # 输出 dist/windows-amd64/TrafficMeter.exe
bash scripts/check.sh                                        # 检查
```

正式发布由 GitHub Actions 的 `Release` 工作流（`.github/workflows/release.yml`）完成：在 Linux 上交叉构建并验证 PE 版本号，导出第三方许可声明与 PawnIO 源码包及 `.sha256` 校验文件，创建并发布 GitHub Release，随后实测镜像源并将 `update.json` 推送到独立的 `update-manifest` 孤立分支。

改了应用图标后跑 `go run ./tools/icon` 重新生成 `assets/icon.png`。
