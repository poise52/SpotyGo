package playback

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type hangingCatalog struct {
	fakeCatalog
	started chan struct{}
}

func (c *hangingCatalog) StartPlayback(ctx context.Context, _ domain.PlaybackRequest) error {
	c.started <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

func TestStopInterruptsHangingCommands(t *testing.T) {
	engine := &fakeEngine{active: true, state: domain.PlayerState{DeviceName: "SpotyGo", Repeat: domain.RepeatOff}}
	catalog := &hangingCatalog{started: make(chan struct{}, 3)}
	player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, catalog, discardBus{}, &memorySessions{})
	t.Cleanup(player.Close)
	engine.start("spotify:track:a")

	results := make(chan error, 3)
	for range cap(results) {
		go func() { results <- player.PlayContext(context.Background(), "spotify:playlist:p", "spotify:track:b") }()
	}
	<-catalog.started
	time.Sleep(20 * time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	must(t, player.Stop(ctx))
	for range cap(results) {
		select {
		case err := <-results:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("a command outlived the session: %v", err)
			}
		case <-ctx.Done():
			t.Fatal("a command still hangs after the stop")
		}
	}
	if len(catalog.started) != 0 {
		t.Fatal("a waiting command was sent after the stop")
	}
	if state := player.State(); state.Status != domain.StatusStopped || state.Track != nil {
		t.Fatalf("music of the closed session is still there: %+v", state)
	}

	must(t, player.PlayTrack(t.Context(), "spotify:track:c"))
	if track := player.State().Track; track == nil || track.URI != "spotify:track:c" {
		t.Fatalf("the player does not work after signing in again: %+v", track)
	}
}

func TestVanishedDeviceReturnsMusicHere(t *testing.T) {
	plays := map[string]func(context.Context, *Player) error{
		"track":   func(ctx context.Context, p *Player) error { return p.PlayTrack(ctx, "spotify:track:t0") },
		"context": func(ctx context.Context, p *Player) error { return p.PlayContext(ctx, "spotify:album:a", "") },
		"tracks":  func(ctx context.Context, p *Player) error { return p.PlayTracks(ctx, makeTracks(3), "", "") },
		"wave":    func(ctx context.Context, p *Player) error { return p.PlayWave(ctx) },
	}
	for name, play := range plays {
		t.Run(name, func(t *testing.T) {
			player, engine, catalog := newTestPlayer(t, false)
			catalog.top = makeTracks(3)
			must(t, player.Transfer(t.Context(), "phone"))
			catalog.startErr = []error{domain.ErrDeviceNotFound}
			must(t, play(t.Context(), player))
			engine.took()

			must(t, play(t.Context(), player))
			if len(catalog.starts) != 1 {
				t.Fatalf("the vanished phone was asked %d times", len(catalog.starts))
			}
			if state := engine.State(); state.Track == nil && state.ContextURI != "spotify:album:a" {
				t.Fatalf("nothing plays here: %+v", state)
			}
		})
	}
}

func TestBusyDeviceKeepsMusicThere(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, false)
	must(t, player.Transfer(t.Context(), "phone"))
	catalog.startErr = []error{domain.ErrNetwork}
	if err := player.PlayTrack(t.Context(), "spotify:track:a"); !errors.Is(err, domain.ErrNetwork) {
		t.Fatalf("expected the network error, got %v", err)
	}
	must(t, player.PlayTrack(t.Context(), "spotify:track:a"))
	if calls := engine.took(); len(calls) != 0 || len(catalog.starts) != 2 {
		t.Fatalf("one failure moved the music here: %v", calls)
	}
}
