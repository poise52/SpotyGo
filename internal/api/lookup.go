package api

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	lookupMaxAge = 10 * time.Minute
	lookupLimit  = 64
)

type lookup struct {
	done    chan struct{}
	value   any
	err     error
	expires time.Time
}

type lookups struct {
	mu    sync.Mutex
	items map[string]*lookup
}

func newLookups() *lookups {
	return &lookups{items: make(map[string]*lookup)}
}

func lookUp[T any](ctx context.Context, c *Client, endpoint string) (T, error) {
	entry := c.lookups.claim(endpoint, func() (any, error) {
		var fresh T
		err := c.doJSON(context.WithoutCancel(ctx), http.MethodGet, endpoint, nil, &fresh)
		return fresh, err
	})
	var value T
	select {
	case <-ctx.Done():
		return value, ctx.Err()
	case <-entry.done:
	}
	value, _ = entry.value.(T)
	return value, entry.err
}

func (l *lookups) claim(key string, load func() (any, error)) *lookup {
	l.mu.Lock()
	defer l.mu.Unlock()
	if known, ok := l.items[key]; ok && (known.expires.IsZero() || time.Now().Before(known.expires)) {
		return known
	}
	l.makeRoomLocked()
	entry := &lookup{done: make(chan struct{})}
	l.items[key] = entry
	go l.fill(key, entry, load)
	return entry
}

func (l *lookups) fill(key string, entry *lookup, load func() (any, error)) {
	defer close(entry.done)
	entry.value, entry.err = load()

	l.mu.Lock()
	defer l.mu.Unlock()
	entry.expires = time.Now().Add(lookupMaxAge)
	if entry.err != nil && l.items[key] == entry {
		delete(l.items, key)
	}
}

func (l *lookups) makeRoomLocked() {
	for len(l.items) >= lookupLimit {
		oldest := ""
		for key, entry := range l.items {
			if !entry.expires.IsZero() && (oldest == "" || entry.expires.Before(l.items[oldest].expires)) {
				oldest = key
			}
		}
		if oldest == "" {
			return
		}
		delete(l.items, oldest)
	}
}

func (l *lookups) reset() {
	l.mu.Lock()
	clear(l.items)
	l.mu.Unlock()
}
