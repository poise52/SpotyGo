package soloist

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	jamContextPrefix    = "spotify:list:jam-list:"
	queueBroadcastLimit = 10
	queueRefreshDelay   = 80 * time.Millisecond
	stateCheckDelay     = time.Second
	commandTimeout      = 2 * time.Second
)

type Engine struct {
	log        *slog.Logger
	bus        domain.EventBus
	deviceName string

	lifecycle sync.Mutex
	stop      context.CancelFunc
	done      chan struct{}

	volume *volumeMemory
	scale  *volumeScale

	writeMu  sync.Mutex
	notifyMu sync.Mutex

	mu                sync.RWMutex
	settings          domain.AppSettings
	status            domain.SoloistStatus
	conn              *websocket.Conn
	observer          func(domain.EngineUpdate)
	state             domain.PlayerState
	loggedIn          bool
	isActive          bool
	queueRequests     int
	queueRefreshTimer *time.Timer
	stateCheckTimer   *time.Timer
	linkTimer         *time.Timer
}

var _ domain.PlayerEngine = (*Engine)(nil)

func NewEngine(log *slog.Logger, bus domain.EventBus, volumes domain.VolumeStore, deviceName string) *Engine {
	volume, scale := newVolumeMemory(log, volumes), newVolumeScale()
	return &Engine{
		log:        log,
		bus:        bus,
		deviceName: deviceName,
		volume:     volume,
		scale:      scale,
		settings:   domain.DefaultAppSettings(),
		status:     domain.SoloistStarting,
		state: domain.PlayerState{
			Status:     domain.StatusStopped,
			Volume:     scale.fromEngine(volume.recall()),
			Repeat:     domain.RepeatOff,
			DeviceName: deviceName,
		},
	}
}

func (e *Engine) Configure(settings domain.AppSettings) {
	e.mu.Lock()
	e.settings = normalizeSoloistSettings(settings)
	e.mu.Unlock()
}

func (e *Engine) Observe(observer func(domain.EngineUpdate)) {
	e.mu.Lock()
	e.observer = observer
	e.mu.Unlock()
}

func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.conn != nil
}

func (e *Engine) IsActive() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.isActive
}

func (e *Engine) State() domain.PlayerState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state
}

func (e *Engine) Play(ctx context.Context, uri string, contextURI string) error {
	target := uri
	if target == "" {
		target = contextURI
	}
	if target == "" {
		return domain.ErrInvalidURI
	}
	return e.sendCommand(ctx, map[string]any{"command": "play", "uri": target})
}

func (e *Engine) Resume(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "play"})
}

func (e *Engine) Pause(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "pause"})
}

func (e *Engine) TogglePlay(ctx context.Context) error {
	switch e.State().Status {
	case domain.StatusPlaying, domain.StatusLoading:
		return e.Pause(ctx)
	default:
		return e.Resume(ctx)
	}
}

func (e *Engine) Next(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "skip_next"})
}

func (e *Engine) Prev(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "skip_prev"})
}

func (e *Engine) Seek(ctx context.Context, positionMs int64) error {
	return e.sendCommand(ctx, map[string]any{
		"command":     "seek",
		"position_ms": max(0, positionMs),
	})
}

func (e *Engine) Activate(ctx context.Context) error {
	e.mu.RLock()
	unlinked := e.status == domain.SoloistNotLinked
	e.mu.RUnlock()
	if unlinked {
		return domain.ErrEngineNotLinked
	}
	return e.sendCommand(ctx, map[string]any{"command": "activate"})
}

func (e *Engine) Deactivate(ctx context.Context) error {
	e.mu.RLock()
	active := e.isActive
	e.mu.RUnlock()
	if active {
		_ = e.Pause(ctx)
	}
	err := e.sendCommand(ctx, map[string]any{"command": "deactivate"})
	e.mu.Lock()
	e.isActive = false
	e.state.IsJam = false
	e.state.Status = domain.StatusStopped
	e.state.Track = nil
	e.state.Queue, e.state.Previous = nil, nil
	e.state.ContextURI = ""
	e.state.PositionMs, e.state.DurationMs = 0, 0
	e.mu.Unlock()
	e.notify(false)
	if errors.Is(err, domain.ErrEngineOffline) {
		return nil
	}
	return err
}

func (e *Engine) SetVolume(ctx context.Context, volume int) error {
	percent := e.scale.toEngine(volume)
	if err := e.sendCommand(ctx, map[string]any{"command": "set_volume", "volume": percent}); err != nil {
		return err
	}
	e.volume.remember(percent)
	return nil
}

func (e *Engine) SetShuffle(ctx context.Context, enabled bool) error {
	return e.sendCommand(ctx, map[string]any{"command": "set_shuffle", "enabled": enabled})
}

func (e *Engine) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	if mode == domain.RepeatTrack {
		return e.sendRepeat(ctx, "set_repeat_context", false, "set_repeat_track", true)
	}
	return e.sendRepeat(ctx, "set_repeat_track", false, "set_repeat_context", mode == domain.RepeatContext)
}

func (e *Engine) sendRepeat(ctx context.Context, first string, firstOn bool, second string, secondOn bool) error {
	if err := e.sendCommand(ctx, map[string]any{"command": first, "enabled": firstOn}); err != nil {
		return err
	}
	return e.sendCommand(ctx, map[string]any{"command": second, "enabled": secondOn})
}

func (e *Engine) AddToQueue(ctx context.Context, trackURI string) error {
	if trackURI == "" {
		return domain.ErrInvalidURI
	}
	return e.sendCommand(ctx, map[string]any{"command": "add_to_queue", "uri": trackURI})
}

func (e *Engine) RefreshQueue(ctx context.Context) error {
	e.mu.Lock()
	e.queueRequests++
	e.mu.Unlock()

	err := e.sendCommand(ctx, map[string]any{"command": "get_queue", "limit": 0})
	if err != nil {
		e.mu.Lock()
		e.queueRequests = max(0, e.queueRequests-1)
		e.mu.Unlock()
	}
	return err
}

func (e *Engine) sendCommand(ctx context.Context, payload map[string]any) error {
	e.mu.RLock()
	conn := e.conn
	e.mu.RUnlock()
	if conn == nil {
		return domain.ErrEngineOffline
	}

	payload["type"] = "command"

	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commandTimeout)
	defer cancel()
	return wsjson.Write(writeCtx, conn, payload)
}

func (e *Engine) requestSnapshot(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := e.sendCommand(reqCtx, map[string]any{"command": "get_state"}); err != nil {
		e.log.Warn("request soloist state failed", "error", err)
		return
	}
	if err := e.RefreshQueue(reqCtx); err != nil {
		e.log.Warn("request soloist queue failed", "error", err)
	}
}

func (e *Engine) scheduleQueueRefresh(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.queueRefreshTimer != nil {
		e.queueRefreshTimer.Stop()
	}
	e.queueRefreshTimer = time.AfterFunc(queueRefreshDelay, func() {
		reqCtx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		if err := e.RefreshQueue(reqCtx); err != nil && ctx.Err() == nil {
			e.log.Warn("refresh soloist queue failed", "error", err)
		}
	})
}

func (e *Engine) scheduleRemoteStateCheck(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stateCheckTimer != nil {
		e.stateCheckTimer.Stop()
	}
	if e.isActive {
		return
	}
	e.stateCheckTimer = time.AfterFunc(stateCheckDelay, func() {
		e.mu.RLock()
		needed := e.conn != nil && !e.isActive
		e.mu.RUnlock()
		if !needed {
			return
		}
		reqCtx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		if err := e.sendCommand(reqCtx, map[string]any{"command": "get_state"}); err != nil && ctx.Err() == nil {
			e.log.Warn("check soloist state failed", "error", err)
		}
	})
}

func (e *Engine) notify(trackStarted bool) {
	e.notifyMu.Lock()
	defer e.notifyMu.Unlock()

	e.mu.RLock()
	observer := e.observer
	update := domain.EngineUpdate{
		State:        e.state,
		Active:       e.isActive,
		Connected:    e.conn != nil,
		TrackStarted: trackStarted,
	}
	e.mu.RUnlock()
	if observer != nil {
		observer(update)
	}
}

func (e *Engine) reportError(message string) {
	e.log.Warn("soloist error", "message", message)
	if e.bus != nil {
		e.bus.Emit(domain.EventAppError, domain.NewAppError(domain.ErrCodePlaybackEngine, message, nil))
	}
}
