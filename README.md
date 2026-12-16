# Traffic Meter

Windows 任务栏网速与硬件监视器，Go + mygo 编写，兼容 TrafficMonitor 历史流量。

## 核心特性

- **固定列宽**：双行显示网速、CPU/GPU 温度、内存与主频，自动适配深浅主题。
- **静默采集**：GPU 直读内核 D3DKMT，异常显示 `--` 并后台重连，绝不弹窗卡顿。
- **流量统计**：每 30 秒原子写盘留备份，支持按日到年查看与历史导入。
- **安全自更新**：后台静默检查仅标菜单红点，校验 SHA-256 后提权原子替换。

## 下载与使用

- 下载：从 [Releases](https://github.com/dzshzx/traffic-meter/releases) 下载运行即便携版。
- Intel 测温：需装 [PawnIO](https://pawnio.eu/)（`winget install namazso.PawnIO`）。
- 命令：`--install` 安装并自启、`--uninstall` 卸载、`--import <dat>` 导入历史、`--quit` 退出。

## 从源码构建

仅支持 `windows/amd64`，在 Linux 交叉构建（Go 版本见 `go.mod`）：

```bash
go tool mygo build -platform windows/amd64 -skip-installer
bash scripts/check.sh
```

## 文档索引

- [使用与数据](docs/usage.md) — PawnIO、历史导入、数据路径与完整 CLI 参数
- [架构与原理](docs/architecture.md) — 传感器守护、线程边界、持久化与自更新
- [开发与发版](docs/development.md) — 交叉构建、Windows 测试与自动化发版

## 许可证

基于 [MIT](LICENSE) 开源；第三方许可详见 [third_party/NOTICE.md](third_party/NOTICE.md)。
