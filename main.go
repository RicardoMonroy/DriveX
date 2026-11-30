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
)

//go:embed all:frontend/dist
var assets embed.FS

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

	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "DriveX",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 15, G: 18, B: 24, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
