package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"runtime/debug"
	"time"

	"spotygo/internal/api"
	"spotygo/internal/domain"
	"spotygo/internal/nowplaying"
	"spotygo/internal/playback"
	"spotygo/internal/service"
	"spotygo/internal/soloist"
	"spotygo/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	AppName    = "SpotyGo"
	AppVersion = "0.1.3"

	memoryLimit         = 64 << 20
	playbackStopTimeout = 3 * time.Second
)

func Run(embeddedAssets fs.FS) error {
	debug.SetMemoryLimit(memoryLimit)
	debug.SetGCPercent(50)

	distFS, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		return fmt.Errorf("prepare frontend assets: %w", err)
	}

	outputErr := redirectOutput(AppName)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if outputErr != nil {
		logger.Warn("redirect output to log file failed", "error", outputErr)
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

	tokenStore, err := storage.NewTokenStore(AppName)
	if err != nil {
		return fmt.Errorf("init token store: %w", err)
	}

	sessionStore, err := storage.NewSessionStore(AppName)
	if err != nil {
		return fmt.Errorf("init playback session store: %w", err)
	}

	volumeStore, err := storage.NewVolumeStore(AppName)
	if err != nil {
		return fmt.Errorf("init volume store: %w", err)
	}

	bus := newWailsEventBus()

	authClient := api.NewAuthClient(logger, tokenStore, bus)
	authClient.Configure(initialSettings.SpotifyClientID, initialSettings.OAuthRedirectPort)

	libraryClient := api.NewClient(authClient)
	libraryClient.SetImageSize(initialSettings.ImageSize)

	soloistEngine := soloist.NewEngine(logger, bus, volumeStore, AppName)
	soloistEngine.Configure(initialSettings)
	player := playback.NewPlayer(logger, soloistEngine, libraryClient, bus, sessionStore)
	authClient.Observe(func(status domain.AuthStatus) {
		libraryClient.ResetSession()
		if status.Authenticated {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), playbackStopTimeout)
			defer cancel()
			if err := player.Stop(ctx); err != nil {
				logger.Warn("stop playback on sign out failed", "error", err)
			}
		}()
	})

	systemService := service.NewSystemService(AppName, AppVersion)
	authService := service.NewAuthService(authClient)
	playerService := service.NewPlayerService(player, soloistEngine, libraryClient)
	libraryService := service.NewLibraryService(libraryClient)

	applySettings := func(ctx context.Context, prev, next domain.AppSettings) error {
		authClient.Configure(next.SpotifyClientID, next.OAuthRedirectPort)
		libraryClient.SetImageSize(next.ImageSize)
		soloistEngine.Configure(next)

		soloistChanged := prev.AudioDevice != next.AudioDevice ||
			prev.ExclusiveAudio != next.ExclusiveAudio ||
			prev.VolumeNormalization != next.VolumeNormalization ||
			prev.SoloistPath != next.SoloistPath

		if !soloistChanged {
			return nil
		}

		return soloistEngine.Restart(ctx, next)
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
			player.Close()
			if err := soloistEngine.Close(); err != nil {
				logger.Warn("soloist shutdown error", "error", err)
			}
		},
	})

	bus.SetApp(wailsApp)
	authClient.SetURLOpener(wailsApp.Browser.OpenURL)
	authService.SetURLOpener(wailsApp.Browser.OpenURL)

	mediaSession := nowplaying.NewSession(logger, playerService, application.InvokeAsync)
	bus.ObservePlayer(mediaSession.Publish)
	mediaSession.Start()

	go func() {
		if err := soloistEngine.Start(context.Background()); err != nil {
			logger.Warn("soloist unavailable at startup", "error", err)
		}
	}()

	go func() {
		if _, err := authClient.RestoreSession(context.Background()); err != nil {
			logger.Warn("restore oauth session failed", "error", err)
		}
	}()

	window := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            AppName,
		Width:            1120,
		Height:           720,
		MinWidth:         880,
		MinHeight:        580,
		BackgroundColour: application.NewRGB(5, 5, 5),
		URL:              "/",
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 38,
		},
	})
	enableSmoothZoom(window)
	enableSeamlessBackdrop(window)

	return wailsApp.Run()
}
