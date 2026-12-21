// StarCompanion shows your live Star Citizen telemetry and session stats.
//
// This project is unofficial and independent. It is neither endorsed nor
// supported by Roberts Space Industries or Cloud Imperium Games.
package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/vizionfox/StarCompanion/internal/app"
	"github.com/vizionfox/StarCompanion/internal/winsys"
)

var version = "dev"

//go:embed assets/icon.ico assets/discord/*.png
var assets embed.FS

func main() {
	dir, err := os.UserConfigDir()
	if err == nil {
		err = app.Run(version, filepath.Join(dir, "StarCompanion"), assets)
	}
	if err != nil {
		winsys.Alert("StarCompanion stopped: " + err.Error())
		os.Exit(1)
	}
}
