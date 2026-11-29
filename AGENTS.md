# traffic-meter 开发指南

产品说明、命令与数据文件见 `README.md`，第三方许可义务见 `third_party/NOTICE.md`。应用使用 Go + mygo（`go tool mygo`，版本固定在 `go.mod`），仅支持 `windows/amd64`，在 Linux 上交叉构建。除非维护者要求调整，否则保持与 TrafficMonitor 一致的监控项、格式、连接规则及历史文件导入格式（见 `internal/format`、`netspeed`、`history`）。

- **采集不弹窗、不阻塞**：传感器失败时显示 `--` 并在悬停提示中说明原因，由 `internal/sensors/sensors.go` 负责重连。只有用户从菜单主动触发的操作才允许弹窗。
- **线程边界**：状态条是 `Shell_TrayWnd` 的分层子窗口，运行在独立线程（`internal/strip/host_windows.go`，与资源管理器共享输入，仅负责窗口定位与位图拷贝）。绘制（单进程唯一 `ui.Tester`）与菜单在主线程执行，数据采样在独立采集协程执行。
- **规避 mygo v0.10.0 泄漏**：每次调用 `ui.Render` 都会泄漏文本系统实例，必须复用同一个 `strip.Painter`，并缓存 `ui.Render` 的绘制结果（见 `internal/app/icon.go`）。
- **安全与持久化**：提权登录任务只允许启动 `Program Files` 下由提权进程写入的程序副本（`internal/autostart`）。历史文件必须通过临时文件加备份原子写入（`history.Save`），禁止原地覆写。
- **检查与实机验证**：合入前检查 `bash scripts/check.sh`。Windows 实机验证（`TRAFFICMETER_LIVE=1`、`--probe`、`--screenshot`，改格式或字体后须跑 `go test ./internal/strip` 检查宽度）：卡巴斯基会拦截排除目录之外的新编 mygo 程序，测试构建须在 `%TEMP%\traffic-meter-dev` 中运行（`go run ./tools/wintest`；因无 Windows CI，涉及依赖改动合入前必须通过），另一排除目录为安装目录 `C:\Program Files\Traffic Meter`。测试前先用 `--quit` 停掉已安装实例，合入后再用 `--install` 装回。
- **外观预览**：`TRAFFICMETER_PREVIEW_DIR=<dir> go test ./internal/strip ./internal/app`，修改视觉样式前先出图给维护者确认。`dist/` 为生成目录。
