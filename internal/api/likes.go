package api

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const (
	likedBatchSize   = 20
	likedStateMaxAge = 10 * time.Minute
)

type likedState struct {
	liked     bool
	checkedAt time.Time
	editedAt  uint64
}

func (c *Client) GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error) {
	select {
	case c.likedCheck <- struct{}{}:
		defer func() { <-c.likedCheck }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	result, unknown := c.recallLiked(uris)
	if len(unknown) == 0 {
		return result, nil
	}
	index, err := c.syncLikedIndex(ctx)
	if err == nil && !index.oversized {
		for _, uri := range unknown {
			_, result[uri] = index.uris[uri]
		}
		return result, nil
	}
	if err == nil || isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
		err = c.checkLiked(ctx, unknown, result)
	}
	if isHTTPStatus(err, http.StatusTooManyRequests) && len(result) > 0 {
		return result, nil
	}
	return result, err
}

func (c *Client) checkLiked(ctx context.Context, uris []string, result map[string]bool) error {
	for batch := range slices.Chunk(uris, likedBatchSize) {
		asked := c.tickLikes()
		flags, err := c.fetchLiked(ctx, batch)
		if err != nil {
			return err
		}
		for i, uri := range batch[:min(len(batch), len(flags))] {
			result[uri] = flags[i]
			c.rememberLiked(asked, uri, flags[i])
		}
	}
	return nil
}

func (c *Client) recallLiked(uris []string) (map[string]bool, []string) {
	known := make(map[string]bool, len(uris))
	unknown := make([]string, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))

	c.likedMu.RLock()
	defer c.likedMu.RUnlock()
	for _, raw := range uris {
		uri := strings.TrimSpace(raw)
		if _, repeated := seen[uri]; repeated || !strings.HasPrefix(uri, trackURIPrefix) || extractID(uri) == "" {
			continue
		}
		seen[uri] = struct{}{}
		if state, ok := c.likedCache[uri]; ok && time.Since(state.checkedAt) < likedStateMaxAge {
			known[uri] = state.liked
		} else {
			unknown = append(unknown, uri)
		}
	}
	return known, unknown
}

func (c *Client) tickLikes() uint64 {
	c.likedMu.Lock()
	defer c.likedMu.Unlock()
	c.likedClock++
	return c.likedClock
}

func (c *Client) rememberLiked(asked uint64, uri string, liked bool) {
	c.likedMu.Lock()
	defer c.likedMu.Unlock()
	known := c.likedCache[uri]
	if asked < c.likedReset || asked < known.editedAt {
		return
	}
	c.likedCache[uri] = likedState{liked: liked, checkedAt: time.Now(), editedAt: known.editedAt}
}

func (c *Client) fetchLiked(ctx context.Context, uris []string) ([]bool, error) {
	var flags []bool
	endpoint := "/me/library/contains?uris=" + url.QueryEscape(strings.Join(uris, ","))
	err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &flags)
	if !isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
		return flags, err
	}

	ids := make([]string, len(uris))
	for i, uri := range uris {
		ids[i] = extractID(uri)
	}
	endpoint = "/me/tracks/contains?ids=" + url.QueryEscape(strings.Join(ids, ","))
	err = c.doJSON(ctx, http.MethodGet, endpoint, nil, &flags)
	return flags, err
}

func (c *Client) SetLiked(ctx context.Context, uri string, liked bool) error {
	trimmed := strings.TrimSpace(uri)
	id := extractID(trimmed)
	if !strings.HasPrefix(trimmed, trackURIPrefix) || id == "" {
		return domain.ErrInvalidURI
	}

	method := http.MethodDelete
	if liked {
		method = http.MethodPut
	}

	session := c.tickLikes()
	err := c.doJSON(ctx, method, "/me/library?uris="+url.QueryEscape(trimmed), nil, nil)
	if isHTTPStatus(err, http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound) {
		err = c.doJSON(ctx, method, "/me/tracks?ids="+url.QueryEscape(id), nil, nil)
	}
	if err != nil {
		return err
	}
	c.editLiked(session, trimmed, liked)
	return nil
}
