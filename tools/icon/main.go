// Command icon writes the app's mark to assets/icon.png, the image mygo
// build makes the executable's icon from. Run it after changing the mark:
//
//	go run ./tools/icon
package main

import (
	"log"
	"os"

	"github.com/dzshzx/traffic-meter/internal/app"
)

func main() {
	if err := os.WriteFile("assets/icon.png", app.AppIconPNG(512), 0o644); err != nil {
		log.Fatal(err)
	}
}
