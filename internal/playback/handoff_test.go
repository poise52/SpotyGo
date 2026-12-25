package playback

import (
	"errors"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func awaitHandoff(t *testing.T, player *Player, uri string) {
	t.Helper()
	eventually(t, "handoff of "+uri, func() bool {
		player.mu.Lock()
		defer player.mu.Unlock()
		return player.handoff != nil && player.handoff.track.URI == uri && indexQueued(player.raw.Queue, uri) >= 0
	})
}

func TestRepeatedStartKeepsTheHandoff(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(4)
	must(t, player.PlayTracks(t.Context(), tracks, "", "spotify:artist:a"))
	nearEnd(engine)
	awaitHandoff(t, player, tracks[1].URI)
	want := queueURIs(player)

	engine.update(true, func() {})
	if got := queueURIs(player); !slices.Equal(got, want) {
		t.Fatalf("a repeated start of the same track moved the queue to %v, was %v", got, want)
	}
	engine.finishTrack()
	if got := queueURIs(player); !slices.Equal(got, want[1:]) {
		t.Fatalf("the queue continues with %v, want %v", got, want[1:])
	}
}

func TestSubstitutedTrackStillAdvancesTheList(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(4)
	must(t, player.PlayTracks(t.Context(), tracks, "", "spotify:artist:a"))
	nearEnd(engine)
	awaitHandoff(t, player, tracks[1].URI)

	engine.update(false, func() { engine.state.Queue = nil })
	player.mu.Lock()
	player.raw.Queue = []domain.Track{{URI: tracks[1].URI, QueueSource: domain.QueueSourceUser}}
	player.mu.Unlock()
	engine.start("spotify:track:other-release")
	if got, want := queueURIs(player), uris(tracks[2:]); !slices.Equal(got, want) {
		t.Fatalf("after another release of the promised track the queue is %v, want %v", got, want)
	}
}

func TestQuickNextInAnAlbumPlaysTheWholeQueue(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	playAlbum(engine)
	for _, track := range makeTracks(2) {
		must(t, player.Enqueue(t.Context(), track))
	}
	engine.lag = engineLag / 5

	must(t, player.Next(t.Context()))
	must(t, player.Next(t.Context()))
	eventually(t, "the second queued track", func() bool { return player.State().Track.URI == "spotify:track:t1" })
	if got, want := queueURIs(player), []string{"spotify:track:c1", "spotify:track:c2"}; !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
}

func TestPrevReturnsFromRecommendationsToTheList(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(3)
	must(t, player.PlayTracks(t.Context(), tracks, tracks[2].URI, "spotify:artist:a"))
	engine.start("spotify:track:recommended")

	for _, want := range []string{tracks[2].URI, tracks[1].URI} {
		must(t, player.Prev(t.Context()))
		if got := player.State().Track.URI; got != want {
			t.Fatalf("prev played %s, want %s", got, want)
		}
	}
}

func TestEngineRestartPlaysThePromisedTrackOnce(t *testing.T) {
	for name, kept := range map[string]bool{"queue is kept": true, "queue is lost": false} {
		for source, own := range map[string]bool{"own queue": true, "list": false} {
			t.Run(name+" "+source, func(t *testing.T) {
				player, engine, _ := newTestPlayer(t, true)
				tracks := makeTracks(4)
				must(t, player.PlayTracks(t.Context(), tracks, "", "spotify:artist:a"))
				if own {
					must(t, player.Enqueue(t.Context(), domain.Track{URI: "spotify:track:mine", Name: "Mine"}))
				}
				want := queueURIs(player)
				nearEnd(engine)
				awaitHandoff(t, player, want[0])

				native := engine.State().Queue
				if !kept {
					native = nil
				}
				engine.update(false, func() {
					engine.offline, engine.active = true, false
					engine.state = domain.PlayerState{Status: domain.StatusStopped, Repeat: domain.RepeatOff, DeviceName: "SpotyGo"}
				})
				reconnect(engine, tracks[0].URI, tracks[0].URI, native...)
				if got := queueURIs(player); !slices.Equal(got, want) {
					t.Fatalf("after the restart the queue is %v, was %v", got, want)
				}

				engine.update(false, func() { engine.active, engine.state.Status = true, domain.StatusPlaying })
				for i, uri := range want {
					nearEnd(engine)
					awaitHandoff(t, player, uri)
					engine.finishTrack()
					if got := queueURIs(player); player.State().Track.URI != uri || !slices.Equal(got, want[i+1:]) {
						t.Fatalf("%s plays before %v, want %s before %v", player.State().Track.URI, got, uri, want[i+1:])
					}
				}
			})
		}
	}
}

func TestFailedContextStartFollowsTheEngine(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	tracks := makeTracks(4)
	must(t, player.PlayTracks(t.Context(), tracks, "", "spotify:artist:a"))
	handedOver(t, engine, tracks[1].URI)

	catalog.startErr = []error{domain.ErrNetwork}
	if err := player.PlayContext(t.Context(), "spotify:playlist:p", "spotify:track:t9"); !errors.Is(err, domain.ErrNetwork) {
		t.Fatalf("expected a network error, got %v", err)
	}
	if got, want := queueURIs(player), uris(tracks[2:]); player.State().Track.URI != tracks[1].URI || !slices.Equal(got, want) {
		t.Fatalf("%s plays before %v, want %s before %v", player.State().Track.URI, got, tracks[1].URI, want)
	}
}

func TestFailedPickKeepsTheQueueOrder(t *testing.T) {
	failures := map[string]func(*testing.T, *Player, *fakeEngine){
		"list": func(t *testing.T, player *Player, engine *fakeEngine) {
			must(t, player.PlayTracks(t.Context(), makeTracks(2), "", "spotify:artist:a"))
			engine.playErr = domain.ErrEngineOffline
		},
		"album": func(_ *testing.T, _ *Player, engine *fakeEngine) {
			playAlbum(engine)
			engine.queueErr = domain.ErrEngineOffline
		},
	}
	for name, prepare := range failures {
		t.Run(name, func(t *testing.T) {
			player, engine, _ := newTestPlayer(t, true)
			prepare(t, player, engine)
			for _, uri := range []string{"spotify:track:q1", "spotify:track:q2", "spotify:track:q3"} {
				must(t, player.Enqueue(t.Context(), domain.Track{URI: uri, Name: uri}))
			}
			before := queueURIs(player)
			if err := player.PlayQueued(t.Context(), player.State().Queue[2]); !errors.Is(err, domain.ErrEngineOffline) {
				t.Fatalf("expected the engine error, got %v", err)
			}
			if after := queueURIs(player); !slices.Equal(after, before) {
				t.Fatalf("a failed start reordered the queue: %v, was %v", after, before)
			}
		})
	}
}
