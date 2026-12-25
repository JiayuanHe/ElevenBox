package main

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"elevenbox/internal/helper"
	"elevenbox/internal/updater"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon-light.png
var macAppIcon []byte

func main() {
	// A protocol invocation may not also select a privileged maintenance mode.
	for _, arg := range os.Args[1:] {
		if strings.Contains(arg, "://") && len(os.Args) != 2 {
			return
		}
	}
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--helper-service":
			if err := helper.RunService(); err != nil {
				os.Exit(1)
			}
			return
		case "--helper-install":
			if err := helper.InstallLocal(); err != nil {
				os.Exit(1)
			}
			return
		case "--helper-uninstall":
			if err := helper.UninstallLocal(); err != nil {
				os.Exit(1)
			}
			return
		}
	}

	startHidden := false
	justUpdated := false
	for _, arg := range os.Args[1:] {
		if arg == "--wait-restart" {
			time.Sleep(650 * time.Millisecond)
		}
		if strings.HasPrefix(arg, "--wait-pid=") {
			if pid, err := strconv.Atoi(strings.TrimPrefix(arg, "--wait-pid=")); err == nil && pid > 0 {
				updater.WaitForProcessExit(pid, 10*time.Second)
			}
		}
		if arg == "--autostart" {
			startHidden = true
		}
		if arg == "--updated" {
			justUpdated = true
		}
	}

	go updater.CleanupOldBinary()

	app := NewApp()
	app.justUpdated = justUpdated
	app.startHidden = startHidden
	app.enqueueLinks(os.Args[1:])

	distFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		panic(err)
	}

	var appMenu *menu.Menu
	if runtime.GOOS == "darwin" {
		appMenu = menu.NewMenu()
		appMenu.Append(menu.AppMenu())
		appMenu.Append(menu.EditMenu())
		appMenu.Append(menu.WindowMenu())
	}

	err = wails.Run(&options.App{
		Title:       "ElevenBox",
		Width:       1120,
		Height:      740,
		MinWidth:    960,
		MinHeight:   640,
		StartHidden: startHidden,
		Menu:        appMenu,
		AssetServer: &assetserver.Options{
			Assets: distFS,
		},
		BackgroundColour:   &options.RGBA{R: 235, G: 235, B: 237, A: 255},
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.ERROR,
		OnStartup: func(ctx context.Context) {
			app.startup(ctx)
			if err := setScheme("elevenbox", true); err != nil {
				app.runner.AddLog("warn", "app", "一键导入协议未注册，请检查默认应用")
			}
		},
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "elevenbox-desktop-single-instance",
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				app.enqueueLinks(data.Args)
				app.ShowMainWindow()
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Light,
		},
		Mac: &mac.Options{
			OnUrlOpen:            func(raw string) { app.enqueueLinks([]string{raw}); app.ShowMainWindow() },
			TitleBar:             mac.TitleBarDefault(),
			Appearance:           mac.DefaultAppearance,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			About: &mac.AboutInfo{
				Title:   "ElevenBox",
				Message: "现代、简单、防断网的跨平台网络代理客户端\nPowered by sing-box",
				Icon:    macAppIcon,
			},
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
