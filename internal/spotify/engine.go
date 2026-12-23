package spotify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"

	"spotygo/internal/domain"
	"spotygo/internal/storage"

	"github.com/devgianlu/go-librespot/daemon"
	"github.com/devgianlu/go-librespot/mpris"
)

type Engine struct {
	log          *slog.Logger
	store        *storage.StateStore
	bus          domain.EventBus
	deviceName   string
	metadataOnly bool

	mu           sync.Mutex
	bridge       *bridgeServer
	daemonApp    *daemon.App
	cancelRun    context.CancelFunc
	runDone      chan struct{}
	lastCredType string
	imageSize    string
	audioDevice  string
	initialVol   int
	normOff      bool
}

var _ domain.PlayerEngine = (*Engine)(nil)

func NewMetadataEngine(log *slog.Logger, store *storage.StateStore, bus domain.EventBus, deviceName string) *Engine {
	e := NewEngine(log, store, bus, deviceName)
	e.metadataOnly = true
	return e
}

func NewEngine(log *slog.Logger, store *storage.StateStore, bus domain.EventBus, deviceName string) *Engine {
	defaults := domain.DefaultAppSettings()
	return &Engine{
		log:        log,
		store:      store,
		bus:        bus,
		deviceName: deviceName,
		imageSize:  defaults.ImageSize,
		initialVol: defaults.InitialVolume,
		normOff:    defaults.VolumeNormalization == "off",
	}
}

func (e *Engine) Configure(settings domain.AppSettings) {
	e.mu.Lock()
	defer e.mu.Unlock()

	switch strings.ToLower(strings.TrimSpace(settings.ImageSize)) {
	case "default", "small", "medium", "large", "xlarge":
		e.imageSize = strings.ToLower(strings.TrimSpace(settings.ImageSize))
	default:
		e.imageSize = "medium"
	}

	e.audioDevice = strings.TrimSpace(settings.AudioDevice)

	vol := settings.InitialVolume
	if vol < 0 {
		vol = 0
	}
	if vol > 100 {
		vol = 100
	}
	e.initialVol = vol
	e.normOff = strings.EqualFold(strings.TrimSpace(settings.VolumeNormalization), "off")
}

func (e *Engine) SetMetadataOnly(enabled bool) {
	e.mu.Lock()
	e.metadataOnly = enabled
	e.mu.Unlock()
}

func (e *Engine) IsMetadataOnly() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.metadataOnly
}

func (e *Engine) RestartIfRunning(ctx context.Context) error {
	e.mu.Lock()
	running := e.daemonApp != nil
	credType := e.lastCredType
	e.mu.Unlock()

	if !running || credType == "" {
		return nil
	}
	return e.startDaemon(credType)
}

func (e *Engine) RestoreSession(ctx context.Context) (domain.AuthStatus, error) {
	if !e.store.HasCredentials() {
		return domain.AuthStatus{Authenticated: false}, nil
	}

	credType := "zeroconf"
	if e.metadataOnly {
		credType = "device_auth"
	}
	if err := e.startDaemon(credType); err != nil {
		return domain.AuthStatus{}, err
	}
	return e.AuthStatus(), nil
}

func (e *Engine) LoginOAuth(ctx context.Context) (domain.AuthStatus, error) {
	if err := e.startDaemon("device_auth"); err != nil {
		return domain.AuthStatus{}, err
	}
	return e.AuthStatus(), nil
}

func (e *Engine) StartZeroconf(ctx context.Context) error {
	return e.startDaemon("zeroconf")
}

func (e *Engine) Logout(ctx context.Context) error {
	e.stopDaemon()

	if err := e.store.ClearCredentials(); err != nil {
		return fmt.Errorf("clear credentials: %w", err)
	}

	if e.bus != nil {
		e.bus.Emit(domain.EventAuthCode, nil)
		e.bus.Emit(domain.EventAuthChanged, domain.AuthStatus{Authenticated: false})
		if !e.metadataOnly {
			e.bus.Emit(domain.EventPlayerState, domain.PlayerState{
				Status:     domain.StatusStopped,
				Volume:     80,
				Repeat:     domain.RepeatOff,
				DeviceName: e.deviceName,
			})
		}
	}
	return nil
}

func (e *Engine) startDaemon(credType string) error {
	e.stopDaemon()

	e.mu.Lock()
	defer e.mu.Unlock()

	logger := newSlogAdapter(e.log.With("component", "librespot"))
	bridge := newBridgeServer(e.log, e.bus, e.deviceName, !e.metadataOnly)

	var mediaPlayer mpris.Server
	if e.metadataOnly {
		mediaPlayer = mpris.DummyServer{}
	} else if np, err := mpris.NewServer(logger); err == nil {
		mediaPlayer = np
	} else {
		e.log.Warn("macOS Now Playing unavailable, falling back to dummy", "error", err)
		mediaPlayer = mpris.DummyServer{}
	}

	cfg := &daemon.Config{
		DeviceName:            e.deviceName,
		DeviceType:            "computer",
		AudioBackend:          defaultAudioBackend(),
		AudioDevice:           e.audioDevice,
		Bitrate:               320,
		VolumeSteps:           100,
		InitialVolume:         uint32(e.initialVol),
		ImageSize:             e.imageSize,
		NormalisationDisabled: e.normOff,
		Metadata: daemon.MetadataConfig{
			Enabled:      true,
			ContextSweep: true,
			MaxTracks:    150,
		},
		Search: daemon.SearchConfig{
			Enabled: true,
		},
		Credentials: daemon.CredentialsConfig{
			Type: credType,
			Zeroconf: daemon.ZeroconfCredentials{
				PersistCredentials: true,
			},
		},
	}

	app, err := daemon.New(&daemon.Options{
		Logger:      logger,
		Config:      cfg,
		StateStore:  e.store,
		APIServer:   bridge,
		MediaPlayer: mediaPlayer,
	})
	if err != nil {
		_ = bridge.Close()
		return fmt.Errorf("init go-librespot daemon: %w", err)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	e.bridge = bridge
	e.daemonApp = app
	e.cancelRun = cancel
	e.runDone = done
	e.lastCredType = credType

	go func() {
		defer close(done)
		if err := app.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			e.log.Error("go-librespot daemon stopped with error", "error", err)
			e.emitDaemonError(err)
		}
	}()

	return nil
}

func (e *Engine) stopDaemon() {
	e.mu.Lock()
	cancel := e.cancelRun
	app := e.daemonApp
	done := e.runDone
	e.cancelRun = nil
	e.daemonApp = nil
	e.bridge = nil
	e.runDone = nil
	e.lastCredType = ""
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if app != nil {
		_ = app.Close()
	}
	if done != nil {
		<-done
	}
}

func (e *Engine) Request(ctx context.Context, reqType daemon.ApiRequestType, data any) (any, error) {
	e.mu.Lock()
	bridge := e.bridge
	e.mu.Unlock()

	if bridge == nil {
		return nil, domain.ErrNotAuthenticated
	}
	return bridge.Request(ctx, reqType, data)
}

func (e *Engine) Play(ctx context.Context, uri string, contextURI string) error {
	if uri == "" && contextURI == "" {
		return domain.ErrInvalidURI
	}

	payload := daemon.ApiPlay{Uri: uri}
	if contextURI != "" {
		payload = daemon.ApiPlay{
			Uri:       contextURI,
			SkipToUri: uri,
		}
	}

	_, err := e.Request(ctx, daemon.ApiRequestTypePlay, payload)
	return err
}

func (e *Engine) Resume(ctx context.Context) error {
	_, err := e.Request(ctx, daemon.ApiRequestTypeResume, nil)
	return err
}

func (e *Engine) Pause(ctx context.Context) error {
	_, err := e.Request(ctx, daemon.ApiRequestTypePause, nil)
	return err
}

func (e *Engine) TogglePlay(ctx context.Context) error {
	_, err := e.Request(ctx, daemon.ApiRequestTypePlayPause, nil)
	return err
}

func (e *Engine) Next(ctx context.Context) error {
	_, err := e.Request(ctx, daemon.ApiRequestTypeNext, daemon.ApiNext{})
	return err
}

func (e *Engine) Prev(ctx context.Context) error {
	allowSeek := true
	_, err := e.Request(ctx, daemon.ApiRequestTypePrev, daemon.ApiPrev{AllowSeeking: &allowSeek})
	return err
}

func (e *Engine) Seek(ctx context.Context, positionMs int64) error {
	if positionMs < 0 {
		positionMs = 0
	}
	_, err := e.Request(ctx, daemon.ApiRequestTypeSeek, daemon.ApiSeek{Position: positionMs})
	return err
}

func (e *Engine) SetVolume(ctx context.Context, volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	_, err := e.Request(ctx, daemon.ApiRequestTypeSetVolume, daemon.ApiSetVolume{Volume: int32(volume)})
	return err
}

func (e *Engine) SetShuffle(ctx context.Context, enabled bool) error {
	_, err := e.Request(ctx, daemon.ApiRequestTypeSetShufflingContext, enabled)
	return err
}

func (e *Engine) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	switch mode {
	case domain.RepeatTrack:
		_, err := e.Request(ctx, daemon.ApiRequestTypeSetRepeatingTrack, true)
		return err
	case domain.RepeatContext:
		if _, err := e.Request(ctx, daemon.ApiRequestTypeSetRepeatingTrack, false); err != nil {
			return err
		}
		_, err := e.Request(ctx, daemon.ApiRequestTypeSetRepeatingContext, true)
		return err
	default:
		if _, err := e.Request(ctx, daemon.ApiRequestTypeSetRepeatingTrack, false); err != nil {
			return err
		}
		_, err := e.Request(ctx, daemon.ApiRequestTypeSetRepeatingContext, false)
		return err
	}
}

func (e *Engine) AddToQueue(ctx context.Context, trackURI string) error {
	if trackURI == "" {
		return domain.ErrInvalidURI
	}
	_, err := e.Request(ctx, daemon.ApiRequestTypeAddToQueue, trackURI)
	return err
}

func (e *Engine) AuthStatus() domain.AuthStatus {
	e.mu.Lock()
	bridge := e.bridge
	e.mu.Unlock()
	if bridge == nil {
		return domain.AuthStatus{Authenticated: false}
	}
	return bridge.AuthStatus()
}

func (e *Engine) State() domain.PlayerState {
	e.mu.Lock()
	bridge := e.bridge
	e.mu.Unlock()
	if bridge == nil {
		return domain.PlayerState{
			Status:     domain.StatusStopped,
			Volume:     80,
			Repeat:     domain.RepeatOff,
			DeviceName: e.deviceName,
		}
	}
	return bridge.State()
}

func (e *Engine) Close() error {
	e.stopDaemon()
	return nil
}

func (e *Engine) emitDaemonError(err error) {
	if e.bus == nil {
		return
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "premium"):
		e.bus.Emit(domain.EventAppError, domain.NewAppError(domain.ErrCodePremiumRequired, "Нужен Spotify Premium для воспроизведения", err))
	case strings.Contains(msg, "network") || strings.Contains(msg, "dial") || strings.Contains(msg, "eof"):
		e.bus.Emit(domain.EventAppError, domain.NewAppError(domain.ErrCodeNetwork, "Сетевая ошибка Spotify", err))
	default:
		e.bus.Emit(domain.EventAppError, domain.NewAppError(domain.ErrCodeUnknown, err.Error(), err))
	}
}

func defaultAudioBackend() string {
	switch runtime.GOOS {
	case "darwin":
		return "audio-toolbox"
	case "windows":
		return "wasapi"
	default:
		return "pulseaudio"
	}
}
