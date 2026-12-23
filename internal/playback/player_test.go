package playback

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type fakeEngine struct {
	mu       sync.Mutex
	state    domain.PlayerState
	active   bool
	calls    []string
	queueErr error
	liveJam  bool
	offline  bool
	observer func(domain.EngineUpdate)
}

func (f *fakeEngine) update(started bool, change func()) {
	f.mu.Lock()
	change()
	update := domain.EngineUpdate{State: f.state, Active: f.active, Connected: !f.offline, TrackStarted: started}
	observer := f.observer
	f.mu.Unlock()
	observer(update)
}

func (f *fakeEngine) record(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeEngine) took() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := f.calls
	f.calls = nil
	return calls
}

func (f *fakeEngine) start(uri string) {
	f.update(true, func() {
		f.state.Track = &domain.Track{URI: uri, ID: strings.TrimPrefix(uri, trackURIPrefix), Name: uri}
		f.state.Status = domain.StatusPlaying
		f.state.DurationMs = 200_000
		f.state.PositionMs = 0
		f.state.UpdatedAtMs = time.Now().UnixMilli()
	})
}

func (f *fakeEngine) Play(_ context.Context, uri, _ string) error {
	f.record("play " + uri)
	if !strings.HasPrefix(uri, trackURIPrefix) && !f.liveJam {
		f.update(false, func() { f.state.IsJam = false; f.state.ContextURI = uri })
	}
	if strings.HasPrefix(uri, trackURIPrefix) {
		f.update(false, func() { f.state.ContextURI = uri; f.state.Queue = nil })
		f.start(uri)
	}
	return nil
}

func (f *fakeEngine) AddToQueue(_ context.Context, uri string) error {
	f.record("queue " + uri)
	if f.queueErr != nil {
		return f.queueErr
	}
	f.update(false, func() {
		entry := domain.Track{URI: uri, Name: uri, QueueSource: domain.QueueSourceUser}
		i := 0
		for i < len(f.state.Queue) && f.state.Queue[i].QueueSource == domain.QueueSourceUser {
			i++
		}
		f.state.Queue = slices.Insert(slices.Clone(f.state.Queue), i, entry)
	})
	return nil
}

func (f *fakeEngine) Next(context.Context) error {
	f.record("next")
	f.mu.Lock()
	if len(f.state.Queue) == 0 {
		f.mu.Unlock()
		return nil
	}
	head := f.state.Queue[0]
	f.state.Queue = slices.Clone(f.state.Queue[1:])
	f.mu.Unlock()
	f.start(head.URI)
	return nil
}

func (f *fakeEngine) Activate(context.Context) error {
	f.record("activate")
	f.update(false, func() { f.active = true })
	return nil
}

func (f *fakeEngine) SetShuffle(_ context.Context, enabled bool) error {
	f.record("shuffle")
	f.update(false, func() { f.state.Shuffle = enabled })
	return nil
}

func (f *fakeEngine) SetRepeat(_ context.Context, mode domain.RepeatMode) error {
	f.record("repeat " + string(mode))
	f.update(false, func() { f.state.Repeat = mode })
	return nil
}

func (f *fakeEngine) Observe(observer func(domain.EngineUpdate)) { f.observer = observer }
func (f *fakeEngine) State() domain.PlayerState                  { return f.state }
func (f *fakeEngine) Resume(context.Context) error               { f.record("resume"); return nil }
func (f *fakeEngine) Pause(context.Context) error                { f.record("pause"); return nil }
func (f *fakeEngine) TogglePlay(context.Context) error           { f.record("toggle"); return nil }
func (f *fakeEngine) Prev(context.Context) error                 { f.record("prev"); return nil }
func (f *fakeEngine) Seek(context.Context, int64) error          { f.record("seek"); return nil }
func (f *fakeEngine) SetVolume(context.Context, int) error       { f.record("volume"); return nil }
func (f *fakeEngine) RefreshQueue(context.Context) error         { return nil }
func (f *fakeEngine) Deactivate(context.Context) error           { f.record("deactivate"); return nil }
func (f *fakeEngine) Close() error                               { return nil }

type fakeCatalog struct {
	mu       sync.Mutex
	err      error
	starts   []domain.PlaybackRequest
	startErr []error
	skips    int
	queued   []string
	liked    []domain.Track
	top      []domain.Track
	metadata int
}

func (c *fakeCatalog) GetTracks(_ context.Context, ids []string) ([]domain.Track, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.metadata++
	tracks := make([]domain.Track, len(ids))
	for i, id := range ids {
		tracks[i] = domain.Track{ID: id, URI: trackURIPrefix + id, Name: "Named " + id}
	}
	return tracks, nil
}

func (c *fakeCatalog) GetContextTracks(_ context.Context, _ string, offset, limit int) (domain.TrackPage, error) {
	end := min(offset+limit, len(c.liked))
	return domain.TrackPage{Items: c.liked[min(offset, end):end], Total: len(c.liked), Offset: offset, Limit: limit}, nil
}

func (c *fakeCatalog) GetTopTracks(context.Context, int) ([]domain.Track, error) {
	return slices.Clone(c.top), c.err
}

func (c *fakeCatalog) GetRecentlyPlayed(context.Context, int) ([]domain.Track, error) {
	return nil, c.err
}

func (c *fakeCatalog) GetArtistTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{Items: slices.Clone(c.top)}, c.err
}

func (c *fakeCatalog) GetConnectDevices(context.Context) ([]domain.ConnectDevice, error) {
	return []domain.ConnectDevice{{ID: "phone", Name: "Phone"}, {ID: "own", Name: "SpotyGo"}}, nil
}

func (c *fakeCatalog) StartPlayback(_ context.Context, request domain.PlaybackRequest) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.starts = append(c.starts, request)
	if len(c.startErr) == 0 {
		return nil
	}
	err := c.startErr[0]
	c.startErr = c.startErr[1:]
	return err
}

func (c *fakeCatalog) QueueTrack(_ context.Context, uri string) error {
	c.queued = append(c.queued, uri)
	return c.err
}

func (c *fakeCatalog) SkipNext(context.Context) error                     { c.skips++; return c.err }
func (c *fakeCatalog) SkipPrev(context.Context) error                     { return c.err }
func (c *fakeCatalog) SetVolume(context.Context, int) error               { return c.err }
func (c *fakeCatalog) SetShuffle(context.Context, bool) error             { return c.err }
func (c *fakeCatalog) SetRepeat(context.Context, domain.RepeatMode) error { return c.err }
func (c *fakeCatalog) TransferPlayback(context.Context, string) error     { return c.err }

type discardBus struct{}

func (discardBus) Emit(string, any) {}

func newTestPlayer(t *testing.T, active bool) (*Player, *fakeEngine, *fakeCatalog) {
	t.Helper()
	engine := &fakeEngine{active: active, state: domain.PlayerState{DeviceName: "SpotyGo", Repeat: domain.RepeatOff}}
	catalog := &fakeCatalog{}
	player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, catalog, discardBus{}, &memorySessions{})
	t.Cleanup(player.Close)
	engine.update(false, func() {})
	return player, engine, catalog
}

func playAlbum(engine *fakeEngine) {
	engine.update(false, func() {
		engine.state.ContextURI = "spotify:album:a"
		engine.state.Queue = []domain.Track{
			{URI: "spotify:track:c1", Name: "C1", QueueSource: domain.QueueSourceContext},
			{URI: "spotify:track:c2", Name: "C2", QueueSource: domain.QueueSourceContext},
		}
	})
	engine.start("spotify:track:c0")
}

func nearEnd(engine *fakeEngine) {
	engine.update(false, func() {
		engine.state.PositionMs = 195_000
		engine.state.UpdatedAtMs = time.Now().UnixMilli()
	})
}

func eventually(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestQueueStaysLocalUntilTrackEnds(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx := context.Background()
	playAlbum(engine)

	tracks := makeTracks(3)
	for _, track := range tracks {
		must(t, player.Enqueue(ctx, track))
	}
	if calls := engine.took(); len(calls) != 0 {
		t.Fatalf("queue must stay in the app, got %v", calls)
	}

	queue := player.State().Queue
	want := []string{"spotify:track:t0", "spotify:track:t1", "spotify:track:t2", "spotify:track:c1", "spotify:track:c2"}
	if !slices.Equal(uris(queue), want) {
		t.Fatalf("unexpected order: %v", uris(queue))
	}

	player.Dequeue(queue[1].QueueID)
	nearEnd(engine)
	eventually(t, "handoff", func() bool { return len(player.State().Queue) > 0 && player.State().Queue[0].QueueID == "" })
	eventually(t, "queue command", func() bool { return slices.Contains(engine.took(), "queue spotify:track:t0") })

	want = []string{"spotify:track:t0", "spotify:track:t2", "spotify:track:c1", "spotify:track:c2"}
	if got := uris(player.State().Queue); !slices.Equal(got, want) {
		t.Fatalf("handed track must not be duplicated: %v", got)
	}

	must(t, engine.Next(ctx))
	if got := uris(player.State().Queue); !slices.Equal(got, want[1:]) {
		t.Fatalf("unexpected queue after advance: %v", got)
	}

	player.ClearQueue()
	if got := uris(player.State().Queue); !slices.Equal(got, want[2:]) {
		t.Fatalf("clear must keep the context: %v", got)
	}
	if player.State().ContextURI != "spotify:album:a" {
		t.Fatalf("context is lost: %s", player.State().ContextURI)
	}
}

func TestFailedHandoffReturnsTrackToQueue(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	playAlbum(engine)
	engine.queueErr = errors.New("offline")
	must(t, player.Enqueue(context.Background(), makeTracks(1)[0]))

	if err := player.Next(context.Background()); err == nil {
		t.Fatal("expected handoff error")
	}
	if queue := player.State().Queue; len(queue) != 3 || queue[0].QueueID == "" {
		t.Fatalf("track must return to the queue: %+v", queue)
	}
}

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

func TestMissingNamesAreLoadedOnce(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	push := func() {
		engine.update(false, func() {
			engine.state.Queue = []domain.Track{{ID: "n1", URI: "spotify:track:n1", QueueSource: domain.QueueSourceContext}}
		})
	}
	push()
	eventually(t, "metadata", func() bool { return player.State().Queue[0].Name == "Named n1" })
	push()
	catalog.mu.Lock()
	defer catalog.mu.Unlock()
	if catalog.metadata != 1 || player.State().Queue[0].QueueSource != domain.QueueSourceContext {
		t.Fatalf("unexpected metadata requests: %d", catalog.metadata)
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

func TestPausedJamContextOfInactiveDeviceIsHidden(t *testing.T) {
	player, engine, _ := newTestPlayer(t, false)
	engine.update(false, func() { engine.state.IsJam = true; engine.state.Status = domain.StatusPaused })
	if player.State().IsJam {
		t.Fatal("remembered jam context must not look like a live jam")
	}
	engine.update(false, func() { engine.state.Status = domain.StatusPlaying })
	if !player.State().IsJam {
		t.Fatal("jam playing elsewhere must be visible")
	}
}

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
