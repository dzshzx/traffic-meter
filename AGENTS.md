# traffic-meter 开发指南

产品说明、命令与数据文件见 `README.md`，第三方许可义务见 `third_party/NOTICE.md`。应用使用 Go + mygo（`go tool mygo`，版本固定在 `go.mod`），仅支持 `windows/amd64`，在 Linux 上交叉构建。除非维护者要求调整，否则保持与 TrafficMonitor 一致的监控项、格式、连接规则及历史文件导入格式（见 `internal/format`、`netspeed`、`history`）。

- **采集与后台不弹窗、不阻塞**：传感器失败时显示 `--` 并在悬停提示中说明原因，由 `internal/sensors/sensors.go` 负责重连；应用内自更新的后台自动检查仅在右键菜单项标出红点提示。只有用户从菜单主动触发的操作才允许弹窗。
- **线程边界**：状态条是 `Shell_TrayWnd` 的分层子窗口，运行在独立线程（`internal/strip/host_windows.go`，与资源管理器共享输入，仅负责窗口定位与位图拷贝）。绘制（主线程复用 `strip.Painter`）、菜单、Miuix 风格窗口（历史流量与更新弹窗）在主线程执行，数据采样与更新下载在独立协程执行。
- **安全与持久化**：提权登录任务只允许启动 `Program Files` 下由提权进程写入的程序副本（`internal/autostart`）。自更新（`internal/updater`）绝不在临时或缓存目录直接执行新下载的 EXE，须校验 SHA-256 后直接原子替换目标运行路径再拉起（未提权更新受保护副本时经已受信任的本体通过 `--apply-update` 提权完成替换）。历史文件必须通过临时文件加备份原子写入（`history.Save`），禁止原地覆写。
- **检查、发版与实机验证**：合入前检查 `bash scripts/check.sh`。仓内 `mygo.json` 保持开发占位版本 `0.0.0`，正式版经 `.github/workflows/release.yml` 与 `tools/release` 在 Linux 上打包、发布 Release 并更新 `update-manifest` 分支。Windows 实机验证（`TRAFFICMETER_LIVE=1`、`--probe`、`--screenshot`，改格式或字体后须跑 `go test ./internal/strip` 检查宽度）：卡巴斯基会拦截排除目录之外的新编 mygo 程序，测试构建须在 `%TEMP%\traffic-meter-dev` 中运行（`go run ./tools/wintest`；涉及依赖改动合入前必须通过），另一排除目录为安装目录 `C:\Program Files\Traffic Meter`。测试前先用 `--quit` 停掉已安装实例，合入后再用 `--install` 装回。
- **外观预览**：`TRAFFICMETER_PREVIEW_DIR=<dir> go test ./internal/strip ./internal/app`，修改视觉样式前先出图给维护者确认。`dist/` 为生成目录。
