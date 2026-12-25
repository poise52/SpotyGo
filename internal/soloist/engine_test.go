package soloist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"spotygo/internal/domain"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type testEventBus struct {
	states   chan domain.PlayerState
	errors   chan *domain.AppError
	statuses chan domain.SoloistStatus
}

func (b *testEventBus) Emit(eventName string, payload any) {
	if appErr, ok := payload.(*domain.AppError); ok {
		b.errors <- appErr
		return
	}
	if status, ok := payload.(domain.SoloistStatus); ok && b.statuses != nil {
		b.statuses <- status
		return
	}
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
	bus := &testEventBus{states: make(chan domain.PlayerState, 32), errors: make(chan *domain.AppError, 8)}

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
	eng := NewEngine(logger, bus, &memoryVolume{percent: domain.DefaultVolume}, "SpotyGo-Test")

	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	eng.stop = cancel
	eng.done = done
	eng.Observe(func(update domain.EngineUpdate) {
		bus.Emit(domain.EventPlayerState, update.State)
	})
	eng.attach(conn)
	go func() {
		defer close(done)
		_ = eng.readLoop(runCtx, conn)
		eng.detach()
		_ = conn.CloseNow()
	}()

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

	if err := eng.SetVolume(ctx, 10); err != nil {
		t.Fatal(err)
	}
	cmd = waitCmd(t, recvCh)
	if cmd["command"] != "set_volume" || cmd["volume"] != float64(26) {
		t.Fatalf("unexpected scaled volume cmd: %+v", cmd)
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

	repeatCases := []struct {
		mode   domain.RepeatMode
		first  string
		second string
		on     bool
	}{
		{domain.RepeatContext, "set_repeat_track", "set_repeat_context", true},
		{domain.RepeatTrack, "set_repeat_context", "set_repeat_track", true},
		{domain.RepeatOff, "set_repeat_track", "set_repeat_context", false},
	}
	for _, tc := range repeatCases {
		if err := eng.SetRepeat(ctx, tc.mode); err != nil {
			t.Fatal(err)
		}
		first, second := waitCmd(t, recvCh), waitCmd(t, recvCh)
		if first["command"] != tc.first || first["enabled"] != false {
			t.Fatalf("%s: unexpected first command: %+v", tc.mode, first)
		}
		if second["command"] != tc.second || second["enabled"] != tc.on {
			t.Fatalf("%s: unexpected second command: %+v", tc.mode, second)
		}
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
	if cmd["command"] != "get_queue" || cmd["limit"] != float64(0) {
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
			"modes":   map[string]any{"context_enhancement": "RECOMMENDATION", "level": 2},
		},
	})

	st := waitState(t, bus.states)
	if !eng.IsActive() || !st.IsJam || !st.Shuffle || st.Repeat != domain.RepeatContext || st.Volume != 61 {
		t.Fatalf("unexpected playback_state: active=%v state=%+v", eng.IsActive(), st)
	}

	cmd := waitCmd(t, recvCh)
	if cmd["command"] != "get_queue" || cmd["limit"] != float64(0) {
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

	st = waitState(t, bus.states)
	if len(st.Queue) != 1 || st.Queue[0].Name != "Queued Track" {
		t.Fatalf("undecorated queue must be applied with known names: %+v", st.Queue)
	}
	select {
	case extra := <-recvCh:
		t.Fatalf("undecorated queue_changed must not loop get_queue, got %+v", extra)
	case <-time.After(150 * time.Millisecond):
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
	if st.Shuffle || st.Repeat != domain.RepeatTrack {
		t.Fatalf("unexpected options_changed state: %+v", st)
	}
}

func upcomingItems(count int) []map[string]any {
	items := make([]map[string]any, count)
	for i := range items {
		items[i] = map[string]any{
			"uid":    strconv.Itoa(i),
			"source": "context",
			"item":   map[string]any{"uri": fmt.Sprintf("spotify:track:c%d", i)},
		}
	}
	return items
}

func TestEngineKeepsFullQueueOnTruncatedBroadcast(t *testing.T) {
	_, bus, recvCh, push := newConnectedTestEngine(t)

	push(map[string]any{"type": "queue_changed", "upcoming": upcomingItems(30)})
	if st := waitState(t, bus.states); len(st.Queue) != 30 {
		t.Fatalf("expected full queue, got %d", len(st.Queue))
	}

	push(map[string]any{"type": "queue_changed", "upcoming": upcomingItems(10)})
	if cmd := waitCmd(t, recvCh); cmd["command"] != "get_queue" {
		t.Fatalf("truncated broadcast must request the full queue, got %+v", cmd)
	}
	select {
	case st := <-bus.states:
		t.Fatalf("truncated broadcast must not shrink the queue, got %d", len(st.Queue))
	default:
	}

	push(map[string]any{"type": "queue_changed", "upcoming": upcomingItems(10)})
	if st := waitState(t, bus.states); len(st.Queue) != 10 {
		t.Fatalf("requested reply must be applied, got %d", len(st.Queue))
	}
}

func TestEngineReportsErrorsAndRequestsSnapshotAfterLogin(t *testing.T) {
	_, bus, recvCh, push := newConnectedTestEngine(t)

	push(map[string]any{"type": "error", "message": "playback failed"})
	select {
	case appErr := <-bus.errors:
		if appErr.Code != domain.ErrCodePlaybackEngine || appErr.Message != "playback failed" {
			t.Fatalf("unexpected app error: %+v", appErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("soloist error was swallowed")
	}

	push(map[string]any{"type": "auth_state", "logged_in": true})
	first, second := waitCmd(t, recvCh), waitCmd(t, recvCh)
	if first["command"] != "get_state" || second["command"] != "get_queue" {
		t.Fatalf("unexpected snapshot commands: %+v %+v", first, second)
	}
}

func TestEnginePositionAcrossPauseAndTrackChange(t *testing.T) {
	_, bus, _, push := newConnectedTestEngine(t)

	push(map[string]any{
		"type":     "playback_state",
		"status":   "playing",
		"item":     map[string]any{"uri": "spotify:track:a"},
		"position": map[string]any{"position_ms": 1000, "timestamp_ms": time.Now().Add(-time.Minute).UnixMilli()},
	})
	waitState(t, bus.states)

	push(map[string]any{"type": "playback_changed", "status": "paused"})
	if st := waitState(t, bus.states); st.PositionMs < 60_000 || st.PositionMs > 65_000 {
		t.Fatalf("pause must keep the elapsed position, got %d", st.PositionMs)
	}

	push(map[string]any{"type": "track_changed", "item": map[string]any{"uri": "spotify:track:b"}})
	if st := waitState(t, bus.states); st.PositionMs != 0 {
		t.Fatalf("new track must start from zero, got %d", st.PositionMs)
	}
}

func TestEngineAsksWhereAnotherDeviceIsPlaying(t *testing.T) {
	for name, event := range map[string]map[string]any{
		"new track": {"type": "track_changed", "item": map[string]any{"uri": "spotify:track:b"}},
		"resumed":   {"type": "playback_changed", "status": "playing"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, bus, recvCh, push := newConnectedTestEngine(t)
			push(map[string]any{"type": "device_changed", "is_active": false})
			waitState(t, bus.states)

			push(event)
			for waitCmd(t, recvCh)["command"] != "get_state" {
			}

			push(map[string]any{
				"type":     "playback_state",
				"status":   "playing",
				"item":     map[string]any{"uri": "spotify:track:b"},
				"position": map[string]any{"position_ms": 44_000, "timestamp_ms": time.Now().UnixMilli()},
			})
			for waitState(t, bus.states).PositionMs != 44_000 {
			}
			select {
			case cmd := <-recvCh:
				if cmd["command"] == "get_state" {
					t.Fatal("the answer must not cause another question")
				}
			case <-time.After(2 * stateCheckDelay):
			}
		})
	}
}

func TestEngineTrustsItsOwnPosition(t *testing.T) {
	t.Parallel()
	_, bus, recvCh, push := newConnectedTestEngine(t)
	push(map[string]any{"type": "device_changed", "is_active": true})
	waitState(t, bus.states)

	push(map[string]any{"type": "track_changed", "item": map[string]any{"uri": "spotify:track:b"}})
	push(map[string]any{"type": "playback_changed", "status": "playing"})
	deadline := time.After(2 * stateCheckDelay)
	for {
		select {
		case cmd := <-recvCh:
			if cmd["command"] == "get_state" {
				t.Fatal("the active device knows its position")
			}
		case <-deadline:
			return
		}
	}
}

func TestEngineReadsAvailableActions(t *testing.T) {
	_, bus, _, push := newConnectedTestEngine(t)
	for name, test := range map[string]struct {
		actions         map[string]any
		shuffle, repeat bool
	}{
		"single track":    {map[string]any{"skip_next": map[string]any{}, "shuffle": map[string]any{}, "set_repeat": map[string]any{}}, true, true},
		"recommendations": {map[string]any{"skip_next": map[string]any{}, "seek_forward": map[string]any{"step_ms": 15000}}, false, false},
		"idle":            {nil, false, false},
	} {
		push(map[string]any{
			"type": "playback_state", "status": "playing", "is_active": true,
			"item":              map[string]any{"uri": "spotify:track:a"},
			"available_actions": test.actions,
		})
		if st := waitState(t, bus.states); st.CanShuffle != test.shuffle || st.CanRepeat != test.repeat {
			t.Fatalf("%s: shuffle=%v repeat=%v", name, st.CanShuffle, st.CanRepeat)
		}
	}
}

func TestEngineResetsStateWhenConnectionDrops(t *testing.T) {
	eng, bus, _, push := newConnectedTestEngine(t)
	push(map[string]any{
		"type": "playback_state", "status": "playing", "is_active": true, "volume": 33,
		"item": map[string]any{"uri": "spotify:track:a"},
	})
	waitState(t, bus.states)

	eng.mu.RLock()
	conn := eng.conn
	eng.mu.RUnlock()
	_ = conn.CloseNow()

	st := waitState(t, bus.states)
	if eng.IsRunning() || eng.IsActive() || st.Status != domain.StatusStopped || st.Track != nil || st.Volume != 16 {
		t.Fatalf("unexpected state after disconnect: %+v", st)
	}
	if err := eng.Pause(context.Background()); !errors.Is(err, domain.ErrEngineOffline) {
		t.Fatalf("expected offline error, got %v", err)
	}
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
		ExclusiveAudio:      true,
	})
	if got.AudioDevice != "Speakers" || got.SoloistPath != "/tmp/soloist" || got.VolumeNormalization != "loud" {
		t.Fatalf("unexpected normalized settings: %+v", got)
	}

	gotLow := normalizeSoloistSettings(domain.AppSettings{VolumeNormalization: "bogus"})
	if gotLow.VolumeNormalization != "auto" {
		t.Fatalf("unexpected fallback settings: %+v", gotLow)
	}

	args := buildSoloistArgs("SpotyGo", "127.0.0.1:9000", 49, got)
	want := []string{
		"--device-name", "SpotyGo",
		"--integrator-name", "SpotyGo",
		"--ws", "127.0.0.1:9000",
		"--initial-volume", "49",
		"--audio-device", "Speakers",
		"--exclusive",
		"--volume-normalization", "loud",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("buildSoloistArgs() = %v, want %v", args, want)
	}
}

func TestStartedTrackLeavesTheQueueAtOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		started string
		left    int
	}{
		"next in the queue": {"spotify:track:c0", 2},
		"another track":     {"spotify:track:other", 3},
	} {
		t.Run(name, func(t *testing.T) {
			eng := newDetachedEngine()
			var latest domain.EngineUpdate
			eng.Observe(func(update domain.EngineUpdate) { latest = update })
			for _, message := range []map[string]any{
				{"type": "queue_changed", "upcoming": upcomingItems(3)},
				{"type": "track_changed", "item": map[string]any{"uri": tc.started}},
			} {
				raw, err := json.Marshal(message)
				if err != nil {
					t.Fatal(err)
				}
				eng.handleMessage(t.Context(), raw)
			}
			if !latest.TrackStarted || len(latest.State.Queue) != tc.left {
				t.Fatalf("after %s started the queue has %d tracks, want %d", tc.started, len(latest.State.Queue), tc.left)
			}
		})
	}
}

func TestDeactivateForgetsTheMusic(t *testing.T) {
	eng, _, recvCh, _ := newConnectedTestEngine(t)
	eng.mutate(func(state *domain.PlayerState) {
		state.Track = &domain.Track{URI: "spotify:track:a", Name: "A"}
		state.Queue = []domain.Track{{URI: "spotify:track:b"}}
		state.ContextURI, state.DurationMs = "spotify:album:a", 1000
	})
	if err := eng.Deactivate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cmd := waitCmd(t, recvCh); cmd["command"] != "deactivate" {
		t.Fatalf("unexpected command %v", cmd)
	}
	if state := eng.State(); state.Track != nil || len(state.Queue) != 0 || state.ContextURI != "" || state.DurationMs != 0 {
		t.Fatalf("the music is still there: %+v", state)
	}
	if err := newDetachedEngine().Deactivate(t.Context()); err != nil {
		t.Fatalf("a stopped engine has nothing to deactivate: %v", err)
	}
}

func TestCancelledCommandKeepsTheConnection(t *testing.T) {
	eng, _, recvCh, _ := newConnectedTestEngine(t)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for range 20 {
		if err := eng.Next(cancelled); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected a cancelled command, got %v", err)
		}
	}
	if err := eng.Pause(t.Context()); err != nil {
		t.Fatalf("a cancelled command broke the connection: %v", err)
	}
	if cmd := waitCmd(t, recvCh); cmd["command"] != "pause" {
		t.Fatalf("a cancelled command was sent: %v", cmd)
	}
}
