package soloist

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
)

const (
	dialTimeout      = 15 * time.Second
	dialRetryDelay   = 150 * time.Millisecond
	shutdownGrace    = 1500 * time.Millisecond
	restartDelayMin  = time.Second
	restartDelayMax  = 30 * time.Second
	stableRunPeriod  = time.Minute
	readLimitBytes   = 4 << 20
	engineLostNotice = "Soloist stopped unexpectedly, restarting"
)

var (
	errBinaryNotFound = errors.New("soloist binary not found")
	errKeyMissing     = errors.New("soloist api key is not set up")
	errProcessExited  = errors.New("soloist exited before accepting connections")
)

type process struct {
	conn   *websocket.Conn
	cancel context.CancelFunc
	exited <-chan struct{}
}

func (p *process) terminate() {
	if p.conn != nil {
		_ = p.conn.CloseNow()
	}
	p.cancel()
	<-p.exited
}

func (e *Engine) Start(ctx context.Context) error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	return e.startOrRetryLocked(ctx)
}

func (e *Engine) Restart(ctx context.Context, settings domain.AppSettings) error {
	normalized := normalizeSoloistSettings(settings)
	if _, err := findSoloistBinary(normalized.SoloistPath); err != nil {
		return err
	}

	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	e.mu.RLock()
	previous := e.settings
	e.mu.RUnlock()

	e.stopLocked()
	e.Configure(normalized)
	err := e.startLocked(ctx)
	if err == nil || errors.Is(err, errKeyMissing) {
		return nil
	}
	e.Configure(previous)
	if restoreErr := e.startOrRetryLocked(ctx); restoreErr != nil {
		e.log.Warn("return to the previous soloist settings failed", "error", restoreErr)
	}
	return err
}

func (e *Engine) Close() error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	e.stopLocked()
	e.volume.flush()
	return nil
}

func (e *Engine) startLocked(ctx context.Context) error {
	if e.stop != nil {
		return nil
	}

	runCtx, stop := context.WithCancel(context.Background())
	proc, err := e.launch(ctx, runCtx)
	if err != nil {
		stop()
		return err
	}
	e.superviseLocked(runCtx, stop, proc)
	return nil
}

func (e *Engine) startOrRetryLocked(ctx context.Context) error {
	err := e.startLocked(ctx)
	if err == nil || errors.Is(err, errBinaryNotFound) || errors.Is(err, errKeyMissing) {
		return err
	}
	runCtx, stop := context.WithCancel(context.Background())
	e.superviseLocked(runCtx, stop, nil)
	return err
}

func (e *Engine) superviseLocked(ctx context.Context, stop context.CancelFunc, proc *process) {
	done := make(chan struct{})
	e.stop = stop
	e.done = done
	go func() {
		defer close(done)
		e.supervise(ctx, proc)
	}()
}

func (e *Engine) stopLocked() {
	if e.stop == nil {
		return
	}
	e.stop()
	<-e.done
	e.stop = nil
	e.done = nil
}

func (e *Engine) supervise(ctx context.Context, proc *process) {
	delay := restartDelayMin
	for {
		if proc == nil {
			if proc = e.relaunch(ctx, &delay); proc == nil {
				return
			}
		}
		startedAt := time.Now()
		e.attach(proc.conn)
		err := e.readLoop(ctx, proc.conn)
		e.detach()
		proc.terminate()
		proc = nil
		if ctx.Err() != nil {
			return
		}

		e.log.Warn("soloist connection lost", "error", err)
		if time.Since(startedAt) >= stableRunPeriod {
			delay = restartDelayMin
		}
		if delay == restartDelayMin {
			e.reportError(engineLostNotice)
		}
	}
}

func (e *Engine) relaunch(ctx context.Context, delay *time.Duration) *process {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(*delay):
		}
		*delay = min(*delay*2, restartDelayMax)

		proc, err := e.launch(ctx, ctx)
		if err == nil {
			return proc
		}
		if ctx.Err() != nil {
			return nil
		}
		e.log.Warn("restart soloist failed", "error", err, "retry_in", *delay)
	}
}

func (e *Engine) outputDevice(ctx context.Context, saved string) string {
	if saved == "" {
		return ""
	}
	listCtx, cancel := context.WithTimeout(ctx, audioListTimeout)
	defer cancel()
	devices := listAudioDevices(listCtx)
	if len(devices) == 0 {
		return saved
	}
	id, ok := resolveAudioDevice(saved, devices)
	if !ok {
		e.log.Warn("saved audio device is unavailable, using system default", "device", saved)
	}
	return id
}

func (e *Engine) launch(dialCtx, runCtx context.Context) (*process, error) {
	proc, err := e.startProcess(dialCtx, runCtx)
	if err != nil {
		e.setStatus(launchFailure(err))
	}
	return proc, err
}

func (e *Engine) startProcess(dialCtx, runCtx context.Context) (*process, error) {
	e.mu.RLock()
	settings := e.settings
	e.mu.RUnlock()

	binPath, err := findSoloistBinary(settings.SoloistPath)
	if err != nil {
		return nil, err
	}
	settings.AudioDevice = e.outputDevice(dialCtx, settings.AudioDevice)
	port, err := findFreePort()
	if err != nil {
		return nil, fmt.Errorf("pick free loopback port: %w", err)
	}
	wsAddr := fmt.Sprintf("127.0.0.1:%d", port)

	procCtx, cancel := context.WithCancel(runCtx)
	cmd := newCommand(procCtx, binPath, buildSoloistArgs(e.deviceName, wsAddr, e.volume.recall(), settings)...)
	cmd.Stdout = os.Stdout
	stderr := &keyMonitor{out: os.Stderr}
	cmd.Stderr = stderr
	cmd.WaitDelay = shutdownGrace
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start soloist (%s): %w", binPath, err)
	}
	release, err := endWithApp(cmd.Process)
	if err != nil {
		e.log.Warn("soloist will outlive an app crash", "error", err)
		release = func() {}
	}

	exited := make(chan struct{})
	go func() {
		defer close(exited)
		defer release()
		if err := cmd.Wait(); err != nil && procCtx.Err() == nil {
			e.log.Warn("soloist process exited", "error", err)
		}
	}()

	proc := &process{cancel: cancel, exited: exited}
	conn, err := dialWithRetry(dialCtx, "ws://"+wsAddr, exited)
	if err != nil {
		proc.terminate()
		if stderr.keyMissing.Load() {
			return nil, errKeyMissing
		}
		return nil, fmt.Errorf("connect soloist websocket: %w", err)
	}
	conn.SetReadLimit(readLimitBytes)
	proc.conn = conn

	e.log.Info("soloist audio engine started", "ws", wsAddr, "bin", binPath)
	return proc, nil
}

func (e *Engine) attach(conn *websocket.Conn) {
	e.mu.Lock()
	e.conn = conn
	e.loggedIn = false
	e.queueRequests = 0
	e.mu.Unlock()
}

func (e *Engine) detach() {
	e.mu.Lock()
	if e.queueRefreshTimer != nil {
		e.queueRefreshTimer.Stop()
		e.queueRefreshTimer = nil
	}
	if e.stateCheckTimer != nil {
		e.stateCheckTimer.Stop()
		e.stateCheckTimer = nil
	}
	e.stopLinkTimerLocked()
	e.conn = nil
	e.loggedIn = false
	e.isActive = false
	e.queueRequests = 0
	e.state = domain.PlayerState{
		Status:     domain.StatusStopped,
		Volume:     e.state.Volume,
		Shuffle:    e.state.Shuffle,
		Repeat:     e.state.Repeat,
		DeviceName: e.state.DeviceName,
	}
	e.mu.Unlock()
	e.notify(false)
}

func (e *Engine) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		e.handleMessage(ctx, data)
	}
}

func findFreePort() (int, error) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer lis.Close()
	return lis.Addr().(*net.TCPAddr).Port, nil
}

func dialWithRetry(ctx context.Context, url string, exited <-chan struct{}) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	for {
		conn, _, err := websocket.Dial(ctx, url, nil)
		if err == nil {
			return conn, nil
		}
		select {
		case <-exited:
			return nil, errProcessExited
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), err)
		case <-time.After(dialRetryDelay):
		}
	}
}
