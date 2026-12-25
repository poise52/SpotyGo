package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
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

func TestLoginSurvivesRefusedProfile(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		wantSignIn bool
	}{
		{name: "quota is used up", status: http.StatusTooManyRequests, wantSignIn: true},
		{name: "spotify is down", status: http.StatusBadGateway, wantSignIn: true},
		{name: "account is not allowed", status: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var allowed atomic.Bool
			store := &memoryStore{}
			client := newSessionClient(t, store, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/token":
					respondToken(w)
				case allowed.Load():
					_, _ = io.WriteString(w, `{"id":"me","display_name":"Me"}`)
				default:
					w.WriteHeader(tt.status)
				}
			})
			client.retryDelay = 10 * time.Millisecond
			client.Configure("cid", freePort(t))
			client.SetURLOpener(approveLogin)
			t.Cleanup(func() { _ = client.Logout(context.Background()) })

			status, err := client.LoginPKCE(context.Background(), "")
			if (err == nil) != tt.wantSignIn || status.Authenticated != tt.wantSignIn {
				t.Fatalf("LoginPKCE() = %+v, %v; want signed in = %v", status, err, tt.wantSignIn)
			}
			if !tt.wantSignIn {
				return
			}

			allowed.Store(true)
			deadline := time.Now().Add(10 * time.Second)
			for client.AuthStatus().DisplayName != "Me" {
				if time.Now().After(deadline) {
					t.Fatal("profile was not loaded after the refusal ended")
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
}

func TestOldLoginTabDoesNotBreakTheNewLogin(t *testing.T) {
	client := newSessionClient(t, &memoryStore{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			respondToken(w)
			return
		}
		_, _ = io.WriteString(w, `{"id":"me","display_name":"Me"}`)
	})
	client.Configure("cid", freePort(t))
	pages := make(chan string, 4)
	client.SetURLOpener(func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		go func() {
			callback := parsed.Query().Get("redirect_uri")
			for _, query := range []string{"?code=old&state=old", "?error=access_denied&state=old", "?state=" + parsed.Query().Get("state"), ""} {
				resp, err := http.Get(callback + query)
				if err != nil {
					pages <- err.Error()
					continue
				}
				page, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				pages <- string(page)
			}
			_ = approveLogin(authURL)
		}()
		return nil
	})

	status, err := client.LoginPKCE(t.Context(), "")
	if err != nil || status.DisplayName != "Me" {
		t.Fatalf("LoginPKCE() = %+v, %v", status, err)
	}
	for range cap(pages) {
		if page := <-pages; !strings.Contains(page, loginOutdated) {
			t.Fatalf("the old tab shows %s", page)
		}
	}
}

func TestRefusedLoginIsExplained(t *testing.T) {
	answers := make(chan pkceCallback, 1)
	page := httptest.NewRecorder()
	loginCallbackHandler("state", answers)(page, httptest.NewRequest(http.MethodGet, "/callback?state=state&error=%3Cb%3Edenied", nil))
	if answer := <-answers; answer.err != "<b>denied" {
		t.Fatalf("unexpected answer: %+v", answer)
	}
	if body := page.Body.String(); !strings.Contains(body, loginRefused+"&lt;b&gt;denied") {
		t.Fatalf("unexpected page: %s", body)
	}
}

func approveLogin(authURL string) error {
	parsed, err := url.Parse(authURL)
	if err != nil {
		return err
	}
	query := parsed.Query()
	callback := query.Get("redirect_uri") + "?" + url.Values{"code": {"code"}, "state": {query.Get("state")}}.Encode()
	go func() {
		if resp, err := http.Get(callback); err == nil {
			_ = resp.Body.Close()
		}
	}()
	return nil
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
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

func TestWaitingRequestsShareOneRefresh(t *testing.T) {
	var refreshes atomic.Int32
	release := make(chan struct{})
	client := newSessionClient(t, &memoryStore{}, func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		<-release
		w.WriteHeader(http.StatusBadGateway)
	})
	client.openSession(expiredToken())

	results := make(chan error, 8)
	for range cap(results) {
		go func() {
			_, err := client.AccessToken(context.Background())
			results <- err
		}()
	}
	impatient, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.AccessToken(impatient); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a cancelled request must not wait for the refresh: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	for range cap(results) {
		if err := <-results; err == nil || errors.Is(err, domain.ErrNotAuthenticated) {
			t.Fatalf("expected the server failure, got %v", err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("%d refreshes for requests that waited together", got)
	}
	if !client.AuthStatus().Authenticated {
		t.Fatal("a server failure signed the user out")
	}
}

func TestNewSessionDoesNotWaitForTheOldRefresh(t *testing.T) {
	started, release := make(chan struct{}, 2), make(chan struct{})
	client := newSessionClient(t, &memoryStore{}, func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		if r.FormValue("refresh_token") == "refresh-1" {
			<-release
		}
		respondToken(w)
	})
	defer close(release)
	client.openSession(expiredToken())
	go func() { _, _ = client.AccessToken(context.Background()) }()
	<-started

	fresh := expiredToken()
	fresh.RefreshToken = "refresh-second"
	client.openSession(fresh)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if token, err := client.AccessToken(ctx); err != nil || token != "new" {
		t.Fatalf("the new session is held by the old one: %q, %v", token, err)
	}
}
