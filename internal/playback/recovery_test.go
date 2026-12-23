package playback

import (
	"slices"
	"testing"
	"time"

	"spotygo/internal/domain"
)

func TestPlaybackResumesAfterEngineRestart(t *testing.T) {
	cases := map[string]struct {
		before, after domain.PlaybackStatus
		restored      string
		want          bool
	}{
		"playing track is resumed":     {domain.StatusPlaying, domain.StatusPaused, "spotify:track:c0", true},
		"paused track stays paused":    {domain.StatusPaused, domain.StatusPaused, "spotify:track:c0", false},
		"other track is left alone":    {domain.StatusPlaying, domain.StatusPaused, "spotify:track:zz", false},
		"playback elsewhere continues": {domain.StatusPlaying, domain.StatusPlaying, "spotify:track:c0", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			player, engine, _ := newTestPlayer(t, true)
			playAlbum(engine)
			engine.update(false, func() {
				engine.state.Status = tc.before
				engine.state.PositionMs = 60_000
				engine.state.UpdatedAtMs = time.Now().UnixMilli()
			})
			engine.took()

			engine.update(false, func() {
				engine.offline, engine.active = true, false
				engine.state = domain.PlayerState{Status: domain.StatusStopped}
			})
			engine.update(false, func() { engine.offline = false })
			engine.update(true, func() {
				engine.state.Track = &domain.Track{URI: tc.restored, Name: "Restored"}
			})
			engine.update(false, func() { engine.state.Status = tc.after })

			deadline := time.Now().Add(300 * time.Millisecond)
			var calls []string
			for !slices.Contains(calls, "resume") && time.Now().Before(deadline) {
				calls = append(calls, engine.took()...)
				time.Sleep(5 * time.Millisecond)
			}
			want := []string(nil)
			if tc.want {
				want = []string{"seek", "resume"}
			}
			if !slices.Equal(calls, want) {
				t.Fatalf("calls %v, want %v; state %+v", calls, want, player.State())
			}
		})
	}
}
