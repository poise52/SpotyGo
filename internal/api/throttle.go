package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	throttleAttempts  = 3
	maxReadPause      = 30 * time.Second
	maxWritePause     = 3 * time.Second
	defaultRetryAfter = time.Second
	readConcurrency   = 4
	quotaExceeded     = "QUOTA_EXCEEDED"
	throttledMessage  = "Too many requests"
)

var spotifyIDSegment = regexp.MustCompile(`/[A-Za-z0-9]{22}(/|$)`)

type throttle struct {
	mu     sync.Mutex
	paused time.Time
	quotas map[string]time.Time
	reads  chan struct{}
}

func newThrottle() *throttle {
	return &throttle{quotas: make(map[string]time.Time), reads: make(chan struct{}, readConcurrency)}
}

func (t *throttle) enter(ctx context.Context, method, path string) (func(), error) {
	for {
		if err := t.waitPause(ctx, method, path); err != nil {
			return nil, err
		}
		if method != http.MethodGet {
			return func() {}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case t.reads <- struct{}{}:
		}
		if t.remaining(path) <= 0 {
			return func() { <-t.reads }, nil
		}
		<-t.reads
	}
}

func (t *throttle) waitPause(ctx context.Context, method, path string) error {
	limit := maxWritePause
	if method == http.MethodGet {
		limit = maxReadPause
	}
	for {
		pause := t.remaining(path)
		if pause <= 0 {
			return ctx.Err()
		}
		if pause > limit {
			return &apiError{
				Status:     http.StatusTooManyRequests,
				Method:     method,
				Path:       path,
				Message:    throttledMessage,
				RetryAfter: pause,
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

func (t *throttle) remaining(path string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return max(time.Until(t.paused), time.Until(t.quotas[path]))
}

func (t *throttle) pause(path string, retryAfter time.Duration, quota bool) {
	until := time.Now().Add(retryAfter)
	t.mu.Lock()
	defer t.mu.Unlock()
	if quota {
		t.quotas[path] = until
	} else if until.After(t.paused) {
		t.paused = until
	}
}

func (t *throttle) reset() {
	t.mu.Lock()
	t.paused = time.Time{}
	clear(t.quotas)
	t.mu.Unlock()
}

func parseRetryAfter(header http.Header) time.Duration {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		return defaultRetryAfter
	}
	return time.Duration(seconds) * time.Second
}

func throttlePath(pathAndQuery string) string {
	path, _, _ := strings.Cut(pathAndQuery, "?")
	return spotifyIDSegment.ReplaceAllString(path, "/{id}$1")
}
