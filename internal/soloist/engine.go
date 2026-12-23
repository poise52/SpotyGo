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
	"regexp"
	"runtime"
	"strconv"
	"strings"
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
	settings  domain.AppSettings
	cmd       *exec.Cmd
	conn      *websocket.Conn
	writeMu   sync.Mutex
	cancelRun context.CancelFunc
	done      chan struct{}

	state             domain.PlayerState
	auth              domain.AuthStatus
	isActive          bool
	queueRefreshTimer *time.Timer
}

const jamContextPrefix = "spotify:list:jam-list:"

var (
	soloistExpiryPattern    = regexp.MustCompile(`(?i)expir\w*[:\s]+(\d{4}-\d{2}-\d{2})`)
	soloistBuildDatePattern = regexp.MustCompile(`\((\d{8})\)`)
)

var _ domain.PlayerEngine = (*Engine)(nil)

func NewEngine(log *slog.Logger, bus domain.EventBus, deviceName string) *Engine {
	defaults := domain.DefaultAppSettings()
	return &Engine{
		log:        log,
		bus:        bus,
		deviceName: deviceName,
		settings:   defaults,
		state: domain.PlayerState{
			Status:     domain.StatusStopped,
			Volume:     defaults.InitialVolume,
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

func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	running := e.conn != nil
	e.mu.RUnlock()
	return running
}

func (e *Engine) Restart(ctx context.Context, settings domain.AppSettings) error {
	normalized := normalizeSoloistSettings(settings)
	if _, err := findSoloistBinary(normalized.SoloistPath); err != nil {
		return err
	}
	if err := e.Close(); err != nil {
		return err
	}
	e.Configure(normalized)
	return e.Start(ctx)
}

func (e *Engine) Start(ctx context.Context) error {
	e.mu.RLock()
	settings := e.settings
	e.mu.RUnlock()

	binPath, err := findSoloistBinary(settings.SoloistPath)
	if err != nil {
		return err
	}

	port, err := findFreePort()
	if err != nil {
		return fmt.Errorf("pick free loopback port: %w", err)
	}
	wsAddr := fmt.Sprintf("127.0.0.1:%d", port)

	args := buildSoloistArgs(e.deviceName, wsAddr, settings)
	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, binPath, args...)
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
		_ = cmd.Wait()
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
	go e.requestSnapshot(runCtx)

	e.log.Info("soloist audio engine started", "ws", wsAddr, "bin", binPath)
	return nil
}

func (e *Engine) requestSnapshot(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = e.sendCommand(reqCtx, map[string]any{"command": "get_state"})
	_ = e.sendCommand(reqCtx, map[string]any{"command": "get_queue", "limit": 50})
}

func (e *Engine) Info() domain.SoloistInfo {
	e.mu.RLock()
	customPath := e.settings.SoloistPath
	e.mu.RUnlock()

	deviceCtx, deviceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	devices := listAudioDevices(deviceCtx)
	deviceCancel()

	binPath, err := findSoloistBinary(customPath)
	if err != nil {
		return domain.SoloistInfo{
			Found:         false,
			ExpiresInDays: -1,
			AudioDevices:  devices,
		}
	}

	versionCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := exec.CommandContext(versionCtx, binPath, "--version").CombinedOutput()
	version := strings.TrimSpace(string(out))
	expiresInDays := -1
	if err == nil {
		expiresInDays = parseSoloistExpiry(version)
	}

	return domain.SoloistInfo{
		Found:         true,
		Path:          binPath,
		Version:       version,
		ExpiresInDays: expiresInDays,
		AudioDevices:  devices,
	}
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
		e.handleMessage(ctx, data)
	}
}

func (e *Engine) handleMessage(ctx context.Context, raw []byte) {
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
		wasAuth := e.auth.Authenticated
		e.auth.Authenticated = msg.LoggedIn
		e.auth.IsPremium = msg.LoggedIn
		e.isActive = msg.IsActive
		if msg.DeviceName != "" {
			e.state.DeviceName = msg.DeviceName
		}
		e.mu.Unlock()
		if msg.LoggedIn && !wasAuth {
			go e.requestSnapshot(ctx)
		}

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
		e.state.IsJam = strings.HasPrefix(e.state.ContextURI, jamContextPrefix)
		e.state.PositionMs = msg.Position.PositionMs
		e.state.UpdatedAtMs = msg.Position.TimestampMs
		if e.state.UpdatedAtMs == 0 {
			e.state.UpdatedAtMs = now
		}
		e.state.Volume = msg.Volume
		e.state.Shuffle = msg.Options.Shuffle
		e.state.SmartShuffle = strings.EqualFold(msg.Options.Modes["context_enhancement"], "RECOMMENDATION")
		e.state.Repeat = mapRepeat(msg.Options.Repeat)
		e.isActive = msg.IsActive
		needsQueueRefresh := false
		if msg.Status != "idle" {
			if len(e.state.Queue) == 0 {
				needsQueueRefresh = true
			} else {
				checkLimit := min(5, len(e.state.Queue))
				for i := 0; i < checkLimit; i++ {
					if e.state.Queue[i].Name == "" {
						needsQueueRefresh = true
						break
					}
				}
			}
		}
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)
		if needsQueueRefresh {
			e.scheduleQueueRefresh(ctx)
		}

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
		e.scheduleQueueRefresh(ctx)

	case "context_changed":
		var msg wsContextChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		e.mu.Lock()
		e.state.ContextURI = msg.Context.URI
		e.state.IsJam = strings.HasPrefix(e.state.ContextURI, jamContextPrefix)
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)
		e.scheduleQueueRefresh(ctx)

	case "queue_changed", "queue":
		var msg wsQueueChanged
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		decoratedCount := 0
		for _, entry := range msg.Upcoming {
			if entry.Item.Decorations.Identity != nil && strings.TrimSpace(entry.Item.Decorations.Identity.Name) != "" {
				decoratedCount++
			}
		}
		if len(msg.Upcoming) > 0 && decoratedCount < len(msg.Upcoming) {
			e.scheduleQueueRefresh(ctx)
			return
		}
		e.mu.Lock()
		known := make(map[string]domain.Track, len(e.state.Queue)+len(e.state.Previous)+1)
		if e.state.Track != nil && e.state.Track.Name != "" {
			known[e.state.Track.URI] = *e.state.Track
		}
		for _, t := range e.state.Previous {
			if t.Name != "" {
				known[t.URI] = t
			}
		}
		for _, t := range e.state.Queue {
			if t.Name != "" {
				known[t.URI] = t
			}
		}
		e.state.Queue = mapQueueEntries(msg.Upcoming, known)
		e.state.Previous = mapQueueEntries(msg.Previous, known)
		e.state.IsJam = strings.HasPrefix(e.state.ContextURI, jamContextPrefix)
		snap := e.state
		e.mu.Unlock()
		e.emitState(snap)

	case "command_result":
		var res wsCommandResult
		if json.Unmarshal(raw, &res) != nil {
			return
		}
		if !res.Success && res.Error != "" {
			e.log.Warn("soloist command failed", "command", res.Command, "error", res.Error)
		}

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
		e.state.SmartShuffle = strings.EqualFold(msg.Options.Modes["context_enhancement"], "RECOMMENDATION")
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
		e.isActive = msg.IsActive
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

func (e *Engine) IsActive() bool {
	e.mu.RLock()
	active := e.isActive
	e.mu.RUnlock()
	return active
}

func (e *Engine) Activate(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "activate"})
}

func (e *Engine) Deactivate(ctx context.Context) error {
	_ = e.Pause(ctx)
	err := e.sendCommand(ctx, map[string]any{"command": "deactivate"})
	e.mu.Lock()
	e.isActive = false
	e.state.IsJam = false
	e.state.Status = domain.StatusStopped
	snap := e.state
	e.mu.Unlock()
	e.emitState(snap)
	return err
}

func (e *Engine) SetVolume(ctx context.Context, volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	return e.sendCommand(ctx, map[string]any{
		"command": "set_volume",
		"volume":  volume,
	})
}

func (e *Engine) SetShuffle(ctx context.Context, enabled bool) error {
	return e.sendCommand(ctx, map[string]any{
		"command": "set_shuffle",
		"enabled": enabled,
	})
}

func (e *Engine) scheduleQueueRefresh(ctx context.Context) {
	e.mu.Lock()
	if e.queueRefreshTimer != nil {
		e.queueRefreshTimer.Stop()
	}
	e.queueRefreshTimer = time.AfterFunc(80*time.Millisecond, func() {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_ = e.sendCommand(reqCtx, map[string]any{"command": "get_queue", "limit": 50})
	})
	e.mu.Unlock()
}

func (e *Engine) RefreshQueue(ctx context.Context) error {
	return e.sendCommand(ctx, map[string]any{"command": "get_queue", "limit": 50})
}

func (e *Engine) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	switch mode {
	case domain.RepeatContext:
		return e.sendCommand(ctx, map[string]any{"command": "set_repeat_context", "enabled": true})
	case domain.RepeatTrack:
		return e.sendCommand(ctx, map[string]any{"command": "set_repeat_track", "enabled": true})
	default:
		if err := e.sendCommand(ctx, map[string]any{"command": "set_repeat_track", "enabled": false}); err != nil {
			return err
		}
		return e.sendCommand(ctx, map[string]any{"command": "set_repeat_context", "enabled": false})
	}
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
	if e.queueRefreshTimer != nil {
		e.queueRefreshTimer.Stop()
		e.queueRefreshTimer = nil
	}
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
	if cmd != nil && cmd.Process != nil {
		waitCh := make(chan struct{})
		go func() {
			defer close(waitCh)
			_ = cmd.Wait()
		}()
		if runtime.GOOS == "windows" {
			_ = cmd.Process.Kill()
		} else if err := cmd.Process.Signal(os.Interrupt); err != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-waitCh:
		case <-time.After(1500 * time.Millisecond):
			if cancel != nil {
				cancel()
			}
			<-waitCh
		}
	}
	if cancel != nil {
		cancel()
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

func normalizeSoloistSettings(s domain.AppSettings) domain.AppSettings {
	s.AudioDevice = strings.TrimSpace(s.AudioDevice)
	s.SoloistPath = strings.TrimSpace(s.SoloistPath)
	switch strings.ToLower(strings.TrimSpace(s.VolumeNormalization)) {
	case "off", "quiet", "normal", "loud", "auto":
		s.VolumeNormalization = strings.ToLower(strings.TrimSpace(s.VolumeNormalization))
	default:
		s.VolumeNormalization = "auto"
	}
	if s.InitialVolume < 0 {
		s.InitialVolume = 0
	}
	if s.InitialVolume > 100 {
		s.InitialVolume = 100
	}
	return s
}

func buildSoloistArgs(deviceName, wsAddr string, settings domain.AppSettings) []string {
	args := []string{
		"--device-name", deviceName,
		"--integrator-name", "SpotyGo",
		"--ws", wsAddr,
		"--initial-volume", strconv.Itoa(settings.InitialVolume),
	}
	if settings.AudioDevice != "" {
		args = append(args, "--audio-device", settings.AudioDevice)
	}
	if settings.ExclusiveAudio {
		args = append(args, "--exclusive")
	}
	if settings.VolumeNormalization != "" {
		args = append(args, "--volume-normalization", settings.VolumeNormalization)
	}
	return args
}

func findSoloistBinary(customPath string) (string, error) {
	if trimmed := strings.TrimSpace(customPath); trimmed != "" {
		if isRegularFile(trimmed) {
			return trimmed, nil
		}
		return "", fmt.Errorf("configured soloist binary not found: %s", trimmed)
	}
	if envBin := strings.TrimSpace(os.Getenv("SPOTYGO_SOLOIST_BIN")); envBin != "" {
		if isRegularFile(envBin) {
			return envBin, nil
		}
	}

	binName := "soloist"
	if runtime.GOOS == "windows" {
		binName = "soloist.exe"
	}

	if path, err := exec.LookPath(binName); err == nil {
		return path, nil
	}

	candidates := make([]string, 0, 6)
	if exePath, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exePath), binName))
	}

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "SpotyGo", binName))
		}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", binName))
		}
	} else {
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", binName))
		}
		candidates = append(candidates, "/usr/local/bin/"+binName)
	}
	candidates = append(candidates, "."+string(os.PathSeparator)+binName)

	for _, c := range candidates {
		if isRegularFile(c) {
			return c, nil
		}
	}
	return "", fmt.Errorf("soloist binary not found (place %s in PATH, ~/.local/bin, or set SPOTYGO_SOLOIST_BIN)", binName)
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func parseSoloistExpiry(version string) int {
	if match := soloistExpiryPattern.FindStringSubmatch(version); len(match) == 2 {
		if exp, err := time.Parse("2006-01-02", match[1]); err == nil {
			days := int(time.Until(exp).Hours() / 24)
			if days < 0 {
				return 0
			}
			return days
		}
	}
	if match := soloistBuildDatePattern.FindStringSubmatch(version); len(match) == 2 {
		if built, err := time.Parse("20060102", match[1]); err == nil {
			exp := built.AddDate(0, 0, 90)
			days := int(time.Until(exp).Hours() / 24)
			if days < 0 {
				return 0
			}
			return days
		}
	}
	return -1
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
