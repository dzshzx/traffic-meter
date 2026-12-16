# Traffic Meter

Windows 任务栏上的网速与硬件监视器，以 Go 与 mygo 编写，用于替代 TrafficMonitor 并兼容其历史流量记录。

## 核心特性

- **任务栏固定列宽显示**：通知区左侧双行展示上传/下载速率、CPU/显卡温度、内存占用、CPU 频率（可选 CPU 使用率与今日流量），按样例留宽不跳动，自动适配深浅色任务栏。
- **稳定采集与线程隔离**：显卡温度直读 Windows `D3DKMT` 内核接口，驱动更新或读取异常仅显示 `--` 并在悬停说明原因，后台退避重连，绝不弹窗或卡死任务栏。
- **每日流量与历史迁移**：每 30 秒原子写盘并保留 `.bak` 备份，支持按日/周/月/季/年查看，首次启动自动（或手动）合并导入 TrafficMonitor 的 `history_traffic.dat`。
- **静默自更新**：正式版后台检查仅在右键菜单标出红点提示，支持多镜像拉取、SHA-256 核验与受保护目录提权原子替换。
- **便捷交互**：悬停查看今日流量、网卡与完整读数；双击打开任务管理器；点击托盘查看历史流量，右键配置监控项、连接与开机自启。

## 下载与安装

1. 从 [GitHub Releases](https://github.com/dzshzx/traffic-meter/releases) 下载 `TrafficMeter-vX.Y.Z-windows.exe`（可对照同版本 `.sha256` 校验）。
2. 如需读取 Intel CPU 核心温度，请另行安装官方签名的 [PawnIO](https://pawnio.eu/) 驱动（本程序不自带驱动）：

   ```powershell
   winget install namazso.PawnIO
   ```

3. 直接运行即可作为便携版使用；未安装 PawnIO 时仅 CPU 温度显示 `--`，其余监控项正常。

## 简要使用

```powershell
TrafficMeter.exe                        # 启动（已装 PawnIO 时请求一次提权）
TrafficMeter.exe --install              # （管理员）安装到 Program Files 并注册开机自启
TrafficMeter.exe --uninstall            # （管理员）停止运行并移除安装副本与自启任务
TrafficMeter.exe --import <dat 文件>    # 程序未运行时合并 TrafficMonitor 历史流量
TrafficMeter.exe --quit                 # 请求正在运行的实例退出
```

数据与日志保存于 `%APPDATA%\Traffic Meter\`，全部命令行参数、PawnIO 说明与数据文件格式见 [使用、命令行与数据文件](docs/usage.md)。

## 从源码构建

仅支持 `windows/amd64`，在 Linux 上交叉构建（Go 版本见 `go.mod`）：

```bash
go tool mygo build -platform windows/amd64 -skip-installer   # 输出 dist/windows-amd64/TrafficMeter.exe
bash scripts/check.sh                                        # 静态检查与单元测试
```

## 文档索引

- [使用、命令行与数据文件](docs/usage.md) — PawnIO 驱动、历史导入、完整 CLI 参数与数据目录
- [内部原理与架构设计](docs/architecture.md) — 显卡传感器守护、任务栏线程隔离、原子持久化与自更新安全模型
- [开发、测试与发版指南](docs/development.md) — 交叉构建、Windows 实机测试、视觉预览与 CI 发布流程
- [第三方组件许可](third_party/NOTICE.md) — 内嵌模块 `IntelMSR.bin` 与 Go 依赖许可声明

## 许可证

本项目基于 [MIT License](LICENSE) 开源；第三方组件许可详见 [third_party/NOTICE.md](third_party/NOTICE.md)。
