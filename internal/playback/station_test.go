package playback

import (
	"context"
	"slices"
	"testing"
	"time"

	"spotygo/internal/domain"
)

func TestWaveKeepsPlayingNewSeeds(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	catalog.top = makeTracks(2)
	engine.update(false, func() { engine.state.Repeat = domain.RepeatContext })
	must(t, player.PlayWave(context.Background()))

	first := player.State()
	if first.ContextURI != domain.WaveURI || first.Repeat != domain.RepeatOff || first.Track == nil {
		t.Fatalf("wave did not start: %+v", first)
	}
	engine.update(false, func() {
		engine.state.PositionMs = 199_900
		engine.state.UpdatedAtMs = time.Now().UnixMilli()
	})
	eventually(t, "next seed", func() bool { return player.State().Track.URI != first.Track.URI })

	must(t, player.Next(context.Background()))
	if state := player.State(); state.ContextURI != domain.WaveURI {
		t.Fatalf("wave stopped after the pool ran out: %+v", state)
	}
}

func TestStationPlaysRecommendationsBeforeNewSeed(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	seed := makeTracks(1)[0]
	must(t, player.PlayRadio(context.Background(), seed))
	engine.update(false, func() {
		engine.state.Queue = []domain.Track{
			{URI: "spotify:track:r1", Name: "R1", QueueSource: domain.QueueSourceAutoplay},
			{URI: "spotify:track:r2", Name: "R2", QueueSource: domain.QueueSourceAutoplay},
			{URI: "spotify:track:r3", Name: "R3", QueueSource: domain.QueueSourceAutoplay},
		}
	})
	engine.took()

	must(t, player.Next(context.Background()))
	if calls := engine.took(); !slices.Equal(calls, []string{"next"}) {
		t.Fatalf("recommendations were skipped: %v", calls)
	}
	must(t, player.PlayQueued(context.Background(), player.State().Queue[1]))
	state := player.State()
	if state.Track.URI != "spotify:track:r3" || state.ContextURI != domain.TrackStationPrefix+seed.ID {
		t.Fatalf("station was lost after picking a recommendation: %+v", state)
	}
}

func TestStationEndsWhenAnotherContextStarts(t *testing.T) {
	player, _, catalog := newTestPlayer(t, true)
	catalog.top = makeTracks(3)
	must(t, player.PlayWave(context.Background()))
	must(t, player.PlayTracks(context.Background(), makeTracks(2), "", "spotify:artist:a"))
	if uri := player.State().ContextURI; uri != "spotify:artist:a" {
		t.Fatalf("unexpected context %q", uri)
	}
}

func TestStationLocksShuffleAndRepeat(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	catalog.top = makeTracks(3)
	engine.update(false, func() { engine.state.CanShuffle, engine.state.CanRepeat = true, true })
	must(t, player.PlayWave(context.Background()))
	if state := player.State(); state.CanShuffle || state.CanRepeat {
		t.Fatalf("modes must be locked in the wave: %+v", state)
	}

	engine.update(false, func() { engine.state.Repeat = domain.RepeatTrack })
	if state := player.State(); state.CanShuffle || !state.CanRepeat {
		t.Fatalf("active repeat must stay switchable: %+v", state)
	}

	must(t, player.PlayTracks(context.Background(), makeTracks(2), "", "spotify:artist:a"))
	if state := player.State(); !state.CanShuffle || !state.CanRepeat {
		t.Fatalf("modes stayed locked after the wave: %+v", state)
	}
}
