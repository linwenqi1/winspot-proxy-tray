//go:build windows

package main

import (
	"embed"
	"flag"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"winspot-proxy-tray/internal/config"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	minimized := flag.Bool("minimized", false, "启动后直接隐藏到系统托盘")
	flag.Parse()

	app := NewApp(*minimized)

	err := wails.Run(&options.App{
		Title:             "winspot-proxy",
		Width:             400,
		Height:            595,
		MinWidth:          360,
		MinHeight:         460,
		MaxWidth:          560,
		MaxHeight:         820,
		StartHidden:       *minimized,
		HideWindowOnClose: true,
		BackgroundColour:  &options.RGBA{R: 245, G: 246, B: 248, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind: []any{
			app,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "winspot-proxy-tray-single-instance-v1",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				app.ShowWindow()
			},
		},
		Windows: &windows.Options{
			WebviewUserDataPath: config.ResolveWebView2DataDir(),
			Theme:               windows.SystemDefault,
			BackdropType:        windows.Auto,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
