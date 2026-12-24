package domain

import (
	"errors"
	"testing"
)

func TestPositionStaysInsideTheTrack(t *testing.T) {
	statuses := []PlaybackStatus{StatusStopped, StatusLoading, StatusPlaying, StatusPaused}
	for _, status := range statuses {
		for duration := range int64(6) {
			for position := range duration + 1 {
				for updated := range int64(4) {
					state := PlayerState{Status: status, DurationMs: duration, PositionMs: position, UpdatedAtMs: updated}
					previous := state.PositionAt(0)
					for now := range int64(12) {
						got := state.PositionAt(now)
						if got < position || duration > 0 && got > duration || got < previous {
							t.Fatalf("%+v is at %d when the clock shows %d", state, got, now)
						}
						if status != StatusPlaying && got != position {
							t.Fatalf("%s track moved from %d to %d", status, position, got)
						}
						previous = got
					}
				}
			}
		}
	}
}

func TestClampVolume(t *testing.T) {
	for percent := -200; percent <= 300; percent++ {
		got := ClampVolume(percent)
		if got < 0 || got > 100 || percent >= 0 && percent <= 100 && got != percent {
			t.Fatalf("%d became %d", percent, got)
		}
	}
}

func TestAppErrorKeepsItsCause(t *testing.T) {
	err := NewAppError(ErrCodeNetwork, "no answer", ErrNetwork)
	if !errors.Is(err, ErrNetwork) || err.Error() != "NETWORK_ERROR: no answer (network connection lost)" {
		t.Fatalf("unexpected error: %v", err)
	}
	if plain := NewAppError(ErrCodeUnknown, "odd", nil); plain.Unwrap() != nil || plain.Error() != "UNKNOWN: odd" {
		t.Fatalf("unexpected error: %v", plain)
	}
}

func TestEverySavedPartKeepsTheSession(t *testing.T) {
	if !(PlaybackSession{TrackURI: "spotify:track:a"}).IsEmpty() {
		t.Fatal("a track alone is not worth restoring")
	}
	for name, session := range map[string]PlaybackSession{
		"queue":   {Queue: []Track{{}}},
		"list":    {List: &SessionList{}},
		"station": {Station: &SessionStation{}},
		"handoff": {Handoff: &SessionHandoff{}},
	} {
		if session.IsEmpty() {
			t.Fatalf("a session with a %s was thrown away", name)
		}
	}
}
