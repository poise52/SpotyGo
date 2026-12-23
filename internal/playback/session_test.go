package playback

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type memorySessions struct {
	mu    sync.Mutex
	saved domain.PlaybackSession
}

func (m *memorySessions) Load() (domain.PlaybackSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.saved, nil
}

func (m *memorySessions) Save(session domain.PlaybackSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saved = session
	return nil
}

func openSession(t *testing.T, sessions *memorySessions, catalog *fakeCatalog) (*Player, *fakeEngine) {
	t.Helper()
	engine := &fakeEngine{offline: true, state: domain.PlayerState{Repeat: domain.RepeatOff}}
	player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, catalog, discardBus{}, sessions)
	t.Cleanup(player.Close)
	return player, engine
}

func startFresh(t *testing.T, sessions *memorySessions, catalog *fakeCatalog) (*Player, *fakeEngine) {
	t.Helper()
	player, engine := openSession(t, sessions, catalog)
	engine.update(false, func() { engine.offline, engine.active = false, true })
	return player, engine
}

func reconnect(engine *fakeEngine, trackURI, contextURI string, native ...domain.Track) {
	engine.update(false, func() { engine.offline = false })
	engine.update(true, func() { engine.state.Track = &domain.Track{URI: trackURI, Name: trackURI} })
	engine.update(false, func() { engine.state.Status = domain.StatusPaused; engine.state.DurationMs = 200_000 })
	engine.update(false, func() { engine.state.ContextURI = contextURI })
	engine.update(false, func() { engine.state.Queue = native })
}

func queueURIs(player *Player) []string {
	var uris []string
	for _, track := range player.State().Queue {
		uris = append(uris, track.URI)
	}
	return uris
}

func TestSessionRestoresListAndQueue(t *testing.T) {
	ctx, sessions, tracks := context.Background(), &memorySessions{}, makeTracks(6)
	first, _ := startFresh(t, sessions, &fakeCatalog{})
	must(t, first.PlayTracks(ctx, tracks, tracks[2].URI, "spotify:collection"))
	must(t, first.Enqueue(ctx, domain.Track{URI: "spotify:track:mine", Name: "Mine"}))
	want := queueURIs(first)
	first.Close()

	second, engine := openSession(t, sessions, &fakeCatalog{})
	reconnect(engine, tracks[2].URI, tracks[2].URI)
	if got := queueURIs(second); !slices.Equal(got, want) {
		t.Fatalf("restored queue %v, want %v", got, want)
	}
	if source := second.State().ContextURI; source != "spotify:collection" {
		t.Fatalf("restored source %q", source)
	}

	engine.took()
	must(t, second.Next(ctx))
	must(t, second.Next(ctx))
	wantCalls := []string{"activate", "play spotify:track:mine", "play " + tracks[3].URI}
	if calls := engine.took(); !slices.Equal(calls, wantCalls) {
		t.Fatalf("calls %v, want %v", calls, wantCalls)
	}
}

func TestSessionKeepsShuffledOrder(t *testing.T) {
	sessions, tracks := &memorySessions{}, makeTracks(20)
	first, _ := startFresh(t, sessions, &fakeCatalog{})
	must(t, first.PlayTracks(context.Background(), tracks, tracks[0].URI, "spotify:artist:a"))
	must(t, first.SetShuffle(context.Background(), true))
	want := queueURIs(first)
	first.Close()

	second, engine := openSession(t, sessions, &fakeCatalog{})
	reconnect(engine, tracks[0].URI, tracks[0].URI)
	if got := queueURIs(second); !slices.Equal(got, want) || !second.State().Shuffle {
		t.Fatalf("shuffle=%v order %v, want %v", second.State().Shuffle, got, want)
	}
}

func TestSessionDoesNotRepeatTrackAlreadyHandedToEngine(t *testing.T) {
	sessions, tracks := &memorySessions{}, makeTracks(4)
	first, engine := startFresh(t, sessions, &fakeCatalog{})
	must(t, first.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
	nearEnd(engine)
	if !first.waitFor(context.Background(), time.Second, func() bool { return firstURI(first.raw.Queue) == tracks[1].URI }) {
		t.Fatal("next track was not handed over")
	}
	want := queueURIs(first)
	first.Close()

	second, restarted := openSession(t, sessions, &fakeCatalog{})
	reconnect(restarted, tracks[0].URI, tracks[0].URI,
		domain.Track{URI: tracks[1].URI, Name: "Handed", QueueSource: domain.QueueSourceUser})
	if got := queueURIs(second); !slices.Equal(got, want) {
		t.Fatalf("restored queue %v, want %v", got, want)
	}
	restarted.update(false, func() { restarted.active = true; restarted.state.Queue = nil })
	restarted.start(tracks[1].URI)
	if got := queueURIs(second); !slices.Equal(got, []string{tracks[2].URI, tracks[3].URI}) {
		t.Fatalf("queue after handed track %v", got)
	}
}

func TestSessionYieldsToNewerPlayback(t *testing.T) {
	tracks := makeTracks(4)
	cases := map[string]struct {
		track, context string
		status         domain.PlaybackStatus
	}{
		"another track":         {"spotify:track:other", "spotify:track:other", domain.StatusPaused},
		"another context":       {tracks[0].URI, "spotify:album:other", domain.StatusPaused},
		"playing on the phone":  {tracks[0].URI, tracks[0].URI, domain.StatusPlaying},
		"jam joined in between": {tracks[0].URI, "spotify:list:jam-list:x", domain.StatusPaused},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := &memorySessions{}
			first, _ := startFresh(t, sessions, &fakeCatalog{})
			must(t, first.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
			first.Close()

			second, engine := openSession(t, sessions, &fakeCatalog{})
			engine.update(false, func() {
				engine.offline = false
				engine.state.Track = &domain.Track{URI: tc.track, Name: "Newer"}
				engine.state.ContextURI, engine.state.Status = tc.context, tc.status
				engine.state.IsJam = name == "jam joined in between"
			})
			if state := second.State(); len(state.Queue) != 0 || state.ContextURI != tc.context {
				t.Fatalf("stale list restored: %+v", state)
			}
		})
	}
}

func TestSessionDropsListWhenAnotherDeviceTakesOver(t *testing.T) {
	sessions, tracks := &memorySessions{}, makeTracks(4)
	first, _ := startFresh(t, sessions, &fakeCatalog{})
	must(t, first.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
	first.Close()

	second, engine := openSession(t, sessions, &fakeCatalog{})
	reconnect(engine, tracks[0].URI, tracks[0].URI)
	engine.start("spotify:track:phone")
	if got := queueURIs(second); len(got) != 0 {
		t.Fatalf("list survived playback on another device: %v", got)
	}
}

func TestSessionContinuesLoadingLikedTracks(t *testing.T) {
	liked := makeTracks(120)
	sessions := &memorySessions{saved: domain.PlaybackSession{
		TrackURI:   liked[0].URI,
		ContextURI: liked[0].URI,
		List:       &domain.SessionList{Source: likedTracksURI, Tracks: liked[:2], Order: []int{0, 1}, NextOffset: 2},
	}}
	player, engine := openSession(t, sessions, &fakeCatalog{liked: liked})
	reconnect(engine, liked[0].URI, liked[0].URI)
	if !player.waitFor(context.Background(), time.Second, func() bool {
		return player.list != nil && len(player.list.items) == len(liked) && player.list.nextOffset == 0
	}) {
		t.Fatal("liked tracks were not loaded to the end")
	}
}

func TestSessionRestoresStation(t *testing.T) {
	sessions, catalog, seed := &memorySessions{}, &fakeCatalog{top: makeTracks(3)}, domain.Track{URI: "spotify:track:seed", Name: "Seed"}
	first, _ := startFresh(t, sessions, catalog)
	must(t, first.PlayRadio(context.Background(), seed))
	want := first.State().ContextURI
	first.Close()

	second, engine := openSession(t, sessions, catalog)
	reconnect(engine, seed.URI, seed.URI)
	if got := second.State().ContextURI; got != want {
		t.Fatalf("restored station %q, want %q", got, want)
	}
	engine.took()
	must(t, second.Next(context.Background()))
	if calls := engine.took(); len(calls) != 2 || calls[0] != "activate" || calls[1] == "play "+seed.URI {
		t.Fatalf("station must continue with a new seed, got %v", calls)
	}
}

func TestSessionSurvivesEngineThatNeverConnects(t *testing.T) {
	sessions, tracks := &memorySessions{}, makeTracks(3)
	first, _ := startFresh(t, sessions, &fakeCatalog{})
	must(t, first.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
	first.Close()

	second, _ := openSession(t, sessions, &fakeCatalog{})
	second.Close()
	if saved, _ := sessions.Load(); saved.List == nil {
		t.Fatal("session was lost without a working engine")
	}
}

func TestSignOutErasesSession(t *testing.T) {
	sessions, tracks := &memorySessions{}, makeTracks(3)
	player, _ := startFresh(t, sessions, &fakeCatalog{})
	must(t, player.PlayTracks(context.Background(), tracks, "", "spotify:artist:a"))
	player.saveSession()
	must(t, player.Stop(context.Background()))
	if saved, _ := sessions.Load(); !saved.IsEmpty() {
		t.Fatalf("session survived sign out: %+v", saved)
	}
}

func TestDamagedSessionListIsIgnored(t *testing.T) {
	tracks := makeTracks(2)
	for name, list := range map[string]domain.SessionList{
		"empty":         {},
		"bad cursor":    {Tracks: tracks, Order: []int{0, 1}, Cursor: 2},
		"missing order": {Tracks: tracks, Order: []int{0}},
		"repeated":      {Tracks: tracks, Order: []int{1, 1}},
		"out of range":  {Tracks: tracks, Order: []int{0, 7}},
	} {
		if _, ok := restoreTrackList(list, func() string { return "id" }); ok {
			t.Fatalf("%s list was accepted", name)
		}
	}
}

func firstURI(tracks []domain.Track) string {
	if len(tracks) == 0 {
		return ""
	}
	return tracks[0].URI
}
