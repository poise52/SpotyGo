package playback

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
)

type likedCatalog struct {
	fakeCatalog
	requests atomic.Int32
	failures atomic.Int32
	hold     func(offset int)
}

func (c *likedCatalog) GetContextTracks(ctx context.Context, uri string, offset, limit int) (domain.TrackPage, error) {
	c.requests.Add(1)
	if c.hold != nil {
		c.hold(offset)
	}
	if offset >= 100 && c.failures.Add(-1) >= 0 {
		return domain.TrackPage{}, domain.ErrNetwork
	}
	return c.fakeCatalog.GetContextTracks(ctx, uri, offset, limit)
}

func newLikedPlayer(t *testing.T, total int) (*Player, *fakeEngine, *likedCatalog) {
	t.Helper()
	engine := &fakeEngine{active: true, state: domain.PlayerState{DeviceName: "SpotyGo", Repeat: domain.RepeatOff}}
	catalog := &likedCatalog{fakeCatalog: fakeCatalog{liked: makeTracks(total)}}
	player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, catalog, discardBus{}, &memorySessions{})
	t.Cleanup(player.Close)
	engine.update(false, func() {})
	return player, engine, catalog
}

func listSize(player *Player) int {
	player.mu.Lock()
	defer player.mu.Unlock()
	return len(player.list.items)
}

func TestLikedTracksLoadAfterAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		player, _, catalog := newLikedPlayer(t, 300)
		defer player.Close()
		catalog.failures.Store(4)
		must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
		synctest.Wait()
		if got := listSize(player); got != 100 {
			t.Fatalf("%d tracks are loaded before the outage", got)
		}
		time.Sleep(2 * extendRetryMin)
		if got := catalog.requests.Load(); got > 3 {
			t.Fatalf("%d requests during the outage", got)
		}
		time.Sleep(extendRetryMax)
		synctest.Wait()
		if got := listSize(player); got != 300 {
			t.Fatalf("one outage left %d of 300 tracks", got)
		}
	})
}

func TestLoadedLikedTracksAreNotRequestedAgain(t *testing.T) {
	player, _, catalog := newLikedPlayer(t, 400)
	must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
	eventually(t, "all liked tracks", func() bool { return listSize(player) == 400 })
	first := catalog.requests.Load()

	for i := range 5 {
		must(t, player.PlayTracks(t.Context(), catalog.liked[:50], catalog.liked[i+1].URI, likedTracksURI))
		if got := listSize(player); got != 400 {
			t.Fatalf("a click inside the list left %d of 400 tracks", got)
		}
	}
	if got := catalog.requests.Load() - first; got != 0 {
		t.Fatalf("5 clicks inside a loaded list cost %d requests", got)
	}
}

func TestChangedLikedTracksAreRequestedAgain(t *testing.T) {
	changes := map[string]func(*Player, *likedCatalog){
		"a track was liked":           func(_ *Player, c *likedCatalog) { c.liked = slices.Insert(c.liked, 0, makeTracks(200)[199]) },
		"a track was unliked":         func(_ *Player, c *likedCatalog) { c.liked = slices.Delete(c.liked, 3, 4) },
		"a track left the play queue": func(p *Player, _ *likedCatalog) { p.Dequeue(p.State().Queue[7].QueueID) },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			player, _, catalog := newLikedPlayer(t, 120)
			must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
			eventually(t, "all liked tracks", func() bool { return listSize(player) == 120 })
			change(player, catalog)

			must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
			eventually(t, "the changed list", func() bool { return listSize(player) == len(catalog.liked) })
		})
	}
}

func TestShuffleStartsAnywhereInLoadedLikedTracks(t *testing.T) {
	player, _, catalog := newLikedPlayer(t, 400)
	must(t, player.SetShuffle(t.Context(), true))
	must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
	eventually(t, "all liked tracks", func() bool { return listSize(player) == 400 })

	first := uris(catalog.liked[:50])
	for range 100 {
		must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
		if !slices.Contains(first, player.State().Track.URI) {
			return
		}
	}
	t.Fatal("shuffle never leaves the first page")
}

func TestQueueIsTrueWhileLikedTracksLoad(t *testing.T) {
	player, _, catalog := newLikedPlayer(t, 400)
	release, reached := make(chan struct{}), make(chan struct{})
	defer close(release)
	catalog.hold = func(offset int) {
		if offset == 300 {
			close(reached)
			<-release
		}
	}
	must(t, player.SetShuffle(t.Context(), true))
	must(t, player.PlayTracks(t.Context(), catalog.liked[:100], "", likedTracksURI))
	<-reached

	promised := queueURIs(player)
	for _, want := range promised[:5] {
		must(t, player.Next(t.Context()))
		if got := player.State().Track.URI; got != want {
			t.Fatalf("the queue promised %s, but %s plays", want, got)
		}
	}
}

func TestLoadingLosesNoTrackAroundTheHandoff(t *testing.T) {
	player, engine, catalog := newLikedPlayer(t, 400)
	release := make(chan struct{})
	catalog.hold = func(offset int) {
		if offset == 50 {
			<-release
		}
	}
	must(t, player.SetShuffle(t.Context(), true))
	must(t, player.PlayTracks(t.Context(), catalog.liked[:50], "", likedTracksURI))
	nearEnd(engine)
	eventually(t, "handoff", func() bool { return len(engine.State().Queue) > 0 })
	close(release)
	eventually(t, "all liked tracks", func() bool { return listSize(player) == 400 })
	engine.finishTrack()

	player.mu.Lock()
	defer player.mu.Unlock()
	if player.list.cursor != 1 {
		t.Fatalf("%d tracks were put before the handed one and will never play", player.list.cursor-1)
	}
}
