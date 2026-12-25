package nowplaying

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"spotygo/internal/domain"
)

const (
	commandTimeout   = 15 * time.Second
	coverTimeout     = 5 * time.Second
	coverAttempts    = 3
	coverLimit       = 4 << 20
	positionAccuracy = time.Second
)

type Controls interface {
	TogglePlay(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMs int64) error
}

type display interface {
	wantsCover() bool
	attach(commands commands) error
	show(item item, cover []byte) error
}

type commands struct {
	play, pause, toggle, next, previous func()
	seek                                func(position time.Duration)
}

type Session struct {
	log      *slog.Logger
	controls Controls
	onMain   func(func())
	display  display
	fetch    func(ctx context.Context, url string) ([]byte, error)

	mu       sync.Mutex
	attached bool
	latest   item
	shown    item
	coverURL string
	cover    []byte
}

func NewSession(log *slog.Logger, controls Controls, onMain func(func())) *Session {
	return &Session{
		log:      log,
		controls: controls,
		onMain:   onMain,
		display:  newDisplay(),
		fetch:    fetchCover,
		latest:   item{status: domain.StatusStopped},
	}
}

func (s *Session) Start() {
	s.onMain(func() {
		err := s.display.attach(commands{
			play:     func() { s.toggleUnless(true) },
			pause:    func() { s.toggleUnless(false) },
			toggle:   func() { s.run("toggle", s.controls.TogglePlay) },
			next:     func() { s.run("next", s.controls.Next) },
			previous: func() { s.run("previous", s.controls.Prev) },
			seek: func(position time.Duration) {
				s.run("seek", func(ctx context.Context) error { return s.controls.Seek(ctx, position.Milliseconds()) })
			},
		})
		if errors.Is(err, errors.ErrUnsupported) {
			return
		}
		if err != nil {
			s.log.Warn("media keys unavailable", "error", err)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.attached = true
		s.presentLocked()
	})
}

func (s *Session) Publish(state domain.PlayerState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latest = newItem(state, time.Now())
	if s.attached && !s.latest.continues(s.shown) {
		s.presentLocked()
	}
}

func (s *Session) presentLocked() {
	s.shown = s.latest
	if s.coverURL != s.shown.coverURL {
		s.coverURL, s.cover = s.shown.coverURL, nil
		if s.coverURL != "" && s.display.wantsCover() {
			go s.loadCover(s.coverURL)
		}
	}
	current, cover := s.shown, s.cover
	s.onMain(func() {
		if err := s.display.show(current, cover); err != nil {
			s.log.Warn("show now playing failed", "error", err)
		}
	})
}

func (s *Session) loadCover(url string) {
	var err error
	for range coverAttempts {
		var cover []byte
		cover, err = s.fetchInTime(url)

		s.mu.Lock()
		if s.coverURL != url {
			s.mu.Unlock()
			return
		}
		if err == nil {
			s.cover = cover
			s.presentLocked()
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
	s.log.Warn("load now playing cover failed", "error", err)
}

func (s *Session) fetchInTime(url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), coverTimeout)
	defer cancel()
	return s.fetch(ctx, url)
}

func (s *Session) toggleUnless(playing bool) {
	s.mu.Lock()
	current := s.latest.playing()
	s.mu.Unlock()
	if current != playing {
		s.run("toggle", s.controls.TogglePlay)
	}
}

func (s *Session) run(name string, action func(context.Context) error) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		if err := action(ctx); err != nil {
			s.log.Warn("media key failed", "command", name, "error", err)
		}
	}()
}

func fetchCover(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cover returned %s", response.Status)
	}
	return io.ReadAll(io.LimitReader(response.Body, coverLimit))
}

type item struct {
	id, title, artist, album, coverURL string
	status                             domain.PlaybackStatus
	duration, position                 time.Duration
	takenAt                            time.Time
}

func newItem(state domain.PlayerState, now time.Time) item {
	if state.Track == nil {
		return item{status: domain.StatusStopped, takenAt: now}
	}
	artists := make([]string, len(state.Track.Artists))
	for i, artist := range state.Track.Artists {
		artists[i] = artist.Name
	}
	return item{
		id:       state.Track.ID,
		title:    state.Track.Name,
		artist:   strings.Join(artists, ", "),
		album:    state.Track.Album.Name,
		coverURL: state.Track.Album.ImageURL,
		status:   state.Status,
		duration: time.Duration(state.DurationMs) * time.Millisecond,
		position: time.Duration(state.PositionAt(now.UnixMilli())) * time.Millisecond,
		takenAt:  now,
	}
}

func (i item) playing() bool {
	return i.status == domain.StatusPlaying || i.status == domain.StatusLoading
}

func (i item) positionAt(now time.Time) time.Duration {
	if i.status != domain.StatusPlaying {
		return i.position
	}
	position := i.position + now.Sub(i.takenAt)
	if i.duration > 0 {
		return min(position, i.duration)
	}
	return position
}

func (i item) continues(previous item) bool {
	jumped := i.jumpedFrom(previous)
	previous.position, previous.takenAt = i.position, i.takenAt
	return i == previous && !jumped
}

func (i item) jumpedFrom(previous item) bool {
	return i.id != previous.id || (i.position-previous.positionAt(i.takenAt)).Abs() >= positionAccuracy
}
