package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"spotygo/internal/domain"
)

type fakePlayerEngine struct {
	mu            sync.Mutex
	state         domain.PlayerState
	active        bool
	playErr       error
	volErr        error
	shuffleErr    error
	repeatErr     error
	nextErr       error
	prevErr       error
	playCalls     int
	pauseCalls    int
	nextCalls     int
	activateCalls int
	deactCalls    int
	refreshCalls  int
	volumes       []int
}

func (f *fakePlayerEngine) Play(ctx context.Context, uri, contextURI string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.playCalls++
	return f.playErr
}
func (f *fakePlayerEngine) Resume(context.Context) error { return nil }
func (f *fakePlayerEngine) Pause(context.Context) error {
	f.mu.Lock()
	f.pauseCalls++
	f.mu.Unlock()
	return nil
}
func (f *fakePlayerEngine) TogglePlay(context.Context) error { return nil }
func (f *fakePlayerEngine) Next(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextCalls++
	return f.nextErr
}
func (f *fakePlayerEngine) Prev(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prevErr
}
func (f *fakePlayerEngine) Seek(context.Context, int64) error { return nil }
func (f *fakePlayerEngine) SetVolume(ctx context.Context, v int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.volumes = append(f.volumes, v)
	return f.volErr
}
func (f *fakePlayerEngine) SetShuffle(context.Context, bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.shuffleErr
}
func (f *fakePlayerEngine) SetRepeat(context.Context, domain.RepeatMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.repeatErr
}
func (f *fakePlayerEngine) AddToQueue(context.Context, string) error { return nil }
func (f *fakePlayerEngine) State() domain.PlayerState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}
func (f *fakePlayerEngine) Close() error { return nil }
func (f *fakePlayerEngine) IsActive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}
func (f *fakePlayerEngine) Activate(context.Context) error {
	f.mu.Lock()
	f.activateCalls++
	f.mu.Unlock()
	return nil
}
func (f *fakePlayerEngine) Deactivate(context.Context) error {
	f.mu.Lock()
	f.deactCalls++
	f.active = false
	f.state.IsJam = false
	f.mu.Unlock()
	return nil
}
func (f *fakePlayerEngine) RefreshQueue(context.Context) error {
	f.mu.Lock()
	f.refreshCalls++
	f.mu.Unlock()
	return nil
}

type fakeLibraryProvider struct {
	mu           sync.Mutex
	startErrs    []error
	lastContext  string
	lastURIs     []string
	lastOffset   string
	lastPos      int64
	volCalls     int
	shuffleCalls int
	repeatCalls  int
	nextCalls    int
	prevCalls    int
	queueResp    []domain.Track
	endJamErr    error
}

func (l *fakeLibraryProvider) GetPlaylists(context.Context, int, int) ([]domain.Playlist, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) GetPlaylistTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetLikedTracks(context.Context, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetLibraryAlbums(context.Context, int, int) ([]domain.Album, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) GetLibraryArtists(context.Context, int, int) ([]domain.Artist, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) GetAlbumTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetArtist(context.Context, string) (domain.Artist, error) {
	return domain.Artist{}, nil
}
func (l *fakeLibraryProvider) GetArtistAlbums(context.Context, string, int) ([]domain.Album, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) GetArtistTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetRecentlyPlayed(context.Context, int) ([]domain.Track, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) GetPlayerQueue(context.Context) ([]domain.Track, error) {
	return l.queueResp, nil
}
func (l *fakeLibraryProvider) GetContextTracks(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetTrackRadio(context.Context, string, int, int) (domain.TrackPage, error) {
	return domain.TrackPage{}, nil
}
func (l *fakeLibraryProvider) GetLikedStates(context.Context, []string) (map[string]bool, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) SetLiked(context.Context, string, bool) error            { return nil }
func (l *fakeLibraryProvider) AddTrackToPlaylist(context.Context, string, string) error { return nil }
func (l *fakeLibraryProvider) RemoveTrackFromPlaylist(context.Context, string, string) error {
	return nil
}
func (l *fakeLibraryProvider) GetConnectDevices(context.Context) ([]domain.ConnectDevice, error) {
	return nil, nil
}
func (l *fakeLibraryProvider) TransferPlayback(context.Context, string) error { return nil }
func (l *fakeLibraryProvider) StartPlayback(ctx context.Context, contextURI string, uris []string, offsetURI string, positionMs int64, preferredDevice string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lastContext = contextURI
	l.lastURIs = append([]string(nil), uris...)
	l.lastOffset = offsetURI
	l.lastPos = positionMs
	if len(l.startErrs) > 0 {
		err := l.startErrs[0]
		l.startErrs = l.startErrs[1:]
		return err
	}
	return nil
}
func (l *fakeLibraryProvider) SkipNext(context.Context) error {
	l.mu.Lock()
	l.nextCalls++
	l.mu.Unlock()
	return nil
}
func (l *fakeLibraryProvider) SkipPrev(context.Context) error {
	l.mu.Lock()
	l.prevCalls++
	l.mu.Unlock()
	return nil
}
func (l *fakeLibraryProvider) SetVolume(context.Context, int) error {
	l.mu.Lock()
	l.volCalls++
	l.mu.Unlock()
	return nil
}
func (l *fakeLibraryProvider) SetShuffle(context.Context, bool) error {
	l.mu.Lock()
	l.shuffleCalls++
	l.mu.Unlock()
	return nil
}
func (l *fakeLibraryProvider) SetRepeat(context.Context, domain.RepeatMode) error {
	l.mu.Lock()
	l.repeatCalls++
	l.mu.Unlock()
	return nil
}
func (l *fakeLibraryProvider) GetJamInfo(context.Context) (domain.JamInfo, error) {
	return domain.JamInfo{}, nil
}
func (l *fakeLibraryProvider) SetJamControl(context.Context, bool) error { return nil }
func (l *fakeLibraryProvider) EndOrLeaveJam(context.Context) error       { return l.endJamErr }
func (l *fakeLibraryProvider) Search(context.Context, string, int) (domain.SearchResult, error) {
	return domain.SearchResult{}, nil
}

func TestPlayerServicePlayRoutingAndWindowing(t *testing.T) {
	eng := &fakePlayerEngine{active: false, state: domain.PlayerState{DeviceName: "SpotyGo"}}
	lib := &fakeLibraryProvider{startErrs: []error{errors.New("no active device"), nil}}
	svc := NewPlayerService(eng, lib)

	if err := svc.Play(context.Background(), "spotify:track:t1", "spotify:playlist:pl1"); err != nil {
		t.Fatal(err)
	}
	if eng.activateCalls != 1 || lib.lastContext != "spotify:playlist:pl1" || lib.lastOffset != "spotify:track:t1" {
		t.Fatalf("expected activation retry on context play: act=%d ctx=%q off=%q", eng.activateCalls, lib.lastContext, lib.lastOffset)
	}

	eng.active = true
	lib.startErrs = []error{errors.New("api down")}
	if err := svc.Play(context.Background(), "spotify:track:t1", "spotify:album:a1"); err != nil {
		t.Fatal(err)
	}
	if eng.playCalls != 1 {
		t.Fatalf("expected fallback to engine.Play, got %d", eng.playCalls)
	}

	uris := make([]string, 0, 80)
	uris = append(uris, "spotify:track:t20", "spotify:track:t20")
	for i := 0; i < 70; i++ {
		uris = append(uris, fmt.Sprintf("spotify:track:t%d", i))
	}
	lib.startErrs = nil
	if err := svc.PlayTracksAt(context.Background(), uris, "spotify:track:t20", 12345); err != nil {
		t.Fatal(err)
	}
	if len(lib.lastURIs) != 50 || lib.lastOffset != "spotify:track:t20" || lib.lastPos != 12345 {
		t.Fatalf("unexpected window: len=%d offset=%q pos=%d", len(lib.lastURIs), lib.lastOffset, lib.lastPos)
	}
	seen := make(map[string]struct{}, len(lib.lastURIs))
	for _, u := range lib.lastURIs {
		if _, dup := seen[u]; dup {
			t.Fatalf("duplicate uri in PlayTracksAt window: %s", u)
		}
		seen[u] = struct{}{}
	}
}

func TestPlayerServiceControlFallbacksAndShuffleRefresh(t *testing.T) {
	eng := &fakePlayerEngine{active: false}
	lib := &fakeLibraryProvider{endJamErr: errors.New("403")}
	svc := NewPlayerService(eng, lib)
	ctx := context.Background()

	if err := svc.SetVolume(ctx, 40); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetShuffle(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRepeat(ctx, domain.RepeatContext); err != nil {
		t.Fatal(err)
	}
	if err := svc.Next(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.Prev(ctx); err != nil {
		t.Fatal(err)
	}
	if lib.volCalls != 1 || lib.shuffleCalls != 1 || lib.repeatCalls != 1 || lib.nextCalls != 1 || lib.prevCalls != 1 {
		t.Fatalf("expected all inactive Web API fallbacks, got vol=%d shuf=%d rep=%d next=%d prev=%d", lib.volCalls, lib.shuffleCalls, lib.repeatCalls, lib.nextCalls, lib.prevCalls)
	}
	if eng.refreshCalls != 1 {
		t.Fatalf("expected SetShuffle to trigger RefreshQueue, got %d", eng.refreshCalls)
	}

	if err := svc.EndOrLeaveJam(ctx); err != nil {
		t.Fatal(err)
	}
	if eng.deactCalls != 1 {
		t.Fatalf("expected EndOrLeaveJam fallback to Deactivate, got %d", eng.deactCalls)
	}
}

func TestPlayerServiceGetQueuePrefersDecoratedSoloist(t *testing.T) {
	eng := &fakePlayerEngine{
		state: domain.PlayerState{
			Queue: []domain.Track{{ID: "s1", URI: "spotify:track:s1", Name: "Soloist", QueueSource: "queue"}},
		},
	}
	lib := &fakeLibraryProvider{
		queueResp: []domain.Track{{ID: "w1", URI: "spotify:track:w1", Name: "Web"}},
	}
	svc := NewPlayerService(eng, lib)

	q, err := svc.GetQueue(context.Background())
	if err != nil || len(q) != 1 || q[0].ID != "s1" || q[0].QueueSource != "queue" {
		t.Fatalf("expected soloist queue, got err=%v q=%+v", err, q)
	}
}

func TestPlayerServiceClearUserQueue(t *testing.T) {
	eng := &fakePlayerEngine{
		active: true,
		state: domain.PlayerState{
			IsJam: true,
			Queue: []domain.Track{{URI: "spotify:track:q1", QueueSource: "queue"}},
		},
	}
	lib := &fakeLibraryProvider{}
	svc := NewPlayerService(eng, lib)
	if err := svc.ClearUserQueue(context.Background()); err != nil || eng.nextCalls != 0 {
		t.Fatalf("jam must no-op clear queue: err=%v next=%d", err, eng.nextCalls)
	}

	eng.state = domain.PlayerState{
		IsJam:      false,
		Volume:     77,
		Status:     domain.StatusPaused,
		ContextURI: "spotify:playlist:pl1",
		Track:      &domain.Track{URI: "spotify:track:cur"},
		PositionMs: 5000,
		Queue: []domain.Track{
			{URI: "spotify:track:q1", QueueSource: "queue"},
			{URI: "spotify:track:q2", QueueSource: "queue"},
			{URI: "spotify:track:c1", QueueSource: "context"},
		},
	}
	if err := svc.ClearUserQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if eng.nextCalls != 2 || eng.pauseCalls != 1 || lib.lastContext != "spotify:playlist:pl1" || lib.lastPos != 5000 {
		t.Fatalf("unexpected clear drain: next=%d pause=%d ctx=%q pos=%d", eng.nextCalls, eng.pauseCalls, lib.lastContext, lib.lastPos)
	}
	eng.mu.Lock()
	vols := append([]int(nil), eng.volumes...)
	eng.mu.Unlock()
	if len(vols) < 2 || vols[0] != 0 || vols[len(vols)-1] != 77 {
		t.Fatalf("expected mute and volume restore to 77, got %v", vols)
	}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	eng.volumes = nil
	eng.nextCalls = 0
	if err := svc.ClearUserQueue(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	eng.mu.Lock()
	vols = append([]int(nil), eng.volumes...)
	eng.mu.Unlock()
	if len(vols) < 2 || vols[len(vols)-1] != 77 {
		t.Fatalf("expected volume restored even on canceled ctx, got %v", vols)
	}
}
