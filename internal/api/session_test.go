package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
	"spotygo/internal/storage"
)

type memoryStore struct {
	mu      sync.Mutex
	token   storage.OAuthToken
	saveErr error
}

func (s *memoryStore) Load() (storage.OAuthToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token, nil
}

func (s *memoryStore) Save(token storage.OAuthToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.token = token
	return nil
}

func (s *memoryStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = storage.OAuthToken{}
	return nil
}

func (s *memoryStore) failSaves(err error) {
	s.mu.Lock()
	s.saveErr = err
	s.mu.Unlock()
}

func newSessionClient(t *testing.T, store *memoryStore, handler http.HandlerFunc) *AuthClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := NewAuthClient(slog.New(slog.NewTextHandler(io.Discard, nil)), store, nil)
	client.tokenURL = srv.URL + "/token"
	client.profileURL = srv.URL + "/me"
	return client
}

func expiredToken() storage.OAuthToken {
	return storage.OAuthToken{ClientID: "cid", AccessToken: "old", RefreshToken: "refresh-1", ExpiresAt: 1, UserID: "me"}
}

func respondToken(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "new", "refresh_token": "refresh-2", "expires_in": 3600})
}

func TestLogoutDuringRefreshKeepsUserSignedOut(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	store := &memoryStore{}
	client := newSessionClient(t, store, func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		respondToken(w)
	})
	client.openSession(expiredToken())

	result := make(chan error, 1)
	go func() {
		_, err := client.AccessToken(context.Background())
		result <- err
	}()
	<-started
	if err := client.Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(release)

	if err := <-result; !errors.Is(err, domain.ErrNotAuthenticated) {
		t.Fatalf("expected ErrNotAuthenticated, got %v", err)
	}
	if client.AuthStatus().Authenticated || store.token != (storage.OAuthToken{}) {
		t.Fatalf("session came back after logout: %+v", store.token)
	}
}

func TestDeadRefreshTokenEndsSession(t *testing.T) {
	store := &memoryStore{}
	client := newSessionClient(t, store, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
	})
	client.openSession(expiredToken())
	var announced []domain.AuthStatus
	client.Observe(func(status domain.AuthStatus) { announced = append(announced, status) })

	if _, err := client.AccessToken(context.Background()); !errors.Is(err, domain.ErrNotAuthenticated) {
		t.Fatalf("expected ErrNotAuthenticated, got %v", err)
	}
	if len(announced) != 1 || announced[0].Authenticated || store.token != (storage.OAuthToken{}) {
		t.Fatalf("expired session was not closed: announced=%+v stored=%+v", announced, store.token)
	}
}

func TestServerFailureKeepsSession(t *testing.T) {
	client := newSessionClient(t, &memoryStore{}, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	client.openSession(expiredToken())
	if _, err := client.AccessToken(context.Background()); err == nil {
		t.Fatal("expected refresh error")
	}
	if !client.AuthStatus().Authenticated {
		t.Fatal("temporary failure must not sign the user out")
	}
}

func TestFailedTokenSaveIsRetried(t *testing.T) {
	store := &memoryStore{}
	client := newSessionClient(t, store, func(w http.ResponseWriter, _ *http.Request) { respondToken(w) })
	client.openSession(expiredToken())
	store.failSaves(errors.New("disk full"))

	if token, err := client.AccessToken(context.Background()); err != nil || token != "new" {
		t.Fatalf("unexpected token %q, err %v", token, err)
	}
	if store.token.RefreshToken != "refresh-1" {
		t.Fatalf("unexpected stored token %+v", store.token)
	}
	store.failSaves(nil)
	if _, err := client.AccessToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.token.RefreshToken != "refresh-2" {
		t.Fatalf("rotated refresh token was not saved: %+v", store.token)
	}
}

func TestRestoreSessionRefreshesRejectedToken(t *testing.T) {
	saved := expiredToken()
	saved.ExpiresAt = time.Now().Add(time.Hour).Unix()
	store := &memoryStore{token: saved}
	client := newSessionClient(t, store, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			respondToken(w)
		case r.Header.Get("Authorization") == "Bearer new":
			_, _ = io.WriteString(w, `{"id":"me","display_name":"Me"}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	status, err := client.RestoreSession(context.Background())
	if err != nil || !status.Authenticated || status.DisplayName != "Me" || store.token.AccessToken != "new" {
		t.Fatalf("unexpected restore: status=%+v err=%v stored=%+v", status, err, store.token)
	}
}

func TestDoJSONRefreshesTokenOnceAfter401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" && r.Header.Get("Authorization") == "Bearer refreshed-token" {
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	for path, want := range map[string]error{"/ok": nil, "/denied": domain.ErrNotAuthenticated} {
		client := newTestClient(srv.URL, "me")
		err := client.doJSON(context.Background(), http.MethodGet, path, nil, nil)
		if !errors.Is(err, want) || client.auth.(*fakeAuth).refreshes != 1 {
			t.Fatalf("%s: err=%v refreshes=%d", path, err, client.auth.(*fakeAuth).refreshes)
		}
	}
}
