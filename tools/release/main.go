// Command release 负责 Traffic Meter Windows 发布文件的打包、发布与自更新清单生成。
// next-version、package、publish 与 manifest 均可在 Linux CI 中直接运行。
//
//	release next-version -bump patch|minor|major -branch <default branch> [-dry-run]
//	release package -version X.Y.Z -build dist/windows-amd64 -out <empty dir>
//	release publish -version X.Y.Z -assets <package output> [-dry-run]
//	release manifest -version X.Y.Z -assets <package output> [-out <file>] [-branch update-manifest] [-dry-run]
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	args := os.Args[2:]
	switch os.Args[1] {
	case "next-version":
		err = runNextVersion(args)
	case "package":
		err = runPackage(args)
	case "publish":
		err = runPublish(args)
	case "manifest":
		err = runManifest(args)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: release next-version|package|publish|manifest [flags]")
	os.Exit(2)
}

// parse 解析子命令参数并校验必填项是否已提供。
func parse(fs *flag.FlagSet, args []string, required ...string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	for _, name := range required {
		if f := fs.Lookup(name); f == nil || f.Value.String() == "" {
			return errors.New("missing -" + name)
		}
	}
	return nil
}
