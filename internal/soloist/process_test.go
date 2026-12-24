package soloist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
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
	fakeWithoutKey    = "no-key"
	fakeKeyMissingMsg = "Error: API key setup is incomplete. Run soloist setup-api-key with the same --data-dir, or supply --api-key."
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeSoloistEnv) != "" {
		runFakeSoloist()
		return
	}
	os.Exit(m.Run())
}

func runFakeSoloist() {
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
