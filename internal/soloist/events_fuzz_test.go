package soloist

import (
	"encoding/json"
	"log/slog"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

var knownStatuses = []domain.PlaybackStatus{domain.StatusStopped, domain.StatusLoading, domain.StatusPlaying, domain.StatusPaused}

var knownRepeats = []domain.RepeatMode{domain.RepeatOff, domain.RepeatContext, domain.RepeatTrack}

type silentBus struct{}

func (silentBus) Emit(string, any) {}

func newDetachedEngine() *Engine {
	return NewEngine(slog.New(slog.DiscardHandler), silentBus{}, &memoryVolume{percent: domain.DefaultVolume}, "SpotyGo-Test")
}

func expectSoundState(t *testing.T, state domain.PlayerState) {
	t.Helper()
	switch {
	case !slices.Contains(knownStatuses, state.Status):
		t.Errorf("unknown status %q", state.Status)
	case !slices.Contains(knownRepeats, state.Repeat):
		t.Errorf("unknown repeat mode %q", state.Repeat)
	case state.Volume < 0 || state.Volume > 100:
		t.Errorf("volume %d is out of range", state.Volume)
	case state.DurationMs < 0 || state.PositionMs < 0:
		t.Errorf("negative time: position %d of %d", state.PositionMs, state.DurationMs)
	case state.Track != nil && state.Track.URI == "":
		t.Error("a track without an address")
	}
	for _, track := range slices.Concat(state.Queue, state.Previous) {
		if track.URI == "" {
			t.Error("a queued track without an address")
		}
	}
	if _, err := json.Marshal(state); err != nil {
		t.Errorf("state cannot reach the window: %v", err)
	}
}

func FuzzSoloistMessagesKeepTheStateSound(f *testing.F) {
	f.Add([]byte(`{"type":"auth_state","logged_in":true,"is_active":true,"device_name":"Mac"}`), []byte(`{"type":"volume_changed","volume":64}`))
	f.Add([]byte(`{"type":"playback_state","status":"playing","is_active":true,"volume":39,"item":{"uri":"spotify:track:a","decorations":{"playback":{"duration_ms":1000}}},"position":{"position_ms":10,"timestamp_ms":1},"options":{"shuffle":true,"repeat":"track"},"available_actions":{"shuffle":{}}}`), []byte(`{"type":"playback_changed","status":"paused"}`))
	f.Add([]byte(`{"type":"queue_changed","upcoming":[{"source":"queue","item":{"uri":"spotify:track:b"}},{"item":{}}],"previous":null}`), []byte(`{"type":"track_changed","item":{"uri":"spotify:track:b"}}`))
	f.Add([]byte(`{"type":"device_changed","is_active":true}`), []byte(`{"type":"volume_changed","volume":-5}`))
	f.Add([]byte(`{"type":"volume_changed","volume":4000}`), []byte(`{"type":"position_sync","position":{"position_ms":-7}}`))
	f.Add([]byte(`{"type":"context_changed","context":{"uri":"spotify:list:jam-list:x"}}`), []byte(`{"type":"error","message":"failed"}`))
	f.Fuzz(func(t *testing.T, first, second []byte) {
		engine := newDetachedEngine()
		for _, raw := range [][]byte{first, second, first} {
			engine.handleMessage(t.Context(), raw)
			expectSoundState(t, engine.State())
		}
	})
}

func FuzzSoloistExpiryIsNeverNegativeDays(f *testing.F) {
	f.Add("soloist 2.1.1.10 (expires 2027-01-31)")
	f.Add("soloist 2.1.0 build 20260901")
	f.Add("")
	f.Fuzz(func(t *testing.T, version string) {
		if days := parseSoloistExpiry(version); days < -1 {
			t.Fatalf("%q expires in %d days", version, days)
		}
	})
}
