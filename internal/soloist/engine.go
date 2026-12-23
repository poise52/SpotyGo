package soloist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type Engine struct {
	log        *slog.Logger
	bus        domain.EventBus
	deviceName string

	mu        sync.RWMutex
	cmd       *exec.Cmd
	conn      *websocket.Conn
	writeMu   sync.Mutex
	cancelRun context.CancelFunc
	done      chan struct{}

	state domain.PlayerState
	auth  domain.AuthStatus
}

var _ domain.PlayerEngine = (*Engine)(nil)

func NewEngine(log *slog.Logger, bus domain.EventBus, deviceName string) *Engine {
	return &Engine{
		log:        log,
		bus:        bus,
		deviceName: deviceName,
		state: domain.PlayerState{
			Status:     domain.StatusStopped,
			Volume:     50,
			Repeat:     domain.RepeatOff,
			DeviceName: deviceName,
		},
	}
}

func (e *Engine) Start(ctx context.Context) error {
	binPath, err := findSoloistBinary()
	if err != nil {
		return err
	}

	port, err := findFreePort()
	if err != nil {
		return fmt.Errorf("pick free loopback port: %w", err)
	}
	wsAddr := fmt.Sprintf("127.0.0.1:%d", port)

	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, binPath,
		"--device-name", e.deviceName,
		"--integrator-name", "SpotyGo",
		"--ws", wsAddr,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("start soloist (%s): %w", binPath, err)
	}

	conn, err := dialWithRetry(ctx, "ws://"+wsAddr, 5*time.Second)
	if err != nil {
		cancel()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return fmt.Errorf("connect soloist websocket: %w", err)
	}
	conn.SetReadLimit(1 << 20)

	done := make(chan struct{})

	e.mu.Lock()
	e.cmd = cmd
	e.conn = conn
	e.cancelRun = cancel
	e.done = done
	e.mu.Unlock()

	go e.readLoop(runCtx, conn, done)

	e.log.Info("soloist audio engine started", "ws", wsAddr, "bin", binPath)
	return nil
}

func (e *Engine) readLoop(ctx context.Context, conn *websocket.Conn, done chan struct{}) {
	defer close(done)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() == nil {
				e.log.Warn("soloist websocket closed", "error", err)
			}
			return
		}
		e.handleMessage(data)
	}
}

func (e *Engine) handleMessage(raw []byte) {
	var env wsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}

	now := time.Now().UnixMilli()

	switch env.Type {
	case "auth_state":
		var msg wsAuthState
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.auth.Authenticated = msg.LoggedIn
		e.auth.IsPremium = msg.LoggedIn
		if msg.DeviceName != "" {
			e.state.DeviceName = msg.DeviceName
		}
		e.mu.Unlock()

	case "playback_state":
		var msg wsPlaybackState
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.Status = mapStatus(msg.Status)
		if track := mapItemToTrack(msg.Item); track != nil {
			if track.Name == "" && e.state.Track != nil && e.state.Track.URI == track.URI {
				track = e.state.Track
			}
			e.state.Track = track
			if track.DurationMs > 0 {
				e.state.DurationMs = track.DurationMs
			}
		} else if msg.Status == "idle" {
			e.state.Track = nil
			e.state.DurationMs = 0
		}
		e.state.ContextURI = msg.Context.URI
		e.state.PositionMs = msg.Position.PositionMs
		e.state.UpdatedAtMs = msg.Position.TimestampMs
		if e.state.UpdatedAtMs == 0 {
			e.state.UpdatedAtMs = now
		}
		e.state.Volume = msg.Volume
		e.state.Shuffle = msg.Options.Shuffle
		e.state.Repeat = mapRepeat(msg.Options.Repeat)
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "playback_changed":
		var msg wsPlaybackChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.Status = mapStatus(msg.Status)
		e.state.UpdatedAtMs = now
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "track_changed":
		var msg wsTrackChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		track := mapItemToTrack(msg.Item)
		if track == nil {
			return
		}
		e.mu.Lock()
		if track.Name != "" || e.state.Track == nil || e.state.Track.URI != track.URI {
			e.state.Track = track
		}
		if track.DurationMs > 0 {
			e.state.DurationMs = track.DurationMs
		}
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "position_sync":
		var msg wsPositionSync
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.PositionMs = msg.Position.PositionMs
		e.state.UpdatedAtMs = msg.Position.TimestampMs
		if e.state.UpdatedAtMs == 0 {
			e.state.UpdatedAtMs = now
		}
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "options_changed":
		var msg wsOptionsChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.Shuffle = msg.Options.Shuffle
		e.state.Repeat = mapRepeat(msg.Options.Repeat)
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "volume_changed":
		var msg wsVolumeChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.Volume = msg.Volume
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "device_changed":
		var msg wsDeviceChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		if msg.DeviceName != "" {
			e.state.DeviceName = msg.DeviceName
		}
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)
	}
}

func (e *Engine) sendCommand(ctx context.Context, payload map[string]any) error {
	e.mu.RLock()
	conn := e.conn
	e.mu.RUnlock()

	if conn == nil {
		return errors.New("soloist audio engine is not connected")
	}

	payload["type"] = "command"

	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	return wsjson.Write(ctx, conn, payload)
}

func (e *Engine) RestoreSession(ctx context.Context) (domain.AuthStatus, error) {
	return e.AuthStatus(), nil
}

func (e *Engine) LoginOAuth(ctx context.Context) (domain.AuthStatus, error) {
	return e.AuthStatus(), nil
}

func (e *Engine) StartZeroconf(ctx context.Context) error {
	return nil
}

func (e *Engine) Logout(ctx context.Context) error {
	return e.Pause(ctx)
}

func (e *Engine) AuthStatus() domain.AuthStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.auth
}

func (e *Engine) Play(ctx context.Context, uri string, contextURI string) error {
	target := uri
	if target == "" {
		target = contextURI
	}
	if target == "" {
		return domain.ErrInvalidURI
	}
	return e.sendCommand(ctx, map[string]any{
		"command": "play",
		"uri":     target,
	})
}

func (e *Engine) Resume(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "play"})
}

func (e *Engine) Pause(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "pause"})
}

func (e *Engine) TogglePlay(ctx context.Context) error {
	if e.State().Status == domain.StatusPlaying {
		return e.Pause(ctx)
	}
	return e.Resume(ctx)
}

func (e *Engine) Next(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "skip_next"})
}

func (e *Engine) Prev(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "skip_prev"})
}

func (e *Engine) Seek(ctx context.Context, positionMs int64) error {
	if positionMs < 0 {
		positionMs = 0
	}
	return e.sendCommand(ctx, map[string]any{
		"command":     "seek",
		"position_ms": positionMs,
	})
}

func (e *Engine) SetVolume(ctx context.Context, volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	return e.sendCommand(ctx, map[string]any{
		"command": "volume",
		"volume":  volume,
	})
}

func (e *Engine) SetShuffle(ctx context.Context, enabled bool) error {
	return e.sendCommand(ctx, map[string]any{
		"command": "shuffle",
		"shuffle": enabled,
	})
}

func (e *Engine) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	return e.sendCommand(ctx, map[string]any{
		"command": "repeat",
		"repeat":  string(mode),
	})
}

func (e *Engine) AddToQueue(ctx context.Context, trackURI string) error {
	if trackURI == "" {
		return domain.ErrInvalidURI
	}
	return e.sendCommand(ctx, map[string]any{
		"command": "add_to_queue",
		"uri":     trackURI,
	})
}

func (e *Engine) State() domain.PlayerState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state
}

func (e *Engine) Close() error {
	e.mu.Lock()
	cancel := e.cancelRun
	conn := e.conn
	cmd := e.cmd
	done := e.done
	e.cancelRun = nil
	e.conn = nil
	e.cmd = nil
	e.done = nil
	e.mu.Unlock()

	if conn != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "shutdown")
	}
	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		_, _ = cmd.Process.Wait()
	}
	if done != nil {
		<-done
	}
	return nil
}

func (e *Engine) emitState(state domain.PlayerState) {
	if e.bus != nil {
		e.bus.Emit(domain.EventPlayerState, state)
	}
}

func findSoloistBinary() (string, error) {
	if envBin := os.Getenv("SPOTYGO_SOLOIST_BIN"); envBin != "" {
		if _, err := os.Stat(envBin); err == nil {
			return envBin, nil
		}
	}
	if path, err := exec.LookPath("soloist"); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "soloist"),
		"/usr/local/bin/soloist",
		"./soloist",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", errors.New("soloist binary not found (put it in ~/.local/bin/soloist or set SPOTYGO_SOLOIST_BIN)")
}

func findFreePort() (int, error) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer lis.Close()
	return lis.Addr().(*net.TCPAddr).Port, nil
}

func dialWithRetry(ctx context.Context, url string, timeout time.Duration) (*websocket.Conn, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		dialCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		conn, _, err := websocket.Dial(dialCtx, url, nil)
		cancel()
		if err == nil {
			return conn, nil
		}
		lastErr = err
		time.Sleep(150 * time.Millisecond)
	}
	return nil, lastErr
}
