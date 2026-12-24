package soloist

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
)

const fakeSoloistEnv = "SPOTYGO_FAKE_SOLOIST"

func TestMain(m *testing.M) {
	if os.Getenv(fakeSoloistEnv) != "" {
		runFakeSoloist()
		return
	}
	os.Exit(m.Run())
}

func runFakeSoloist() {
	addr := os.Args[slices.Index(os.Args, "--ws")+1]
	err := http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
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
