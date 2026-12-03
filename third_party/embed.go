// Package thirdparty carries the third-party files the executable embeds:
// the PawnIO IntelMSR module, NOTICE.md and the licence texts listed below.
package thirdparty

import (
	"embed"
	"errors"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
)

// IntelMSR is the unmodified upstream PawnIO module. A file of the same name
// beside the executable takes precedence over it (see NOTICE.md).
//
//go:embed IntelMSR.bin
var IntelMSR []byte

// IntelMSRFileName is the module's name both here and beside the executable.
const IntelMSRFileName = "IntelMSR.bin"

//go:embed NOTICE.md LICENSE.Go.txt LICENSE.purego.txt LICENSE.mygo.txt
//go:embed LICENSE.go-text-typesetting.txt LICENSE.LGPL-2.1.txt
var files embed.FS

type component struct {
	name      string
	module    bool
	toolchain bool
	spdx      string
	file      string
}

var components = []component{
	{name: "Go standard library and runtime", toolchain: true, spdx: "BSD-3-Clause", file: "LICENSE.Go.txt"},
	{name: "github.com/ebitengine/purego", module: true, spdx: "Apache-2.0", file: "LICENSE.purego.txt"},
	{name: "github.com/egoist/mygo", module: true, spdx: "MIT", file: "LICENSE.mygo.txt"},
	{name: "github.com/go-text/typesetting", module: true, spdx: "Unlicense OR BSD-3-Clause", file: "LICENSE.go-text-typesetting.txt"},
	{name: "golang.org/x/image", module: true, spdx: "BSD-3-Clause", file: "LICENSE.Go.txt"},
	{name: "golang.org/x/net", module: true, spdx: "BSD-3-Clause", file: "LICENSE.Go.txt"},
	{name: "golang.org/x/sys", module: true, spdx: "BSD-3-Clause", file: "LICENSE.Go.txt"},
	{name: "golang.org/x/text", module: true, spdx: "BSD-3-Clause", file: "LICENSE.Go.txt"},
	{name: "IntelMSR.bin", spdx: "LGPL-2.1-or-later", file: "LICENSE.LGPL-2.1.txt"},
}

var buildInfo = debug.ReadBuildInfo

func (c component) version(info *debug.BuildInfo) string {
	switch {
	case c.toolchain:
		if info != nil && info.GoVersion != "" {
			return info.GoVersion
		}
		return runtime.Version()
	case !c.module:
		return ""
	}
	if info == nil {
		return ""
	}
	for _, dep := range info.Deps {
		if dep.Path != c.name {
			continue
		}
		if dep.Replace != nil {
			return dep.Replace.Version
		}
		return dep.Version
	}
	return ""
}

func (c component) heading(info *debug.BuildInfo) string {
	h := c.name
	if v := c.version(info); v != "" {
		h += " " + v
	}
	return h + " - " + c.spdx
}

// Notice 返回嵌入的 NOTICE.md 正文。
func Notice() string { return text("NOTICE.md") }

// Notices 返回当前运行程序的完整第三方许可声明：NOTICE.md 正文及所有内置组件的许可全文（含 LGPL-2.1）。
func Notices() string {
	info, _ := buildInfo()
	return NoticesFor(info)
}

// NoticesFor 按指定可执行文件的 BuildInfo 生成完整的第三方许可声明（供交叉发版打包读取目标 EXE 版本）。
func NoticesFor(info *debug.BuildInfo) string {
	var b strings.Builder
	b.WriteString(Notice())
	for _, c := range components {
		b.WriteString("\n\n---\n" + c.heading(info) + "\n---\n" + text(c.file))
	}
	return b.String()
}

// WriteNotices 将当前运行程序的完整第三方许可声明以 UTF-8 写入 path。
func WriteNotices(path string) error {
	info, _ := buildInfo()
	return WriteNoticesFor(path, info)
}

// WriteNoticesFor 按指定 BuildInfo 将完整的第三方许可声明以 UTF-8 写入 path。
func WriteNoticesFor(path string, info *debug.BuildInfo) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("缺少许可声明输出路径")
	}
	return os.WriteFile(path, []byte(NoticesFor(info)), 0o644)
}

func text(name string) string {
	data, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(data)
}
