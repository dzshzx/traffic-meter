# traffic-meter 开发指南

- 校验：`bash scripts/check.sh`；改格式/字体/依赖必跑 `go run ./tools/wintest`。
- 兼容：监控项、格式、选卡与导入对齐 TrafficMonitor。
- 静默：后台采集、重连与自更新禁弹窗或阻塞任务栏，失败显 `--`。
- 线程：状态条独立线程仅定位与拷位图；绘制/菜单/窗口主线程，采样/下载协程。
- 安全：自启限 Program Files；更新验哈希原子替换，禁在缓存运行；`history.Save` 原子写。
- 实机：实机前 `--quit` 后 `--install`；改样式须用 `TRAFFICMETER_PREVIEW_DIR` 出图交维护者确认。
- 版本：`mygo.json` 保持 `0.0.0`；改依赖核对 `third_party/NOTICE.md`。
- 文档：用法 `docs/usage.md`｜架构 `docs/architecture.md`｜开发 `docs/development.md`。
