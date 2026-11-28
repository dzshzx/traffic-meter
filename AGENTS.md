# Traffic Meter agent notes

The product, its commands and its data files are described in `README.md`;
third-party files and their obligations in `third_party/NOTICE.md`.

The app is Go with mygo (`go tool mygo`, version pinned in `go.mod`); it
ships for windows/amd64 only and is built on Linux. It replaces the
maintainer's TrafficMonitor: the strip's items, formats and layout, the
connection rule and the history file it imports are TrafficMonitor's, and
`internal/format`, `internal/netspeed` and `internal/history` say which rule
each follows. Keep them unless the maintainer asks otherwise.

- Nothing the capture finds may open a dialog or block: a source that fails
  shows `--` with its reason in the tooltip and is reopened by its
  supervisor (`internal/sensors/sensors.go`). Dialogs are only for actions
  the user started from the menu. This is the GPU-driver-update fix; keep
  it.
- The strip is a layered child of `Shell_TrayWnd` on a thread of its own
  (`internal/strip/host_windows.go`): that thread shares input with
  Explorer, so it only places the window and copies finished pictures.
  Drawing (mygo's `ui.Tester`, one per process) and the menus run on the
  main thread; sampling runs on the capture goroutine.
- mygo v0.10.0's `ui.Render` leaks a text system per call: draw repeatedly
  through the one `strip.Painter`, and cache anything drawn with
  `ui.Render` (`internal/app/icon.go`).
- The sign-in task runs elevated, so it must only run the copy under
  Program Files, written by an elevated process (`internal/autostart`).
- The history file is written through a temporary file and a backup
  (`history.Save`); never write it in place.
- Gate: `bash scripts/check.sh` (format, vet and staticcheck for linux and
  windows, Go tests, cognitive complexity; `wt land` runs it). Windows-only
  code is checked live on the maintainer's desktop: `TRAFFICMETER_LIVE=1`
  tests (`internal/strip/live_windows_test.go`), `--probe` and
  `--screenshot`. Whether the figures fit the widths the strip is laid out
  for depends on the taskbar's fonts, so that test builds only for Windows
  (`internal/strip/width_windows_test.go`): after changing a format, a
  sample or the font, run `go test ./internal/strip` there. Kaspersky on that machine blocks freshly built mygo
  executables, test binaries included, outside its two excluded folders:
  run test builds from `%TEMP%\traffic-meter-dev` (`go run ./tools/wintest`
  runs every package's tests there; a dependency change must pass it before
  landing, as there is no Windows CI); the other is the
  install folder `C:\Program Files\Traffic Meter`. The installed copy
  runs from the sign-in task; stop it with `--quit` before testing, as
  only one instance runs, and `--install` again after a change lands.
- Strip and icon previews: `TRAFFICMETER_PREVIEW_DIR=<dir> go test
./internal/strip ./internal/app` writes PNGs; show them before committing
  a look change.
- `dist/` is generated.
