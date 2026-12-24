package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(status int, body string, retryAfter string) *http.Response {
	header := http.Header{}
	if retryAfter != "" {
		header.Set("Retry-After", retryAfter)
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

func newFakeClient(transport roundTrip) *Client {
	c := NewClient(slog.New(slog.DiscardHandler), &fakeAuth{token: "test-token", status: domain.AuthStatus{Authenticated: true, Username: "me"}}, newMemoryLibrary())
	c.httpClient = &http.Client{Transport: transport}
	return c
}

func TestRateLimitHonoursRetryAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var requests atomic.Int32
		c := newFakeClient(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			if time.Since(start) < 7*time.Second {
				return reply(http.StatusTooManyRequests, `{"error":{"status":429,"message":"Too many requests"}}`, "7"), nil
			}
			return reply(http.StatusOK, `{"ok":true}`, ""), nil
		})

		var out struct {
			OK bool `json:"ok"`
		}
		if err := c.doJSON(t.Context(), http.MethodGet, "/me/albums", nil, &out); err != nil || !out.OK {
			t.Fatalf("expected the request to recover, got %v", err)
		}
		if waited := time.Since(start); waited != 7*time.Second || requests.Load() != 2 {
			t.Fatalf("waited %s with %d requests, want 7s and 2", waited, requests.Load())
		}
	})
}

func TestRateLimitPausesOtherRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var early atomic.Int32
		c := newFakeClient(func(*http.Request) (*http.Response, error) {
			if time.Since(start) < 5*time.Second {
				early.Add(1)
				return reply(http.StatusTooManyRequests, "", "5"), nil
			}
			return reply(http.StatusOK, `{}`, ""), nil
		})

		var group sync.WaitGroup
		for _, path := range []string{"/me/albums", "/me/following", "/me/playlists"} {
			group.Go(func() {
				if err := c.doJSON(t.Context(), http.MethodGet, path, nil, nil); err != nil {
					t.Errorf("%s: %v", path, err)
				}
			})
			time.Sleep(time.Second)
		}
		group.Wait()
		if early.Load() != 1 {
			t.Fatalf("sent %d requests into the pause, want only the first", early.Load())
		}
	})
}

func TestLongQuotaBlocksOnlyItsEndpoint(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var blocked atomic.Int32
		start := time.Now()
		c := newFakeClient(func(r *http.Request) (*http.Response, error) {
			if strings.HasPrefix(r.URL.Path, "/v1/playlists/") && time.Since(start) < time.Hour {
				blocked.Add(1)
				return reply(http.StatusTooManyRequests, `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`, "3600"), nil
			}
			return reply(http.StatusOK, `{}`, ""), nil
		})

		for _, id := range []string{"37i9dQZF1DXcBWIGoYBM5M", "37i9dQZF1DX0XUsuxWHRQd"} {
			err := c.doJSON(t.Context(), http.MethodGet, "/playlists/"+id+"/items?offset=0", nil, nil)
			var failure *apiError
			if !errors.As(err, &failure) || failure.Status != http.StatusTooManyRequests || failure.RetryAfter != time.Hour {
				t.Fatalf("want a quota error with its delay, got %v", err)
			}
		}
		if err := c.doJSON(t.Context(), http.MethodGet, "/me/albums", nil, nil); err != nil {
			t.Fatalf("quota of one endpoint blocked another: %v", err)
		}
		if time.Since(start) != 0 || blocked.Load() != 1 {
			t.Fatalf("waited %s and sent %d requests into the quota", time.Since(start), blocked.Load())
		}

		time.Sleep(time.Hour)
		if err := c.doJSON(t.Context(), http.MethodGet, "/playlists/37i9dQZF1DXcBWIGoYBM5M/items", nil, nil); err != nil {
			t.Fatalf("quota outlived its delay: %v", err)
		}
	})
}

func TestThrottledRequestGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		c := newFakeClient(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			return reply(http.StatusTooManyRequests, "", ""), nil
		})
		err := c.doJSON(t.Context(), http.MethodGet, "/me/albums", nil, nil)
		if !isHTTPStatus(err, http.StatusTooManyRequests) || requests.Load() != throttleAttempts {
			t.Fatalf("got %v after %d requests", err, requests.Load())
		}
	})
}

func TestPausedRequestIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newFakeClient(func(*http.Request) (*http.Response, error) {
			return reply(http.StatusTooManyRequests, "", "20"), nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := c.doJSON(ctx, http.MethodGet, "/me/albums", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want the deadline", err)
		}
	})
}

func TestReadsAreSpreadOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var active, peak atomic.Int32
		c := newFakeClient(func(*http.Request) (*http.Response, error) {
			peak.Store(max(peak.Load(), active.Add(1)))
			time.Sleep(100 * time.Millisecond)
			active.Add(-1)
			return reply(http.StatusOK, `{}`, ""), nil
		})
		var group sync.WaitGroup
		for range 12 {
			group.Go(func() { _ = c.doJSON(t.Context(), http.MethodGet, "/me/albums", nil, nil) })
		}
		group.Wait()
		if peak.Load() != readConcurrency {
			t.Fatalf("%d parallel reads, want %d", peak.Load(), readConcurrency)
		}
	})
}
