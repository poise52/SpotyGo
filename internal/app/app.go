package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"runtime/debug"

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
	debug.SetMemoryLimit(24 << 20)
	debug.SetGCPercent(50)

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

	settingsStore, err := storage.NewSettingsStore(AppName)
	if err != nil {
		return fmt.Errorf("init settings store: %w", err)
	}

	initialSettings, err := settingsStore.Load()
	if err != nil {
		logger.Warn("load settings failed, using defaults", "error", err)
		initialSettings = domain.DefaultAppSettings()
	}

	bus := newWailsEventBus()
	metaEngine := spotify.NewMetadataEngine(logger, store, bus, "SpotyGo-Meta")
	metaEngine.Configure(initialSettings)

	soloistEngine := soloist.NewEngine(logger, bus, AppName)
	soloistEngine.Configure(initialSettings)

	var playerEngine domain.PlayerEngine = metaEngine
	if initialSettings.AudioBackend == "go-librespot" {
		metaEngine.SetMetadataOnly(false)
	} else if err := soloistEngine.Start(context.Background()); err != nil {
		logger.Warn("soloist unavailable, falling back to go-librespot audio", "error", err)
		metaEngine.SetMetadataOnly(false)
	} else {
		playerEngine = soloistEngine
	}

	libraryClient := api.NewClient(metaEngine)
	libraryService := service.NewLibraryService(libraryClient)

	systemService := service.NewSystemService(AppName, AppVersion)
	authService := service.NewAuthService(metaEngine)
	playerService := service.NewPlayerService(playerEngine, libraryClient)

	applySettings := func(ctx context.Context, prev, next domain.AppSettings) error {
		prevMetaOnly := metaEngine.IsMetadataOnly()
		metaEngine.Configure(next)
		soloistEngine.Configure(next)

		audioChanged := prev.AudioBackend != next.AudioBackend ||
			prev.AudioDevice != next.AudioDevice ||
			prev.ExclusiveAudio != next.ExclusiveAudio ||
			prev.VolumeNormalization != next.VolumeNormalization ||
			prev.InitialVolume != next.InitialVolume ||
			prev.SoloistPath != next.SoloistPath

		if !audioChanged && prev.ImageSize == next.ImageSize {
			return nil
		}

		if next.AudioBackend == "go-librespot" {
			if err := soloistEngine.Close(); err != nil {
				logger.Warn("soloist shutdown error", "error", err)
			}
			metaEngine.SetMetadataOnly(false)
			playerService.SetEngine(metaEngine)
			if prev.ImageSize != next.ImageSize || prevMetaOnly || audioChanged {
				if err := metaEngine.RestartIfRunning(ctx); err != nil {
					return err
				}
			}
			bus.Emit(domain.EventPlayerState, metaEngine.State())
			return nil
		}

		if audioChanged || !soloistEngine.IsRunning() {
			if err := soloistEngine.Restart(ctx, next); err != nil {
				return err
			}
		}

		metaEngine.SetMetadataOnly(true)
		playerService.SetEngine(soloistEngine)
		if prev.ImageSize != next.ImageSize || !prevMetaOnly {
			if err := metaEngine.RestartIfRunning(ctx); err != nil {
				return err
			}
		}
		bus.Emit(domain.EventPlayerState, soloistEngine.State())
		return nil
	}

	settingsService := service.NewSettingsService(settingsStore, applySettings, soloistEngine.Info)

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
			application.NewService(settingsService),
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
