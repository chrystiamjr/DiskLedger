package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"github.com/envolvosystems/heap-sweeper/internal/bridge"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := bridge.NewApp()

	err := wails.Run(&options.App{
		Title:     "DiskLedger",
		Width:     1120,
		Height:    700,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		OnStartup:        app.Startup,
		OnShutdown:       app.Shutdown,
		Bind: []interface{}{
			app,
		},
		Mac: &mac.Options{
			TitleBar:                     mac.TitleBarHiddenInset(),
			Appearance:                   mac.DefaultAppearance,
			WebviewIsTransparent:         true,
			WindowIsTranslucent:          true,
			DisableEscapeExitsFullscreen: true,
			About: &mac.AboutInfo{
				Title:   "DiskLedger",
				Message: "Safe macOS storage diagnostics and two-stage quarantine.",
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
