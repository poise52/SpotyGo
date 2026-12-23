package soloist

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type testEventBus struct {
	states chan domain.PlayerState
}

func (b *testEventBus) Emit(eventName string, payload any) {
	if eventName != domain.EventPlayerState {
		return
	}
	if st, ok := payload.(domain.PlayerState); ok {
		select {
		case b.states <- st:
		default:
		}
	}
}

func newConnectedTestEngine(t *testing.T) (*Engine, *testEventBus, <-chan map[string]any, func(any)) {
	t.Helper()

	recvCh := make(chan map[string]any, 64)
	sendCh := make(chan any, 32)
	bus := &testEventBus{states: make(chan domain.PlayerState, 32)}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "test done")

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case msg := <-sendCh:
					_ = wsjson.Write(ctx, conn, msg)
				}
			}
		}()

		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var decoded map[string]any
			if json.Unmarshal(data, &decoded) == nil {
				recvCh <- decoded
			}
		}
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer dialCancel()

	conn, _, err := websocket.Dial(dialCtx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial mock soloist: %v", err)
	}
	conn.SetReadLimit(1 << 20)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng := NewEngine(logger, bus, "SpotyGo-Test")

	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	eng.mu.Lock()
	eng.conn = conn
	eng.cancelRun = cancel
	eng.done = done
	eng.mu.Unlock()

	go eng.readLoop(runCtx, conn, done)

	t.Cleanup(func() {
		_ = eng.Close()
	})

	push := func(msg any) {
		sendCh <- msg
	}
	return eng, bus, recvCh, push
}

func waitCmd(t *testing.T, ch <-chan map[string]any) map[string]any {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for WS command")
		return nil
	}
}

func waitState(t *testing.T, ch <-chan domain.PlayerState) domain.PlayerState {
	t.Helper()
	select {
	case st := <-ch:
		return st
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for player state event")
		return domain.PlayerState{}
	}
}

func TestEngineOutgoingCommands(t *testing.T) {
	eng, bus, recvCh, _ := newConnectedTestEngine(t)
	ctx := context.Background()

	if err := eng.SetVolume(ctx, -10); err != nil {
		t.Fatal(err)
	}
	cmd := waitCmd(t, recvCh)
	if cmd["command"] != "set_volume" || cmd["volume"] != float64(0) {
		t.Fatalf("unexpected clamped low volume cmd: %+v", cmd)
	}

	if err := eng.SetVolume(ctx, 150); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "set_volume" || cmd["volume"] != float64(100) {
		t.Fatalf("unexpected clamped high volume cmd: %+v", cmd)
	}

	if err := eng.SetShuffle(ctx, true); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "set_shuffle" || cmd["enabled"] != true {
		t.Fatalf("unexpected shuffle cmd: %+v", cmd)
	}

	if err := eng.SetRepeat(ctx, domain.RepeatContext); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "set_repeat_context" || cmd["enabled"] != true {
		t.Fatalf("unexpected repeat context cmd: %+v", cmd)
	}

	if err := eng.SetRepeat(ctx, domain.RepeatTrack); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "set_repeat_track" || cmd["enabled"] != true {
		t.Fatalf("unexpected repeat track cmd: %+v", cmd)
	}

	if err := eng.SetRepeat(ctx, domain.RepeatOff); err != nil {
		t.Fatal(err)
	}
	cmd1 := waitCmd(t, recvCh)
	cmd2 := waitCmd(t, recvCh)
	if cmd1["command"] != "set_repeat_track" || cmd1["enabled"] != false {
		t.Fatalf("unexpected repeat off first cmd: %+v", cmd1)
	}
	if cmd2["command"] != "set_repeat_context" || cmd2["enabled"] != false {
		t.Fatalf("unexpected repeat off second cmd: %+v", cmd2)
	}

	if err := eng.Next(ctx); err != nil {
		t.Fatal(err)
	}
	if cmd = waitCmd(t, recvCh); cmd["command"] != "skip_next" {
		t.Fatalf("unexpected next cmd: %+v", cmd)
	}

	if err := eng.Prev(ctx); err != nil {
		t.Fatal(err)
	}
	if cmd = waitCmd(t, recvCh); cmd["command"] != "skip_prev" {
		t.Fatalf("unexpected prev cmd: %+v", cmd)
	}

	if err := eng.Seek(ctx, -500); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "seek" || cmd["position_ms"] != float64(0) {
		t.Fatalf("unexpected seek cmd: %+v", cmd)
	}

	if err := eng.AddToQueue(ctx, "spotify:track:t1"); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "add_to_queue" || cmd["uri"] != "spotify:track:t1" {
		t.Fatalf("unexpected add_to_queue cmd: %+v", cmd)
	}

	if err := eng.Activate(ctx); err != nil {
		t.Fatal(err)
	}
	if cmd = waitCmd(t, recvCh); cmd["command"] != "activate" {
		t.Fatalf("unexpected activate cmd: %+v", cmd)
	}

	if err := eng.RefreshQueue(ctx); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "get_queue" || cmd["limit"] != float64(50) {
		t.Fatalf("unexpected get_queue cmd: %+v", cmd)
	}

	eng.mu.Lock()
	eng.isActive = true
	eng.state.IsJam = true
	eng.state.Status = domain.StatusPlaying
	eng.mu.Unlock()

	if err := eng.Deactivate(ctx); err != nil {
		t.Fatal(err)
	}
	if cmd = waitCmd(t, recvCh); cmd["command"] != "pause" {
		t.Fatalf("expected pause before deactivate, got %+v", cmd)
	}
	if cmd = waitCmd(t, recvCh); cmd["command"] != "deactivate" {
		t.Fatalf("expected deactivate, got %+v", cmd)
	}
	st := waitState(t, bus.states)
	if eng.IsActive() || st.IsJam || st.Status != domain.StatusStopped {
		t.Fatalf("unexpected state after deactivate: active=%v state=%+v", eng.IsActive(), st)
	}
}

func TestEngineIncomingHandlersAndQueueProtection(t *testing.T) {
	eng, bus, recvCh, push := newConnectedTestEngine(t)

	push(map[string]any{
		"type":      "playback_state",
		"status":    "playing",
		"is_active": true,
		"volume":    72,
		"context":   map[string]any{"uri": "spotify:list:jam-list:abc"},
		"position":  map[string]any{"position_ms": 1200, "timestamp_ms": 9000},
		"options": map[string]any{
			"shuffle": true,
			"repeat":  "context",
			"modes":   map[string]any{"context_enhancement": "RECOMMENDATION"},
		},
	})

	st := waitState(t, bus.states)
	if !eng.IsActive() || !st.IsJam || !st.SmartShuffle || !st.Shuffle || st.Repeat != domain.RepeatContext || st.Volume != 72 {
		t.Fatalf("unexpected playback_state: active=%v state=%+v", eng.IsActive(), st)
	}

	cmd := waitCmd(t, recvCh)
	if cmd["command"] != "get_queue" || cmd["limit"] != float64(50) {
		t.Fatalf("expected debounced get_queue after empty playback_state, got %+v", cmd)
	}

	push(map[string]any{
		"type": "queue_changed",
		"upcoming": []map[string]any{
			{
				"uid":    "1",
				"source": "queue",
				"item": map[string]any{
					"uri":         "spotify:track:q1",
					"decorations": map[string]any{"identity": map[string]any{"name": "Queued Track"}},
				},
			},
			{
				"uid":    "2",
				"source": "context",
				"item": map[string]any{
					"uri":         "spotify:track:c1",
					"decorations": map[string]any{"identity": map[string]any{"name": "Context Track"}},
				},
			},
		},
		"previous": []map[string]any{},
	})

	st = waitState(t, bus.states)
	if len(st.Queue) != 2 || st.Queue[0].Name != "Queued Track" || st.Queue[0].QueueSource != "queue" || st.Queue[1].QueueSource != "context" {
		t.Fatalf("unexpected decorated queue: %+v", st.Queue)
	}

	select {
	case extra := <-recvCh:
		t.Fatalf("decorated queue_changed must not loop get_queue, got %+v", extra)
	case <-time.After(150 * time.Millisecond):
	}

	push(map[string]any{
		"type": "queue_changed",
		"upcoming": []map[string]any{
			{
				"uid":    "1",
				"source": "queue",
				"item":   map[string]any{"uri": "spotify:track:q1"},
			},
		},
	})

	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "get_queue" || cmd["limit"] != float64(50) {
		t.Fatalf("expected debounced get_queue for undecorated queue_changed, got %+v", cmd)
	}

	select {
	case overwritten := <-bus.states:
		t.Fatalf("undecorated queue_changed must not emit state, got %+v", overwritten.Queue)
	default:
	}

	if got := eng.State().Queue; len(got) != 2 || got[0].Name != "Queued Track" {
		t.Fatalf("undecorated queue_changed overwrote decorated queue: %+v", got)
	}

	push(map[string]any{
		"type": "options_changed",
		"options": map[string]any{
			"shuffle": false,
			"repeat":  "track",
			"modes":   map[string]any{"context_enhancement": "NONE"},
		},
	})
	st = waitState(t, bus.states)
	if st.Shuffle || st.SmartShuffle || st.Repeat != domain.RepeatTrack {
		t.Fatalf("unexpected options_changed state: %+v", st)
	}

	push(map[string]any{
		"type":    "command_result",
		"command": "set_volume",
		"success": false,
		"error":   "failed",
	})
	time.Sleep(30 * time.Millisecond)
}

func TestParseSoloistExpiry(t *testing.T) {
	future := time.Now().Add(10*24*time.Hour + 2*time.Hour).Format("2006-01-02")
	if got := parseSoloistExpiry("soloist 2.1.0 expires " + future); got < 9 || got > 11 {
		t.Fatalf("expected ~10 days for future ISO expiry, got %d", got)
	}
	past := time.Now().Add(-10 * 24 * time.Hour).Format("2006-01-02")
	if got := parseSoloistExpiry("soloist 2.1.0 expires: " + past); got != 0 {
		t.Fatalf("expected 0 for expired ISO date, got %d", got)
	}
	recentBuild := time.Now().Add(-5 * 24 * time.Hour).Format("20060102")
	if got := parseSoloistExpiry("soloist 2.1.1 (" + recentBuild + ")"); got < 83 || got > 86 {
		t.Fatalf("expected ~85 days for recent build date, got %d", got)
	}
	oldBuild := time.Now().Add(-120 * 24 * time.Hour).Format("20060102")
	if got := parseSoloistExpiry("soloist 1.0.0 (" + oldBuild + ")"); got != 0 {
		t.Fatalf("expected 0 for expired build date, got %d", got)
	}
	if got := parseSoloistExpiry("soloist unknown"); got != -1 {
		t.Fatalf("expected -1 for unparseable version, got %d", got)
	}
}

func TestNormalizeSoloistSettingsAndArgs(t *testing.T) {
	got := normalizeSoloistSettings(domain.AppSettings{
		AudioDevice:         "  Speakers  ",
		SoloistPath:         "  /tmp/soloist  ",
		VolumeNormalization: "LOUD",
		InitialVolume:       180,
		ExclusiveAudio:      true,
	})
	if got.AudioDevice != "Speakers" || got.SoloistPath != "/tmp/soloist" || got.VolumeNormalization != "loud" || got.InitialVolume != 100 {
		t.Fatalf("unexpected normalized settings: %+v", got)
	}

	gotLow := normalizeSoloistSettings(domain.AppSettings{
		VolumeNormalization: "bogus",
		InitialVolume:       -5,
	})
	if gotLow.VolumeNormalization != "auto" || gotLow.InitialVolume != 0 {
		t.Fatalf("unexpected low normalized settings: %+v", gotLow)
	}

	args := buildSoloistArgs("SpotyGo", "127.0.0.1:9000", got)
	want := []string{
		"--device-name", "SpotyGo",
		"--integrator-name", "SpotyGo",
		"--ws", "127.0.0.1:9000",
		"--initial-volume", "100",
		"--audio-device", "Speakers",
		"--exclusive",
		"--volume-normalization", "loud",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("buildSoloistArgs() = %v, want %v", args, want)
	}
}
