package app

import (
	"context"
	"errors"
	"io/fs"
	"sync/atomic"

	"github.com/cry5tallize/linkharbor/internal/bridge"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/system/filemanager"
	"github.com/cry5tallize/linkharbor/internal/system/paths"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Construction is side-effect-free until Wails selects the single instance.
func Run(assets fs.FS) (err error) {
	// The desktop app always owns <executable>/data. Explicit overrides in
	// NewRuntime are reserved for offline CLI checks and isolated tests.
	runtime, err := NewRuntime(buildProfile, "")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runtime.Close()) }()
	var mainWindow atomic.Pointer[application.WebviewWindow]
	var wails *application.App
	runtime.SetDownloadEmitter(func(batch downloads.EventBatch) { wails.Event.Emit(downloads.EventName, batch) })
	runtime.emitNotes = func(id string) { wails.Event.Emit("notes:changed", id) }
	appearance := func(dark bool) {
		window := mainWindow.Load()
		if window == nil {
			return
		}
		colour := application.NewRGB(246, 247, 251)
		if dark {
			colour = application.NewRGB(16, 18, 22)
		}
		window.SetBackgroundColour(colour)
	}
	instanceID := Identifier
	if buildProfile == paths.Development {
		instanceID += ".development"
	}
	chooseDirectory := func(ctx context.Context) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return wails.Dialog.OpenFile().SetTitle("选择默认下载目录").CanChooseFiles(false).CanChooseDirectories(true).PromptForSingleSelection()
	}
	thumbnailer := bridge.NewVideoThumbnailer(runtime)
	wails = application.New(application.Options{
		Name: Name, Description: "多平台作品解析与下载管理",
		Services: []application.Service{
			application.NewService(bridge.NewLifecycleService(runtime)),
			application.NewService(bridge.NewAppService(runtime, appearance)),
			application.NewService(bridge.NewSettingsService(runtime, thumbnailer)),
			application.NewService(bridge.NewAccountService(runtime)),
			application.NewService(bridge.NewNoteService(runtime)),
			application.NewService(bridge.NewNoteManagementService(runtime)),
			application.NewService(bridge.NewParsingService(runtime)),
			application.NewService(bridge.NewSearchService(runtime)),
			application.NewService(bridge.NewUserService(runtime)),
			application.NewService(bridge.NewCacheService(runtime)),
			application.NewService(bridge.NewMonitoringService(runtime)),
			application.NewService(bridge.NewWorkspaceService(runtime)),
			application.NewService(bridge.NewLibraryService(runtime)),
			application.NewService(bridge.NewDownloadService(runtime, filemanager.OpenDirectory)),
			application.NewService(bridge.NewFileService(chooseDirectory)),
		},
		Assets: application.AssetOptions{Handler: bridge.NoteCoverHandler(runtime, bridge.DownloadMediaHandler(runtime, application.AssetFileServerFS(assets), thumbnailer))},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID,
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				window := mainWindow.Load()
				if window != nil {
					window.Show()
					window.Focus()
				}
			},
		},
		Mac:     application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows: application.WindowsOptions{WebviewUserDataPath: runtime.paths.WebviewDirectory},
	})
	mainWindow.Store(wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: Name, Width: 1320, Height: 800, MinWidth: 1320, MinHeight: 800,
		Frameless: true, URL: "/", BackgroundColour: application.NewRGB(246, 247, 251),
	}))
	return wails.Run()
}
