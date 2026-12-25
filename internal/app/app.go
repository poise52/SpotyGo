package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"runtime/debug"
	"time"

	"spotygo/internal/api"
	"spotygo/internal/domain"
	"spotygo/internal/nowplaying"
	"spotygo/internal/output"
	"spotygo/internal/playback"
	"spotygo/internal/service"
	"spotygo/internal/soloist"
	"spotygo/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	AppName    = "SpotyGo"
	AppVersion = "0.1.5"

	memoryLimit         = 64 << 20
	playbackStopTimeout = 3 * time.Second
	previousExitTimeout = 3 * time.Second
)

func Run(embeddedAssets fs.FS) error {
	debug.SetMemoryLimit(memoryLimit)
	debug.SetGCPercent(50)

	distFS, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		return fmt.Errorf("prepare frontend assets: %w", err)
	}

	outputErr := output.Redirect(AppName, 0)
	logger := slog.New(slog.NewTextHandler(output.Stdout{}, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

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

	libraryStore, err := storage.NewLibraryStore(AppName)
	if err != nil {
		return fmt.Errorf("init library store: %w", err)
	}

	bus := newWailsEventBus()

	authClient := api.NewAuthClient(logger, tokenStore, bus)
	authClient.Configure(initialSettings.SpotifyClientID, initialSettings.OAuthRedirectPort)

	libraryClient := api.NewClient(logger, authClient, libraryStore)
	libraryClient.SetImageSize(initialSettings.ImageSize)

	soloistEngine := soloist.NewEngine(logger, bus, volumeStore, deviceName())
	soloistEngine.Configure(initialSettings)
	player := playback.NewPlayer(logger, soloistEngine, libraryClient, bus, sessionStore)
	authClient.Observe(func(status domain.AuthStatus) {
		libraryClient.ResetSession()
		if status.Authenticated {
			return
		}
		if err := libraryClient.ForgetLibrary(); err != nil {
			logger.Warn("forget saved library failed", "error", err)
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
	windows := newWindowSwitcher()

	applySettings := func(ctx context.Context, prev, next domain.AppSettings) error {
		soloistChanged := prev.AudioDevice != next.AudioDevice ||
			prev.ExclusiveAudio != next.ExclusiveAudio ||
			prev.VolumeNormalization != next.VolumeNormalization ||
			prev.SoloistPath != next.SoloistPath

		if soloistChanged {
			if err := soloistEngine.Restart(ctx, next); err != nil {
				return err
			}
		}
		authClient.Configure(next.SpotifyClientID, next.OAuthRedirectPort)
		libraryClient.SetImageSize(next.ImageSize)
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
			application.NewService(service.NewWindowService(windows)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(distFS),
		},
		SingleInstance: singleInstance(windows.Focus),
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		OnShutdown: func() {
			windows.Stop()
			player.Close()
			if err := soloistEngine.Close(); err != nil {
				logger.Warn("soloist shutdown error", "error", err)
			}
		},
	})

	if outputErr != nil {
		if err := output.Redirect(AppName, previousExitTimeout); err != nil {
			logger.Warn("redirect output to log file failed", "error", err)
		}
	}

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

	windows.Start(wailsApp)

	return wailsApp.Run()
}
