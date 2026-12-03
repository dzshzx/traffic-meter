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

func (c component) version() string {
	switch {
	case c.toolchain:
		return runtime.Version()
	case !c.module:
		return ""
	}
	info, ok := buildInfo()
	if !ok {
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

func (c component) heading() string {
	h := c.name
	if v := c.version(); v != "" {
		h += " " + v
	}
	return h + " - " + c.spdx
}

// Notice 返回嵌入的 NOTICE.md 正文。
func Notice() string { return text("NOTICE.md") }

// Notices 返回完整的第三方许可声明：NOTICE.md 正文及所有内置组件的许可全文（含 LGPL-2.1）。
func Notices() string {
	var b strings.Builder
	b.WriteString(Notice())
	for _, c := range components {
		b.WriteString("\n\n---\n" + c.heading() + "\n---\n" + text(c.file))
	}
	return b.String()
}

// WriteNotices 将完整的第三方许可声明以 UTF-8 写入 path（供 --third-party-notices 与发版打包使用）。
func WriteNotices(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("缺少许可声明输出路径")
	}
	return os.WriteFile(path, []byte(Notices()), 0o644)
}

func text(name string) string {
	data, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(data)
}
