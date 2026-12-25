package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type memoryLibrary struct {
	mu    sync.Mutex
	items map[string][]byte
}

func newMemoryLibrary() *memoryLibrary {
	return &memoryLibrary{items: make(map[string][]byte)}
}

func (m *memoryLibrary) Load(name string, out any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.items[name]
	if !ok {
		return os.ErrNotExist
	}
	return json.Unmarshal(data, out)
}

func (m *memoryLibrary) Save(name string, value any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := json.Marshal(value)
	m.items[name] = data
	return err
}

func (m *memoryLibrary) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.items)
	return nil
}

func TestSavedLibraryIsShownWhenSpotifyRefuses(t *testing.T) {
	library := newMemoryLibrary()
	online := newFakeClient(func(*http.Request) (*http.Response, error) {
		return reply(http.StatusOK, `{"items":[{"album":{"id":"a1","uri":"spotify:album:a1","name":"First"}}]}`, ""), nil
	})
	online.store = library
	if albums, err := online.GetLibraryAlbums(t.Context(), 0, 50); err != nil || len(albums) != 1 {
		t.Fatalf("got %v, %v", albums, err)
	}

	refused := newFakeClient(func(*http.Request) (*http.Response, error) {
		return reply(http.StatusTooManyRequests, `{"error":{"reason":"QUOTA_EXCEEDED"}}`, "3600"), nil
	})
	refused.store = library
	albums, err := refused.GetLibraryAlbums(t.Context(), 0, 50)
	if err != nil || len(albums) != 1 || albums[0].Name != "First" {
		t.Fatalf("want the saved albums, got %v, %v", albums, err)
	}
	if _, err := refused.GetLibraryArtists(t.Context(), 0, 50); !isHTTPStatus(err, http.StatusTooManyRequests) {
		t.Fatalf("want the error when nothing was saved, got %v", err)
	}

	refused.auth = &fakeAuth{token: "test-token", status: domain.AuthStatus{Authenticated: true, Username: "other"}}
	if albums, err := refused.GetLibraryAlbums(t.Context(), 0, 50); err == nil {
		t.Fatalf("albums of another account leaked: %v", albums)
	}
}

type slowLibrary struct {
	*memoryLibrary
	saving func()
}

func (s *slowLibrary) Save(name string, value any) error {
	s.saving()
	return s.memoryLibrary.Save(name, value)
}

func TestLogoutDuringSaveLeavesNothing(t *testing.T) {
	auth := NewAuthClient(slog.New(slog.DiscardHandler), &memoryStore{}, nil)
	library, signedOut := newMemoryLibrary(), make(chan error, 1)
	c := NewClient(slog.New(slog.DiscardHandler), auth, &slowLibrary{memoryLibrary: library, saving: func() {
		go func() { signedOut <- auth.Logout(context.Background()) }()
		for auth.AuthStatus().Authenticated {
			time.Sleep(time.Millisecond)
		}
	}})
	c.httpClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return reply(http.StatusOK, `{"items":[{"id":"private","uri":"spotify:playlist:private","name":"Private"}]}`, ""), nil
	})}
	auth.Observe(func(status domain.AuthStatus) {
		if status.Authenticated {
			return
		}
		if err := c.ForgetLibrary(); err != nil {
			t.Error(err)
		}
	})
	token := expiredToken()
	token.ExpiresAt = time.Now().Add(time.Hour).Unix()
	auth.openSession(token)

	if _, err := c.GetPlaylists(t.Context(), 0, 50); err != nil {
		t.Fatal(err)
	}
	if err := <-signedOut; err != nil || len(library.items) != 0 {
		t.Fatalf("%d saved lists outlived the session: %v", len(library.items), err)
	}
}
