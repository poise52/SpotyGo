package playback

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
)

const autoplayPrefix = "spotify:track:auto"

type fakeEngine struct {
	mu        sync.Mutex
	state     domain.PlayerState
	active    bool
	calls     []string
	queueErr  error
	playErr   error
	liveJam   bool
	offline   bool
	holdStart bool
	observer  func(domain.EngineUpdate)

	lag         time.Duration
	applying    sync.Mutex
	pending     []func()
	started     int
	recommends  bool
	recommended int
}

func (f *fakeEngine) perform(effect func()) {
	if f.lag == 0 {
		effect()
		return
	}
	f.mu.Lock()
	f.pending = append(f.pending, effect)
	f.mu.Unlock()
	time.AfterFunc(f.lag, func() {
		f.applying.Lock()
		defer f.applying.Unlock()
		f.mu.Lock()
		next := f.pending[0]
		f.pending = f.pending[1:]
		f.mu.Unlock()
		next()
	})
}

func (f *fakeEngine) recommendLocked() {
	if !f.recommends {
		return
	}
	queue := slices.Clone(f.state.Queue)
	for len(queue) < 3 || queue[len(queue)-3].QueueSource != domain.QueueSourceAutoplay {
		f.recommended++
		uri := autoplayPrefix + fmt.Sprint(f.recommended)
		queue = append(queue, domain.Track{URI: uri, Name: uri, QueueSource: domain.QueueSourceAutoplay})
	}
	f.state.Queue = queue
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
		f.started++
		f.recommendLocked()
		f.state.Track = &domain.Track{URI: uri, ID: strings.TrimPrefix(uri, trackURIPrefix), Name: uri}
		f.state.Status = domain.StatusPlaying
		f.state.DurationMs = 200_000
		f.state.PositionMs = 0
		f.state.UpdatedAtMs = time.Now().UnixMilli()
	})
}

func (f *fakeEngine) Play(_ context.Context, uri, _ string) error {
	f.record("play " + uri)
	if f.playErr != nil {
		return f.playErr
	}
	f.perform(func() { f.play(uri) })
	return nil
}

func (f *fakeEngine) play(uri string) {
	if !strings.HasPrefix(uri, trackURIPrefix) && !f.liveJam {
		f.update(false, func() { f.state.IsJam = false; f.state.ContextURI = uri })
	}
	if strings.HasPrefix(uri, trackURIPrefix) {
		f.mu.Lock()
		held := f.holdStart
		f.mu.Unlock()
		if held {
			return
		}
		f.update(false, func() {
			f.state.ContextURI = uri
			f.state.Queue = slices.DeleteFunc(slices.Clone(f.state.Queue), func(track domain.Track) bool {
				return track.QueueSource != domain.QueueSourceUser
			})
		})
		f.start(uri)
	}
}

func (f *fakeEngine) AddToQueue(_ context.Context, uri string) error {
	f.record("queue " + uri)
	if f.queueErr != nil {
		return f.queueErr
	}
	f.perform(func() { f.enqueue(uri) })
	return nil
}

func (f *fakeEngine) enqueue(uris ...string) {
	f.update(false, func() {
		position := countQueued(f.state.Queue)
		added := make([]domain.Track, len(uris))
		for i, uri := range uris {
			added[i] = domain.Track{URI: uri, Name: uri, QueueSource: domain.QueueSourceUser}
		}
		f.state.Queue = slices.Insert(slices.Clone(f.state.Queue), position, added...)
	})
}

func (f *fakeEngine) Next(context.Context) error {
	f.record("next")
	f.perform(func() { f.startQueued() })
	return nil
}

func (f *fakeEngine) startQueued() bool {
	f.mu.Lock()
	if len(f.state.Queue) == 0 {
		f.mu.Unlock()
		return false
	}
	head := f.state.Queue[0]
	f.state.Queue = slices.Clone(f.state.Queue[1:])
	f.mu.Unlock()
	f.start(head.URI)
	return true
}

func (f *fakeEngine) finishTrack() {
	if !f.startQueued() {
		f.update(false, func() { f.state.Status = domain.StatusPaused })
	}
}

func (f *fakeEngine) startCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started
}

func (f *fakeEngine) Activate(context.Context) error {
	f.record("activate")
	f.perform(func() { f.update(false, func() { f.active = true }) })
	return nil
}

func (f *fakeEngine) SetShuffle(_ context.Context, enabled bool) error {
	f.record("shuffle")
	f.perform(func() { f.update(false, func() { f.state.Shuffle = enabled }) })
	return nil
}

func (f *fakeEngine) SetRepeat(_ context.Context, mode domain.RepeatMode) error {
	f.record("repeat " + string(mode))
	f.perform(func() { f.update(false, func() { f.state.Repeat = mode }) })
	return nil
}

func (f *fakeEngine) State() domain.PlayerState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *fakeEngine) Deactivate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.record("deactivate")
	f.update(false, func() {
		f.active = false
		f.state = domain.PlayerState{Status: domain.StatusStopped, Repeat: domain.RepeatOff, DeviceName: f.state.DeviceName}
	})
	return nil
}

func (f *fakeEngine) Observe(observer func(domain.EngineUpdate)) { f.observer = observer }
func (f *fakeEngine) Resume(context.Context) error               { f.record("resume"); return nil }
func (f *fakeEngine) Pause(context.Context) error                { f.record("pause"); return nil }
func (f *fakeEngine) TogglePlay(context.Context) error           { f.record("toggle"); return nil }
func (f *fakeEngine) Prev(context.Context) error                 { f.record("prev"); return nil }
func (f *fakeEngine) Seek(context.Context, int64) error          { f.record("seek"); return nil }
func (f *fakeEngine) SetVolume(context.Context, int) error       { f.record("volume"); return nil }
func (f *fakeEngine) RefreshQueue(context.Context) error         { return nil }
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
	if _, err := c.topTracks(); err != nil {
		return domain.TrackPage{}, err
	}
	end := min(offset+limit, len(c.liked))
	return domain.TrackPage{Items: c.liked[min(offset, end):end], Total: len(c.liked), Offset: offset, Limit: limit}, nil
}

func (c *fakeCatalog) setErr(err error) {
	c.mu.Lock()
	c.err = err
	c.mu.Unlock()
}

func (c *fakeCatalog) topTracks() ([]domain.Track, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	return slices.Clone(c.top), nil
}

func (c *fakeCatalog) GetTopTracks(context.Context, int) ([]domain.Track, error) {
	return c.topTracks()
}

func (c *fakeCatalog) GetRecentlyPlayed(context.Context, int) ([]domain.Track, error) {
	_, err := c.topTracks()
	return nil, err
}

func (c *fakeCatalog) GetArtistTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	tracks, err := c.topTracks()
	return domain.TrackPage{Items: tracks}, err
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

func nearEnd(engine *fakeEngine) { moveTo(engine, 195_000) }

func moveTo(engine *fakeEngine, positionMs int64) {
	engine.update(false, func() {
		engine.state.PositionMs = positionMs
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

func firstURI(tracks []domain.Track) string {
	if len(tracks) == 0 {
		return ""
	}
	return tracks[0].URI
}

func makeTracks(count int) []domain.Track {
	tracks := make([]domain.Track, count)
	for i := range tracks {
		tracks[i] = domain.Track{
			ID:   fmt.Sprintf("t%d", i),
			URI:  fmt.Sprintf("spotify:track:t%d", i),
			Name: fmt.Sprintf("Track %d", i),
		}
	}
	return tracks
}
