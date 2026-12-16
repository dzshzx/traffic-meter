# traffic-meter 开发指南

- 校验：`bash scripts/check.sh`（交叉构建：`go tool mygo build -platform windows/amd64 -skip-installer`，产物在 `dist/`）。
- 兼容基线：除非明确要求，保持与 TrafficMonitor 一致的监控项、格式、连接规则及导入格式（`internal/format`、`internal/netspeed`、`internal/history`）。
- 不弹窗不阻塞：后台采集、重连与自动更新检查严禁弹窗或阻塞任务栏；仅菜单主动触发的操作允许弹窗，传感器失败只显示 `--` 并在悬停写明原因。
- 线程边界：状态条（`internal/strip/host_windows.go`）是 `Shell_TrayWnd` 子窗口，与 Explorer 共享输入，独立线程只做定位与位图拷贝；绘制（主线程复用 `strip.Painter`）、菜单与 Miuix 窗口走主线程，采样与下载走独立协程。
- 安全与持久化：提权登录任务仅允许启动 `Program Files` 下由提权进程写入的副本（`internal/autostart`）；自更新严禁在临时/缓存目录直接执行新 EXE，须校验 SHA-256 后原子替换目标路径再拉起（受保护副本经 `--apply-update` 提权替换）；历史流量须经 `history.Save` 原子写并保留备份，禁止原地覆写。
- Windows 测试与实机：安全软件仅放行 `%TEMP%\traffic-meter-dev` 与 `C:\Program Files\Traffic Meter`，Windows 测试须在宿主机用 `go run ./tools/wintest` 执行（涉及依赖改动必过）；改格式或字体须跑通 `go test ./internal/strip`。实机验证前先 `--quit` 停实例、验证后 `--install` 装回，调试可用 `TRAFFICMETER_LIVE=1`、`--probe`、`--screenshot`。
- 外观预览：改视觉样式前运行 `TRAFFICMETER_PREVIEW_DIR=<dir> go test ./internal/strip ./internal/app` 出图确认。
- 低频路由：`mygo.json` 固定占位版本 `0.0.0`；改构建/发版前先读 `docs/development.md`，改 CLI/数据路径前先读 `docs/usage.md`，改第三方依赖须核对 `third_party/NOTICE.md`。
