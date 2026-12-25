package soloist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	fakeUnlinked      = "unlinked"
	fakeSoloistEnv    = "SPOTYGO_FAKE_SOLOIST"
	fakeAppEnv        = "SPOTYGO_FAKE_APP"
	fakeLockEnv       = "SPOTYGO_FAKE_LOCK"
	fakeRefusedOption = "loud"
	fakeWithoutKey    = "no-key"
	fakeKeyMissingMsg = "Error: API key setup is incomplete. Run soloist setup-api-key with the same --data-dir, or supply --api-key."
)

func TestMain(m *testing.M) {
	if addr := os.Getenv(fakeAppEnv); addr != "" {
		runFakeApp(addr)
		return
	}
	if os.Getenv(fakeSoloistEnv) != "" {
		runFakeSoloist()
		return
	}
	os.Exit(m.Run())
}

func runFakeApp(addr string) {
	_ = os.Unsetenv(fakeAppEnv)
	soloist := exec.Command(os.Args[0], "--ws", addr)
	soloist.Env = append(os.Environ(), fakeSoloistEnv+"=1")
	if err := soloist.Start(); err != nil {
		os.Exit(1)
	}
	if _, err := endWithApp(soloist.Process); err != nil {
		os.Exit(1)
	}
	time.Sleep(time.Minute)
}

func runFakeSoloist() {
	if _, err := os.Stat(os.Getenv(fakeLockEnv)); err == nil {
		fmt.Fprintln(os.Stderr, "another session is running for data directory")
		os.Exit(1)
	}
	if slices.Contains(os.Args, fakeRefusedOption) {
		os.Exit(1)
	}
	if os.Getenv(fakeSoloistEnv) == fakeWithoutKey {
		fmt.Fprintln(os.Stderr, fakeKeyMissingMsg)
		os.Exit(1)
	}
	addr := os.Args[slices.Index(os.Args, "--ws")+1]
	err := http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		linked := os.Getenv(fakeSoloistEnv) != fakeUnlinked
		if err := wsjson.Write(r.Context(), conn, map[string]any{"type": "auth_state", "logged_in": linked}); err != nil {
			return
		}
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var msg struct {
				Command string `json:"command"`
			}
			if json.Unmarshal(data, &msg) == nil && msg.Command == "pause" {
				os.Exit(3)
			}
		}
	}))
	if err != nil {
		os.Exit(1)
	}
}

func TestEngineReportsLaunchStatus(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		fake    string
		binary  string
		wantErr error
		want    domain.SoloistStatus
	}{
		{name: "ready", fake: "1", binary: binary, want: domain.SoloistReady},
		{name: "account is not linked", fake: fakeUnlinked, binary: binary, want: domain.SoloistNotLinked},
		{name: "api key is not set up", fake: fakeWithoutKey, binary: binary, wantErr: errKeyMissing, want: domain.SoloistKeyMissing},
		{name: "binary is absent", binary: filepath.Join(t.TempDir(), "soloist"), wantErr: errBinaryNotFound, want: domain.SoloistNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(fakeSoloistEnv, tt.fake)
			bus := &testEventBus{
				states:   make(chan domain.PlayerState, 32),
				errors:   make(chan *domain.AppError, 8),
				statuses: make(chan domain.SoloistStatus, 8),
			}
			eng := NewEngine(slog.New(slog.NewTextHandler(io.Discard, nil)), bus, &memoryVolume{percent: domain.DefaultVolume}, "SpotyGo-Test")
			settings := domain.DefaultAppSettings()
			settings.SoloistPath = tt.binary
			eng.Configure(settings)
			t.Cleanup(func() { _ = eng.Close() })

			if err := eng.Start(context.Background()); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Start() error = %v, want %v", err, tt.wantErr)
			}
			select {
			case got := <-bus.statuses:
				if got != tt.want {
					t.Fatalf("status = %q, want %q", got, tt.want)
				}
			case <-time.After(2 * linkGracePeriod):
				t.Fatal("status change was not announced")
			}
			if tt.want != domain.SoloistNotLinked {
				return
			}
			if err := eng.Activate(context.Background()); !errors.Is(err, domain.ErrEngineNotLinked) {
				t.Fatalf("Activate() error = %v, want %v", err, domain.ErrEngineNotLinked)
			}
		})
	}
}

func TestEngineRestartsAfterProcessCrash(t *testing.T) {
	t.Setenv(fakeSoloistEnv, "1")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	bus := &testEventBus{states: make(chan domain.PlayerState, 32), errors: make(chan *domain.AppError, 8)}
	eng := NewEngine(slog.New(slog.NewTextHandler(io.Discard, nil)), bus, &memoryVolume{percent: domain.DefaultVolume}, "SpotyGo-Test")
	settings := domain.DefaultAppSettings()
	settings.SoloistPath = binary
	eng.Configure(settings)

	if err := eng.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitRunning := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for eng.IsRunning() != want {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for running=%v", want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitRunning(true)

	if err := eng.Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitRunning(false)
	select {
	case <-bus.errors:
	case <-time.After(2 * time.Second):
		t.Fatal("crash was not reported")
	}
	waitRunning(true)

	if err := eng.Restart(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	if !eng.IsRunning() {
		waitRunning(true)
	}
	if err := eng.Close(); err != nil || eng.IsRunning() {
		t.Fatalf("engine must stop on close: err=%v", err)
	}
}

func newProcessEngine(t *testing.T) (*Engine, domain.AppSettings) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bus := &testEventBus{states: make(chan domain.PlayerState, 32), errors: make(chan *domain.AppError, 8)}
	engine := NewEngine(slog.New(slog.NewTextHandler(io.Discard, nil)), bus, &memoryVolume{percent: domain.DefaultVolume}, "SpotyGo-Test")
	settings := domain.DefaultAppSettings()
	settings.SoloistPath = binary
	engine.Configure(settings)
	t.Cleanup(func() { _ = engine.Close() })
	return engine, settings
}

func waitUntil(t *testing.T, what string, reached func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !reached() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func answers(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func freeAddress(t *testing.T) string {
	t.Helper()
	port, err := findFreePort()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func TestBusySoloistIsTriedAgain(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeSoloistEnv, "1")
	t.Setenv(fakeLockEnv, lock)
	engine, _ := newProcessEngine(t)

	if err := engine.Start(t.Context()); !errors.Is(err, errProcessExited) || engine.IsRunning() {
		t.Fatalf("Start() error = %v, running = %v", err, engine.IsRunning())
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "soloist is started again", engine.IsRunning)
}

func TestRefusedSettingsReturnToTheWorkingOnes(t *testing.T) {
	t.Setenv(fakeSoloistEnv, "1")
	engine, working := newProcessEngine(t)
	if err := engine.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	refused := working
	refused.VolumeNormalization = fakeRefusedOption
	if err := engine.Restart(t.Context(), refused); !errors.Is(err, errProcessExited) {
		t.Fatalf("Restart() error = %v", err)
	}
	waitUntil(t, "soloist runs with the previous settings", engine.IsRunning)
	if engine.settings.VolumeNormalization == fakeRefusedOption {
		t.Fatal("refused settings were kept")
	}

	missing := working
	missing.SoloistPath = filepath.Join(t.TempDir(), "soloist")
	if err := engine.Restart(t.Context(), missing); !errors.Is(err, errBinaryNotFound) || !engine.IsRunning() {
		t.Fatalf("Restart() error = %v, running = %v", err, engine.IsRunning())
	}
}

func TestSoloistWithoutAKeyIsStillAccepted(t *testing.T) {
	t.Setenv(fakeSoloistEnv, fakeWithoutKey)
	engine, settings := newProcessEngine(t)
	settings.ExclusiveAudio = true
	if err := engine.Restart(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	if engine.status != domain.SoloistKeyMissing || !engine.settings.ExclusiveAudio {
		t.Fatalf("status = %q, settings = %+v", engine.status, engine.settings)
	}
}

func TestSoloistEndsWithACrashedApp(t *testing.T) {
	addr := freeAddress(t)
	app := exec.Command(os.Args[0])
	app.Env = append(os.Environ(), fakeAppEnv+"="+addr)
	app.Stderr = os.Stderr
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "soloist answers", func() bool { return answers(addr) })
	if err := app.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = app.Wait()
	waitUntil(t, "soloist is gone", func() bool { return !answers(addr) })
}

func TestReleasedSoloistIsLeftAlone(t *testing.T) {
	addr := freeAddress(t)
	soloist := exec.Command(os.Args[0], "--ws", addr)
	soloist.Env = append(os.Environ(), fakeSoloistEnv+"=1")
	if err := soloist.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = soloist.Process.Kill()
		_ = soloist.Wait()
	})
	release, err := endWithApp(soloist.Process)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "soloist answers", func() bool { return answers(addr) })
	release()
	time.Sleep(200 * time.Millisecond)
	if !answers(addr) {
		t.Fatal("soloist was stopped by the release")
	}
}
