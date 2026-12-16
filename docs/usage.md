# 使用、命令行与数据文件

## CPU 温度与 PawnIO 驱动

CPU 温度通过逐个物理核心读取 Intel 数字温度传感器（`IA32_THERM_STATUS` 与 `MSR_TEMPERATURE_TARGET`）获得：状态条显示全部有效核心的均值，悬停提示中同时列出最热核心温度，与 TrafficMonitor 的「平均温度」设置一致。

读取内核 MSR 需要官方签名的 [PawnIO](https://pawnio.eu/) 驱动（取代已列入微软易受攻击驱动名单的 WinRing0）和管理员权限：

```powershell
winget install namazso.PawnIO
```

- 本程序不自带也不自动安装驱动，通过 PawnIO 卸载注册表项定位 `PawnIOLib.dll`（不修改 `PATH`）。
- 未安装 PawnIO 或以普通权限运行时，CPU 温度显示 `--`（悬停提示写明原因），其余监控项照常工作。
- 检测到已安装 PawnIO 时，手动直接启动会请求一次 UAC 提权（拒绝则以普通权限运行）；注册为开机自启的计划任务以最高权限启动，不弹 UAC。
- 内嵌模块 `IntelMSR.bin`（LGPL-2.1-or-later）可通过在可执行文件同目录放置同名文件覆盖替换，许可详情见 [../third_party/NOTICE.md](../third_party/NOTICE.md)。

## 导入 TrafficMonitor 历史流量

- **首次自动导入**：当本程序尚无历史文件，且 `%APPDATA%\TrafficMonitor\history_traffic.dat` 存在时，启动后自动合并导入。
- **手动导入**：通过托盘或状态条右键菜单选择「导入 TrafficMonitor 历史流量…」（适用于便携版目录等自定义路径），或在程序未运行时运行 `TrafficMeter.exe --import <文件路径>`。
- **合并规则**：同一天两边均有记录时，上传与下载分别取较大值，重复导入不会多算；导入统计记入 `events.log`。

## 开机自启与安装目录

以管理员权限执行 `TrafficMeter.exe --install`（或在提权状态下开启右键菜单「开机自动启动」），会：

1. 将程序复制到受系统保护的安装路径 `C:\Program Files\Traffic Meter\TrafficMeter.exe`（由 Windows `FOLDERID_ProgramFiles` 定位）。
2. 为当前用户注册计划任务 `TrafficMeter.Logon.<SID>`，登录时以最高可用权限运行 `TrafficMeter.exe --autostart`。

计划任务仅允许指向管理员可写的 Program Files 副本，避免普通权限进程替换被提权启动的程序文件。

## 命令行参数

| 参数 | 说明 |
| --- | --- |
| `TrafficMeter.exe` | 启动程序；已装 PawnIO 时请求一次提权 |
| `--no-elevate` | 不请求提权直接启动 |
| `--autostart` | 登录计划任务入口参数，直接驻留任务栏且不弹窗 |
| `--handoff` | 更新重启后等待旧实例释放单实例锁再接管，不重复请求提权 |
| `--install` | （管理员）复制到 Program Files、注册开机自启并立即启动 |
| `--uninstall` | （管理员）退出运行实例，删除登录任务与安装副本 |
| `--apply-update <file> <sha256>` | （管理员）向官方清单复核哈希后替换受保护安装副本并重启 |
| `--quit` | 请求正在运行的实例退出 |
| `--import <file>` | 合并导入 TrafficMonitor 的 `history_traffic.dat`（需程序未运行） |
| `--probe [file]` | 采集全部数据源 3 秒并输出诊断报告（省略路径则输出到标准输出） |
| `--screenshot <png>` | 使用实时传感器与网速读数渲染一张状态条 PNG |
| `--third-party-notices <out.txt>` | 导出第三方许可声明与 LGPL-2.1 全文 |

## 数据文件

所有运行时数据与日志均保存在 `%APPDATA%\Traffic Meter\`：

| 路径 | 用途 |
| --- | --- |
| `history.csv` | 每日流量记录，CSV 格式 `date,up_bytes,down_bytes`（按日期升序） |
| `history.csv.bak` | 上一次保存的历史流量备份 |
| `history.csv.broken-<时间戳>` | 主文件解析失败时保留的原文件副本，随后从 `.bak` 恢复 |
| `settings.json` | 显示监控项、统计网卡、历史汇总粒度、周起始日及已跳过版本号 |
| `events.log` | 启动身份、导入统计、备份恢复、保存失败与自更新事件日志 |
| `updates/` | 应用内自更新下载与校验缓存目录 |
