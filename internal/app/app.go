package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"spotygo/internal/api"
	"spotygo/internal/domain"
	"spotygo/internal/service"
	"spotygo/internal/soloist"
	"spotygo/internal/spotify"
	"spotygo/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	AppName    = "SpotyGo"
	AppVersion = "0.1.0"
)

func Run(embeddedAssets fs.FS) error {
	distFS, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		return fmt.Errorf("prepare frontend assets: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	store, err := storage.NewStateStore(AppName)
	if err != nil {
		return fmt.Errorf("init state store: %w", err)
	}

	bus := newWailsEventBus()
	metaEngine := spotify.NewMetadataEngine(logger, store, bus, "SpotyGo-Meta")

	var playerEngine domain.PlayerEngine = metaEngine
	soloistEngine := soloist.NewEngine(logger, bus, AppName)
	if err := soloistEngine.Start(context.Background()); err != nil {
		logger.Warn("soloist unavailable, falling back to go-librespot audio", "error", err)
	} else {
		playerEngine = soloistEngine
	}

	libraryClient := api.NewClient(metaEngine)
	libraryService := service.NewLibraryService(libraryClient)

	systemService := service.NewSystemService(AppName, AppVersion)
	authService := service.NewAuthService(metaEngine)
	playerService := service.NewPlayerService(playerEngine)

	wailsApp := application.New(application.Options{
		Name:        AppName,
		Description: "Minimalist Spotify desktop client",
		Logger:      logger,
		LogLevel:    slog.LevelInfo,
		Services: []application.Service{
			application.NewService(systemService),
			application.NewService(authService),
			application.NewService(playerService),
			application.NewService(libraryService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(distFS),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			if err := soloistEngine.Close(); err != nil {
				logger.Warn("soloist shutdown error", "error", err)
			}
			if err := metaEngine.Close(); err != nil {
				logger.Warn("metadata engine shutdown error", "error", err)
			}
		},
	})

	bus.SetApp(wailsApp)
	authService.SetURLOpener(wailsApp.Browser.OpenURL)

	go func() {
		if _, err := metaEngine.RestoreSession(context.Background()); err != nil {
			logger.Warn("restore session failed", "error", err)
		}
	}()

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            AppName,
		Width:            1120,
		Height:           720,
		MinWidth:         880,
		MinHeight:        580,
		BackgroundColour: application.NewRGB(10, 10, 11),
		URL:              "/",
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 38,
		},
	})

	return wailsApp.Run()
}
