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
		Title:     "heap-sweeper",
		Width:     1120,
		Height:    700,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 245, G: 245, B: 247, A: 255},
		OnStartup:        app.Startup,
		OnShutdown:       app.Shutdown,
		Bind: []interface{}{
			app,
		},
		Mac: &mac.Options{
			TitleBar:                     mac.TitleBarDefault(),
			Appearance:                   mac.DefaultAppearance,
			WebviewIsTransparent:         false,
			WindowIsTranslucent:          false,
			DisableEscapeExitsFullscreen: true,
			About: &mac.AboutInfo{
				Title:   "heap-sweeper",
				Message: "Safe macOS storage diagnostics and two-stage quarantine.",
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
