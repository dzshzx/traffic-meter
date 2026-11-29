// Command icon 将应用图标输出到 assets/icon.png，供 mygo build 生成可执行文件图标。
// 修改图标绘制逻辑后运行以下命令重新生成：
//
//	go run ./tools/icon
package main

import (
	"log"
	"os"

	"github.com/dzshzx/traffic-meter/internal/app"
)

func main() {
	if err := os.WriteFile("assets/icon.png", app.AppIcon(512), 0o644); err != nil {
		log.Fatal(err)
	}
}
