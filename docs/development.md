# 开发、测试与发版指南

## 构建环境与交叉编译

- **工具链锁定**：Go 版本固定于 [../go.mod](../go.mod) 的 `go` 指令（不得添加 `toolchain` 行），`mygo` 通过 `tool` 指令锁定。
- **Linux 交叉构建**：目前仅支持 `windows/amd64`，输出至 `dist/windows-amd64/TrafficMeter.exe`（`dist/` 为生成目录）：

  ```bash
  go tool mygo build -platform windows/amd64 -skip-installer
  ```

- **重新生成图标**：修改 `internal/app/icon.go` 的图标绘制逻辑后，运行以下命令刷新 512×512 的 `assets/icon.png`：

  ```bash
  go run ./tools/icon
  ```

## 检查与测试

### Linux 静态检查与单元测试

```bash
bash scripts/check.sh
```

脚本依次执行：`go.mod` 版本一致性校验、`gofmt -l .`、`go vet ./...`（本机与 `GOOS=windows GOARCH=amd64`）、`staticcheck`（`honnef.co/go/tools/cmd/staticcheck@v0.8.2`，Linux 与 Windows 目标）、`go test -count=1 -vet=off ./...`，以及仓库内 `.sh` 脚本的 `bash -n` 语法检查。

### Windows 测试与实机验证

- **受限目录测试运行器**：宿主机安全软件会拦截排除目录外的新编译 mygo 程序（仅排除 `%TEMP%\traffic-meter-dev` 与安装目录 `C:\Program Files\Traffic Meter`）。在 WSL/Windows 宿主机运行 Windows 包测试须执行：

  ```bash
  go run ./tools/wintest
  ```

  `tools/wintest` 会将受跟踪文件树与交叉编译后的各包 `.test.exe` 复制到 `%TEMP%\traffic-meter-dev` 下的临时目录执行。涉及依赖改动，或修改监控项格式/字体测量后，必须通过包括 `internal/strip`（`width_windows_test.go` 校验 Windows 系统字体下数字等宽）在内的 Windows 测试。
- **实机验证**：安装后测试前先执行 `TrafficMeter.exe --quit` 停止已有实例，验证完成后如需恢复安装可再运行 `--install`。支持以下调试方式：
  - `TRAFFICMETER_LIVE=1`（可选 `TRAFFICMETER_LIVE_SECONDS`，默认 8 秒）：在真实任务栏临时展示状态条。
  - `TrafficMeter.exe --probe [file]` / `--screenshot <png>`：采样传感器诊断或导出状态条截图。

### 外观预览

修改任务栏状态条或 Miuix 窗口视觉样式前，须生成 PNG 预览图并交维护者确认：

```bash
TRAFFICMETER_PREVIEW_DIR=<dir> go test ./internal/strip ./internal/app
```

## 自动化发布流程

仓库内 [../mygo.json](../mygo.json) 固定保持占位版本号 `0.0.0`，正式版本仅在发布构建时由 `-version` 写入 Windows PE 版本资源。

发布由 GitHub Actions 工作流 [../.github/workflows/release.yml](../.github/workflows/release.yml)（`workflow_dispatch`）驱动，输入参数包括 `bump`（`patch` / `minor` / `major`）、`dry_run` 与 `gate`（构建前跑全量 `scripts/check.sh`），核心逻辑位于 `tools/release` 的 4 个子命令：

1. `next-version`：基于最高 `vX.Y.Z` tag 计算下一个版本号（尚无 tag 时 `patch`/`minor` 起步 `0.1.0`，`major` 起步 `1.0.0`）。
2. `package`：校验产物 PE 文件版本，输出便携版 `TrafficMeter-vX.Y.Z-windows.exe`、`TrafficMeter-THIRD-PARTY-NOTICES.txt`、与 [../third_party/NOTICE.md](../third_party/NOTICE.md) 固定哈希一致的 `PawnIO.Modules-0.2.10-source.zip`，以及所有产物的 `.sha256` 文件。
3. `publish`：清理同 tag 旧草稿，创建草稿并上传全部资产，通过 API 为对应提交打附注 tag 后转为正式 Release。
4. `manifest`：并发实测第三方 HTTPS 代理池对官方发布包的下载（校验 2xx、非 HTML、字节数及 SHA-256），按耗时选取最多 5 个不同主机并在末尾附带官方地址兜底，生成 `update.json` 后通过 Git Data API 原子推送到独立的 `update-manifest` 孤立分支。
