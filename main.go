package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	// Headless mode, run by the systemd unit's ExecStartPost.
	if len(os.Args) > 1 && os.Args[1] == "--remount" {
		ctx := context.Background()
		rc := NewRC(defaultSocket())
		for i := 0; i < 50 && !rc.Alive(ctx); i++ {
			time.Sleep(200 * time.Millisecond)
		}
		if err := rc.RemountAll(ctx, LoadStore()); err != nil {
			fmt.Fprintln(os.Stderr, "remount:", err)
			os.Exit(1)
		}
		return
	}

	// Diagnostics, also used by the package tests: resolve (or download) rclone.
	if len(os.Args) > 1 && os.Args[1] == "--check-rclone" {
		p, err := rclonePath(context.Background())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(p)
		return
	}

	// Create an instance of the app structure
	app := NewApp()
	// --hidden comes from the login autostart entry: start in the tray.
	hidden := len(os.Args) > 1 && os.Args[1] == "--hidden"
	// With a tray, closing the window hides it; without one it would be unreachable.
	if hidden {
		app.withTray = waitTray(20 * time.Second)
	} else {
		app.withTray = trayAvailable()
	}
	if err := syncAutostart(app.store); err != nil {
		fmt.Fprintln(os.Stderr, "autostart:", err)
	}

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "DriveX",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour:  &options.RGBA{R: 15, G: 18, B: 24, A: 1},
		OnStartup:         app.startup,
		OnShutdown:        app.shutdown,
		HideWindowOnClose: app.withTray,
		StartHidden:       hidden && app.withTray,
		// Launching DriveX again brings back the hidden window.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "io.github.drivex",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.showWindow() },
		},
		Linux: &linux.Options{Icon: appIcon, ProgramName: "drivex"},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
