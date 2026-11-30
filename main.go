package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "Push to Talk",
		Width:     900,
		Height:    640,
		MinWidth:  520,
		MinHeight: 480,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		StartHidden:        true,
		HideWindowOnClose:  true,
		BackgroundColour:   &options.RGBA{R: 18, G: 18, B: 20, A: 255},
		OnStartup:          app.startup,
		OnShutdown:         app.shutdown,
		Logger:             newTerminalAndFileLogger(),
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.INFO,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
