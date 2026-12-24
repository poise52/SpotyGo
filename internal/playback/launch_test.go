package playback

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"spotygo/internal/domain"
)

func handedOver(t *testing.T, engine *fakeEngine, uri string) {
	t.Helper()
	nearEnd(engine)
	eventually(t, "handoff of "+uri, func() bool { return indexQueued(engine.State().Queue, uri) == 0 })
}

func TestStartingAnotherTrackDropsTheHandedOne(t *testing.T) {
	ctx, tracks := context.Background(), makeTracks(6)
	starts := map[string]func(*Player) error{
		"list":   func(p *Player) error { return p.PlayTracks(ctx, tracks, tracks[3].URI, "spotify:artist:a") },
		"queued": func(p *Player) error { return p.PlayQueued(ctx, p.State().Queue[2]) },
		"track":  func(p *Player) error { return p.PlayTrack(ctx, tracks[3].URI) },
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			player, engine, _ := newTestPlayer(t, true)
			must(t, player.PlayTracks(ctx, tracks, "", "spotify:artist:a"))
			handedOver(t, engine, tracks[1].URI)

			must(t, start(player))
			state := player.State()
			if state.Track.URI != tracks[3].URI {
				t.Fatalf("playing %s, want %s", state.Track.URI, tracks[3].URI)
			}
			if slices.Contains(uris(state.Queue), tracks[1].URI) || slices.Contains(uris(state.Previous), tracks[1].URI) {
				t.Fatalf("handed track is left behind: queue=%v previous=%v", uris(state.Queue), uris(state.Previous))
			}
			if uris(state.Previous)[0] != tracks[0].URI {
				t.Fatalf("unexpected history %v", uris(state.Previous))
			}
		})
	}
}

func TestHandedTrackCanBeStartedDirectly(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx, tracks := context.Background(), makeTracks(4)
	must(t, player.PlayTracks(ctx, tracks, "", "spotify:artist:a"))
	handedOver(t, engine, tracks[1].URI)

	must(t, player.PlayTracks(ctx, tracks, tracks[1].URI, "spotify:artist:a"))
	state := player.State()
	if state.Track.URI != tracks[1].URI || !slices.Equal(uris(state.Queue), []string{tracks[2].URI, tracks[3].URI}) {
		t.Fatalf("track=%s queue=%v", state.Track.URI, uris(state.Queue))
	}
}

func TestUserQueueSurvivesAnotherStart(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx, tracks := context.Background(), makeTracks(6)
	must(t, player.PlayTracks(ctx, tracks[:3], "", "spotify:artist:a"))
	must(t, player.Enqueue(ctx, tracks[5]))
	handedOver(t, engine, tracks[5].URI)

	must(t, player.PlayTracks(ctx, tracks[:5], tracks[2].URI, "spotify:artist:b"))
	if got, want := uris(player.State().Queue), []string{tracks[5].URI, tracks[3].URI, tracks[4].URI}; !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}

	must(t, engine.Next(ctx))
	if got, want := uris(player.State().Queue), []string{tracks[3].URI, tracks[4].URI}; !slices.Equal(got, want) {
		t.Fatalf("queue after the user track %v, want %v", got, want)
	}
}

func TestNextTrackIsNotHandedOverBeforeTheStart(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx, tracks := context.Background(), makeTracks(6)
	engine.start("spotify:track:old")
	nearEnd(engine)
	engine.mu.Lock()
	engine.holdStart = true
	engine.mu.Unlock()
	engine.took()

	must(t, player.PlayTracks(ctx, tracks, tracks[2].URI, "spotify:artist:a"))
	time.Sleep(50 * time.Millisecond)
	if calls := engine.took(); slices.ContainsFunc(calls, func(call string) bool { return strings.HasPrefix(call, "queue ") }) {
		t.Fatalf("handed over by the clock of the old track: %v", calls)
	}

	engine.start(tracks[2].URI)
	if got := uris(player.State().Queue); got[0] != tracks[3].URI {
		t.Fatalf("list ran ahead: %v", got)
	}
	handedOver(t, engine, tracks[3].URI)
}

func TestFailedStartResumesHandoff(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(3)
	must(t, player.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
	err := player.launchTrack(context.Background(), func() error { return domain.ErrEngineOffline })
	if err == nil || player.launch != nil {
		t.Fatalf("launch must end with the error, got %v", err)
	}
	handedOver(t, engine, tracks[1].URI)
}
