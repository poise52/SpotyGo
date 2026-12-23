package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"spotygo/internal/domain"
)

type fakeAuth struct {
	token     string
	refreshes int
	status    domain.AuthStatus
}

func (f *fakeAuth) RestoreSession(context.Context) (domain.AuthStatus, error) {
	return f.status, nil
}
func (f *fakeAuth) LoginPKCE(context.Context, string) (domain.AuthStatus, error) {
	return f.status, nil
}
func (f *fakeAuth) Logout(context.Context) error  { return nil }
func (f *fakeAuth) AuthStatus() domain.AuthStatus { return f.status }
func (f *fakeAuth) AccessToken(context.Context) (string, error) {
	return f.token, nil
}
func (f *fakeAuth) RefreshAccessToken(context.Context, string) (string, error) {
	f.refreshes++
	f.token = "refreshed-token"
	return f.token, nil
}

func newTestClient(baseURL string, userID string) *Client {
	c := NewClient(&fakeAuth{
		token: "test-token",
		status: domain.AuthStatus{
			Authenticated: true,
			Username:      userID,
		},
	})
	c.baseURL = baseURL
	return c
}

func TestDoJSONErrorParsingAndStatusHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/forbidden":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"status":403,"message":"Forbidden"}}`))
		case "/unauth":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")

	err := c.doJSON(context.Background(), http.MethodGet, "/forbidden", nil, nil)
	if !isHTTPStatus(err, http.StatusForbidden) || isHTTPStatus(err, http.StatusNotFound) {
		t.Fatalf("unexpected isHTTPStatus result for err=%v", err)
	}
	var ae *apiError
	if !errors.As(err, &ae) || ae.Message != "Forbidden" || ae.Status != 403 {
		t.Fatalf("unexpected apiError: %+v (err=%v)", ae, err)
	}

	err = c.doJSON(context.Background(), http.MethodGet, "/unauth", nil, nil)
	if !errors.Is(err, domain.ErrNotAuthenticated) {
		t.Fatalf("expected ErrNotAuthenticated, got %v", err)
	}

	if isHTTPStatus(errors.New("plain"), http.StatusForbidden) {
		t.Fatal("expected false for non-apiError")
	}
}

func TestDoJSONRetryAfter429(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.doJSON(context.Background(), http.MethodGet, "/retry", nil, &out); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if !out.OK || attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts and ok=true, got attempts=%d ok=%v", attempts.Load(), out.OK)
	}
}

func TestSetImageSize(t *testing.T) {
	c := NewClient(&fakeAuth{})
	cases := []struct {
		in   string
		want string
	}{
		{"small", "small"},
		{"MEDIUM", "medium"},
		{"large", "large"},
		{"default", "medium"},
		{"xlarge", "large"},
		{"invalid", "medium"},
	}
	for _, tc := range cases {
		c.SetImageSize(tc.in)
		if got := c.currentImageSize(); got != tc.want {
			t.Fatalf("SetImageSize(%q) -> %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDoJSONRetriesOnlyReads(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch attempts.Add(1) {
		case 1:
			panic(http.ErrAbortHandler)
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()
	c := newTestClient(srv.URL, "me")

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.doJSON(t.Context(), http.MethodGet, "/flaky", nil, &out); err != nil || !out.OK || attempts.Load() != 3 {
		t.Fatalf("read must survive transient failures: attempts=%d ok=%v err=%v", attempts.Load(), out.OK, err)
	}

	attempts.Store(1)
	if err := c.doJSON(t.Context(), http.MethodPost, "/flaky", map[string]int{"a": 1}, nil); !isHTTPStatus(err, http.StatusBadGateway) || attempts.Load() != 2 {
		t.Fatalf("write must not be repeated: attempts=%d err=%v", attempts.Load(), err)
	}
}
