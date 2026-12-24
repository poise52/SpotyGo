package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const (
	likedBatchSize   = 20
	likedStateMaxAge = 10 * time.Minute
	likedWarmPages   = 4
)

type likedState struct {
	liked     bool
	checkedAt time.Time
}

func (c *Client) GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error) {
	select {
	case c.likedCheck <- struct{}{}:
		defer func() { <-c.likedCheck }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	result, unknown := c.recallLiked(uris)
	for start := 0; start < len(unknown); start += likedBatchSize {
		batch := unknown[start:min(start+likedBatchSize, len(unknown))]
		flags, err := c.fetchLiked(ctx, batch)
		if isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
			c.warmLikedCache(ctx)
			c.likedMu.RLock()
			for _, uri := range unknown[start:] {
				result[uri] = c.likedCache[uri].liked
			}
			c.likedMu.RUnlock()
			return result, nil
		}
		if err != nil {
			if isHTTPStatus(err, http.StatusTooManyRequests) && len(result) > 0 {
				return result, nil
			}
			return nil, err
		}
		for i, uri := range batch[:min(len(batch), len(flags))] {
			result[uri] = flags[i]
			c.rememberLiked(uri, flags[i])
		}
	}
	return result, nil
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

func (c *Client) rememberLiked(uri string, liked bool) {
	c.likedMu.Lock()
	c.likedCache[uri] = likedState{liked: liked, checkedAt: time.Now()}
	c.likedMu.Unlock()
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
	return flags, c.doJSON(ctx, http.MethodGet, endpoint, nil, &flags)
}

func (c *Client) warmLikedCache(ctx context.Context) {
	c.likedMu.RLock()
	warmed := c.likedWarmed
	c.likedMu.RUnlock()
	if warmed {
		return
	}

	for page := range likedWarmPages {
		res, err := c.GetLikedTracks(ctx, page*50, 50)
		if err != nil {
			return
		}
		if len(res.Items) < 50 || (res.Total > 0 && (page+1)*50 >= res.Total) {
			break
		}
	}

	c.likedMu.Lock()
	c.likedWarmed = true
	c.likedMu.Unlock()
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

	err := c.doJSON(ctx, method, "/me/library?uris="+url.QueryEscape(trimmed), nil, nil)
	if isHTTPStatus(err, http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound) {
		err = c.doJSON(ctx, method, "/me/tracks?ids="+url.QueryEscape(id), nil, nil)
	}
	if err != nil {
		return err
	}
	c.rememberLiked(trimmed, liked)
	return nil
}
