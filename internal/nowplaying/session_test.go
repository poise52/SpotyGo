package nowplaying

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type fakeControls struct{ calls chan string }

func (f *fakeControls) TogglePlay(context.Context) error { f.calls <- "toggle"; return nil }
func (f *fakeControls) Next(context.Context) error       { f.calls <- "next"; return nil }
func (f *fakeControls) Prev(context.Context) error       { f.calls <- "prev"; return nil }
func (f *fakeControls) Seek(_ context.Context, positionMs int64) error {
	f.calls <- "seek " + (time.Duration(positionMs) * time.Millisecond).String()
	return nil
}

type shownItem struct {
	item  item
	cover string
}

type fakeDisplay struct {
	err       error
	coverless bool
	commands  commands
	shown     chan shownItem
}

func (f *fakeDisplay) attach(commands commands) error {
	f.commands = commands
	return f.err
}

func (f *fakeDisplay) wantsCover() bool { return !f.coverless }

func (f *fakeDisplay) show(item item, cover []byte) error {
	f.shown <- shownItem{item, string(cover)}
	return nil
}

func newTestSession(displayErr error) (*Session, *fakeDisplay, *fakeControls) {
	controls := &fakeControls{calls: make(chan string, 8)}
	display := &fakeDisplay{err: displayErr, shown: make(chan shownItem, 8)}
	session := NewSession(slog.New(slog.NewTextHandler(io.Discard, nil)), controls, func(fn func()) { fn() })
	session.display = display
	session.fetch = func(_ context.Context, url string) ([]byte, error) { return []byte("image of " + url), nil }
	return session, display, controls
}

func playing(name string, position time.Duration) domain.PlayerState {
	return domain.PlayerState{
		Status: domain.StatusPlaying,
		Track: &domain.Track{
			Name:    name,
			Artists: []domain.Artist{{Name: "A"}, {Name: "B"}},
			Album:   domain.Album{Name: "Album", ImageURL: "cover-" + name},
		},
		DurationMs:  200_000,
		PositionMs:  position.Milliseconds(),
		UpdatedAtMs: time.Now().UnixMilli(),
	}
}

func receive[T any](t *testing.T, from chan T) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func expectSilence[T any](t *testing.T, from chan T) {
	t.Helper()
	select {
	case value := <-from:
		t.Fatalf("unexpected %v", value)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSessionShowsTrackThenCover(t *testing.T) {
	session, display, _ := newTestSession(nil)
	session.Publish(playing("one", 0))
	expectSilence(t, display.shown)

	session.Start()
	first := receive(t, display.shown)
	if first.item.title != "one" || first.item.artist != "A, B" || first.item.duration != 200*time.Second || first.cover != "" {
		t.Fatalf("unexpected item: %+v", first)
	}
	if second := receive(t, display.shown); second.cover != "image of cover-one" {
		t.Fatalf("cover is missing: %+v", second)
	}
}

func TestSessionShowsOnlyRealChanges(t *testing.T) {
	session, display, _ := newTestSession(nil)
	session.fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	session.Publish(playing("one", 0))
	session.Start()
	receive(t, display.shown)

	session.Publish(playing("one", 200*time.Millisecond))
	expectSilence(t, display.shown)

	session.Publish(playing("one", 90*time.Second))
	if seeked := receive(t, display.shown); seeked.item.position < 90*time.Second {
		t.Fatalf("seek was lost: %+v", seeked)
	}

	paused := playing("one", 90*time.Second)
	paused.Status = domain.StatusPaused
	session.Publish(paused)
	if shown := receive(t, display.shown); shown.item.playing() {
		t.Fatalf("pause was lost: %+v", shown)
	}

	session.Publish(domain.PlayerState{Status: domain.StatusStopped})
	if shown := receive(t, display.shown); shown.item.status != domain.StatusStopped || shown.item.title != "" {
		t.Fatalf("stopped player still shows a track: %+v", shown)
	}
}

func TestSessionRunsMediaKeys(t *testing.T) {
	session, display, controls := newTestSession(nil)
	session.Publish(playing("one", 0))
	session.Start()

	display.commands.play()
	expectSilence(t, controls.calls)

	for _, test := range []struct {
		press func()
		want  string
	}{
		{display.commands.pause, "toggle"},
		{display.commands.toggle, "toggle"},
		{display.commands.next, "next"},
		{display.commands.previous, "prev"},
		{func() { display.commands.seek(30 * time.Second) }, "seek 30s"},
	} {
		test.press()
		if got := receive(t, controls.calls); got != test.want {
			t.Fatalf("got %q, want %q", got, test.want)
		}
	}

	paused := playing("one", 0)
	paused.Status = domain.StatusPaused
	session.Publish(paused)
	display.commands.pause()
	expectSilence(t, controls.calls)
	display.commands.play()
	if got := receive(t, controls.calls); got != "toggle" {
		t.Fatalf("play did not resume: %q", got)
	}
}

func TestSessionStaysQuietWithoutSystemSupport(t *testing.T) {
	session, display, _ := newTestSession(errors.ErrUnsupported)
	session.Start()
	session.Publish(playing("one", 0))
	expectSilence(t, display.shown)
}

func TestSessionLoadsNoCoverForNobody(t *testing.T) {
	session, display, _ := newTestSession(nil)
	display.coverless = true
	session.fetch = func(context.Context, string) ([]byte, error) {
		t.Error("an unused cover was loaded")
		return nil, nil
	}
	session.Publish(playing("one", 0))
	session.Start()
	receive(t, display.shown)
	expectSilence(t, display.shown)
}

func TestPositionStopsAtTheEnd(t *testing.T) {
	now := time.Now()
	last := item{status: domain.StatusPlaying, duration: 10 * time.Second, position: 9 * time.Second, takenAt: now}
	if got := last.positionAt(now.Add(time.Minute)); got != 10*time.Second {
		t.Fatalf("position is %v", got)
	}
	last.duration = 0
	if got := last.positionAt(now.Add(time.Minute)); got != 69*time.Second {
		t.Fatalf("position of a track without a known length is %v", got)
	}
}

func TestSessionRetriesCover(t *testing.T) {
	session, display, _ := newTestSession(nil)
	attempts := 0
	session.fetch = func(context.Context, string) ([]byte, error) {
		if attempts++; attempts < coverAttempts {
			return nil, context.DeadlineExceeded
		}
		return []byte("late cover"), nil
	}
	session.Publish(playing("one", 0))
	session.Start()
	receive(t, display.shown)
	if shown := receive(t, display.shown); shown.cover != "late cover" {
		t.Fatalf("cover was not retried: %+v", shown)
	}
}
