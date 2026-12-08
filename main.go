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

	"winspot-proxy-gui/internal/config"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	minimized := flag.Bool("minimized", false, "启动后直接隐藏到系统托盘")
	flag.Parse()

	app := NewApp(*minimized)

	err := wails.Run(&options.App{
		Title:             "winspot-proxy",
		Width:             430,
		Height:            340,
		MinWidth:          380,
		MinHeight:         300,
		MaxWidth:          720,
		MaxHeight:         960,
		StartHidden:       *minimized,
		HideWindowOnClose: true,
		BackgroundColour:  &options.RGBA{R: 248, G: 250, B: 252, A: 255},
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
			UniqueId: "winspot-proxy-gui-single-instance-v1",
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
