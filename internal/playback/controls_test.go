package playback

import (
	"context"
	"errors"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func TestNextPrefersUserQueueAndKeepsNativeContext(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx := context.Background()
	playAlbum(engine)
	must(t, player.Enqueue(ctx, makeTracks(1)[0]))

	must(t, player.Next(ctx))
	if calls := engine.took(); !slices.Equal(calls, []string{"queue spotify:track:t0", "next"}) {
		t.Fatalf("unexpected commands: %v", calls)
	}
	state := player.State()
	if state.Track.URI != "spotify:track:t0" || state.ContextURI != "spotify:album:a" || len(state.Queue) != 2 {
		t.Fatalf("unexpected state: %+v", state)
	}
}

func TestTrackListPlaysThroughWithRepeatAndShuffle(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx := context.Background()
	must(t, player.PlayTracks(ctx, makeTracks(100), "spotify:track:t95", "spotify:search:x"))

	state := player.State()
	if state.Track.URI != "spotify:track:t95" || len(state.Queue) != 4 || state.ContextURI != "spotify:search:x" {
		t.Fatalf("unexpected list state: track=%s queue=%d", state.Track.URI, len(state.Queue))
	}

	must(t, player.SetRepeat(ctx, domain.RepeatContext))
	if player.State().Repeat != domain.RepeatContext || engine.State().Repeat != domain.RepeatOff {
		t.Fatal("list repeat must be handled by the app")
	}

	must(t, player.SetShuffle(ctx, true))
	if state = player.State(); !state.Shuffle || state.Track.URI != "spotify:track:t95" || len(state.Queue) != upcomingLimit {
		t.Fatalf("unexpected shuffled state: %d", len(state.Queue))
	}
	must(t, player.SetShuffle(ctx, false))

	for range 5 {
		must(t, player.Next(ctx))
	}
	if got := player.State().Track.URI; got != "spotify:track:t0" {
		t.Fatalf("repeat must wrap, got %s", got)
	}

	nearEnd(engine)
	eventually(t, "handoff", func() bool { return slices.Contains(engine.took(), "queue spotify:track:t1") })
	must(t, engine.Next(ctx))
	if next := player.State().Queue[0].URI; next != "spotify:track:t2" {
		t.Fatalf("list must advance with the engine, next=%s", next)
	}

	must(t, player.Prev(ctx))
	if got := player.State().Track.URI; got != "spotify:track:t0" {
		t.Fatalf("prev must return to the previous list track, got %s", got)
	}
}

func TestLikedTracksLoadRemainingPages(t *testing.T) {
	player, _, catalog := newTestPlayer(t, true)
	catalog.liked = makeTracks(170)
	must(t, player.PlayTracks(context.Background(), catalog.liked[:50], "", likedTracksURI))
	eventually(t, "all liked pages", func() bool {
		player.mu.Lock()
		defer player.mu.Unlock()
		return len(player.list.items) == 170
	})
}

func TestPlayQueuedKeepsOtherEntries(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	ctx := context.Background()
	playAlbum(engine)
	for _, track := range makeTracks(3) {
		must(t, player.Enqueue(ctx, track))
	}

	must(t, player.PlayQueued(ctx, player.State().Queue[1]))
	state := player.State()
	if state.Track.URI != "spotify:track:t1" || state.Queue[0].URI != "spotify:track:t0" || state.Queue[1].URI != "spotify:track:t2" {
		t.Fatalf("unexpected state: track=%s queue=%v", state.Track.URI, uris(state.Queue))
	}

	must(t, player.PlayQueued(ctx, state.Queue[3]))
	want := domain.PlaybackRequest{ContextURI: "spotify:album:a", OffsetURI: "spotify:track:c2", DeviceID: "own"}
	if len(catalog.starts) != 1 || catalog.starts[0].ContextURI != want.ContextURI ||
		catalog.starts[0].OffsetURI != want.OffsetURI || catalog.starts[0].DeviceID != want.DeviceID {
		t.Fatalf("unexpected start request: %+v", catalog.starts)
	}
}

func TestPlayContextTargetsOwnDevice(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, false)
	ctx := context.Background()

	must(t, player.PlayContext(ctx, "spotify:playlist:p", ""))
	if calls := engine.took(); !slices.Equal(calls, []string{"activate", "play spotify:playlist:p"}) || len(catalog.starts) != 0 {
		t.Fatalf("context must start on soloist: %v", calls)
	}

	player.mu.Lock()
	player.deviceID = "stale"
	player.mu.Unlock()
	catalog.startErr = []error{domain.ErrDeviceNotFound}
	must(t, player.PlayContext(ctx, "spotify:playlist:p", "spotify:track:t5"))
	if len(catalog.starts) != 2 || catalog.starts[1].DeviceID != "own" {
		t.Fatalf("stale device must be resolved again: %+v", catalog.starts)
	}

	failure := errors.New("restricted")
	catalog.startErr = []error{failure}
	if err := player.PlayContext(ctx, "spotify:playlist:p", "spotify:track:t5"); !errors.Is(err, failure) {
		t.Fatalf("error must reach the caller, got %v", err)
	}
	if calls := engine.took(); len(calls) != 0 {
		t.Fatalf("failed context must not play a single track: %v", calls)
	}
}

func TestInactiveControlsSkipOnce(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, false)
	must(t, player.Next(context.Background()))
	if calls := engine.took(); catalog.skips != 1 || len(calls) != 0 {
		t.Fatalf("expected a single remote skip: skips=%d calls=%v", catalog.skips, calls)
	}
}

func TestRemoteDeviceReceivesPlayback(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, false)
	ctx := context.Background()
	must(t, player.Transfer(ctx, "phone"))
	must(t, player.PlayTracks(ctx, makeTracks(100), "spotify:track:t95", ""))
	if calls := engine.took(); len(calls) != 0 || len(catalog.starts) != 1 {
		t.Fatalf("playback must go to the phone: %v", calls)
	}
	request := catalog.starts[0]
	if request.DeviceID != "phone" || len(request.TrackURIs) != 15 || request.OffsetURI != "spotify:track:t95" {
		t.Fatalf("unexpected request: %+v", request)
	}
}

func TestToggleStartsQueueWhenIdle(t *testing.T) {
	player, engine, _ := newTestPlayer(t, false)
	ctx := context.Background()
	must(t, player.Enqueue(ctx, makeTracks(1)[0]))
	must(t, player.Toggle(ctx))
	if calls := engine.took(); !slices.Equal(calls, []string{"activate", "play spotify:track:t0"}) {
		t.Fatalf("unexpected commands: %v", calls)
	}
	if len(player.State().Queue) != 0 {
		t.Fatal("played track must leave the queue")
	}
}

func TestStopClearsSessionStateAndDeactivates(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	if err := player.PlayTracks(context.Background(), makeTracks(5), "", "spotify:collection"); err != nil {
		t.Fatal(err)
	}
	if err := player.Enqueue(context.Background(), makeTracks(1)[0]); err != nil {
		t.Fatal(err)
	}
	engine.took()

	if err := player.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls := engine.took(); !slices.Equal(calls, []string{"deactivate"}) {
		t.Fatalf("unexpected engine calls %v", calls)
	}
	if state := player.State(); len(state.Queue) != 0 || len(state.Previous) != 0 {
		t.Fatalf("queue survived sign out: %+v", state)
	}
}

func TestLiveJamRejectsContextsAndStations(t *testing.T) {
	for name, play := range jamPlays() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			player, engine, catalog := newTestPlayer(t, true)
			catalog.top = []domain.Track{albumTrack()}
			engine.liveJam = true
			engine.update(false, func() { engine.state.IsJam = true })

			if err := play(player); !errors.Is(err, domain.ErrJamActive) {
				t.Fatalf("expected ErrJamActive, got %v", err)
			}
			if slices.Contains(engine.took(), "play "+albumTrack().URI) {
				t.Fatal("track of a live jam must not be replaced")
			}
		})
	}
}

func TestStaleJamContextIsLeftBeforePlayback(t *testing.T) {
	for name, play := range jamPlays() {
		t.Run(name, func(t *testing.T) {
			player, engine, catalog := newTestPlayer(t, true)
			catalog.top = []domain.Track{albumTrack()}
			engine.update(false, func() { engine.state.IsJam = true })

			must(t, play(player))
			if player.State().IsJam {
				t.Fatal("stale jam context must be left")
			}
		})
	}
	player, engine, _ := newTestPlayer(t, true)
	engine.update(false, func() { engine.state.IsJam = true })
	next := albumTrack()
	next.URI = "spotify:track:next"
	must(t, player.PlayTracks(t.Context(), []domain.Track{albumTrack(), next}, "", "spotify:playlist:p"))
	if queue := player.State().Queue; len(queue) != 1 || queue[0].URI != next.URI {
		t.Fatalf("expected own queue after a stale jam, got %+v", queue)
	}
}

func albumTrack() domain.Track {
	return domain.Track{URI: "spotify:track:seed", Name: "Seed", Album: domain.Album{URI: "spotify:album:seed"}}
}

func jamPlays() map[string]func(*Player) error {
	return map[string]func(*Player) error{
		"context": func(p *Player) error { return p.PlayContext(context.Background(), "spotify:playlist:p", "") },
		"wave":    func(p *Player) error { return p.PlayWave(context.Background()) },
		"radio":   func(p *Player) error { return p.PlayRadio(context.Background(), albumTrack()) },
	}
}

func TestModesFollowSpotifyOnceTheListIsOver(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(2)
	must(t, player.PlayTracks(context.Background(), tracks, tracks[1].URI, "spotify:artist:a"))
	if state := player.State(); !state.CanShuffle || !state.CanRepeat {
		t.Fatalf("own list must allow modes: %+v", state)
	}

	engine.start("spotify:track:recommended")
	if state := player.State(); state.CanShuffle || state.CanRepeat {
		t.Fatalf("recommendations must follow spotify: %+v", state)
	}

	engine.update(false, func() { engine.state.CanShuffle, engine.state.CanRepeat = true, true })
	if state := player.State(); !state.CanShuffle || !state.CanRepeat {
		t.Fatalf("spotify permission was ignored: %+v", state)
	}
}
