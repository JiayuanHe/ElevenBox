package main

import (
	"embed"
	"io/fs"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	startHidden := false
	for _, arg := range os.Args[1:] {
		if arg == "--wait-restart" {
			time.Sleep(650 * time.Millisecond)
		}
		if arg == "--autostart" {
			startHidden = true
		}
	}

	app := NewApp()

	distFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		panic(err)
	}

	err = wails.Run(&options.App{
		Title:       "ElevenBox",
		Width:       1120,
		Height:      740,
		MinWidth:    960,
		MinHeight:   640,
		StartHidden: startHidden,
		AssetServer: &assetserver.Options{
			Assets: distFS,
		},
		BackgroundColour:   &options.RGBA{R: 248, G: 250, B: 252, A: 255},
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.ERROR,
		OnStartup:          app.startup,
		OnBeforeClose:      app.beforeClose,
		OnShutdown:         app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "elevenbox-desktop-single-instance",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				app.ShowMainWindow()
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Light,
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
