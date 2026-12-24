package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

const (
	likedPageSize   = 50
	likedIndexLimit = 2500
	likedIndexName  = "liked"
)

type likedIndex struct {
	uris      map[string]struct{}
	hidden    int
	oversized bool
	checkedAt time.Time
}

type savedLikedIndex struct {
	URIs   []string `json:"uris"`
	Hidden int      `json:"hidden"`
}

func (i *likedIndex) size() int { return len(i.uris) + i.hidden }

func (i *likedIndex) add(page savedTracksResp) {
	for _, item := range page.Items {
		if item.Track != nil && item.Track.URI != "" {
			i.uris[item.Track.URI] = struct{}{}
		}
	}
}

func (i *likedIndex) extends(known *likedIndex) bool {
	for uri := range i.uris {
		if _, ok := known.uris[uri]; ok {
			return true
		}
	}
	return false
}

func (i *likedIndex) mergedWith(known *likedIndex) *likedIndex {
	merged := &likedIndex{uris: maps.Clone(known.uris), hidden: known.hidden}
	maps.Copy(merged.uris, i.uris)
	return merged
}

func (c *Client) syncLikedIndex(ctx context.Context) (*likedIndex, error) {
	known := c.recallLikedIndex()
	if known != nil && time.Since(known.checkedAt) < likedStateMaxAge {
		return known, nil
	}

	owner := c.owner()
	fresh, err := c.fetchLikedIndex(ctx, known)
	if err != nil {
		if known == nil || ctx.Err() != nil {
			return nil, err
		}
		c.log.Warn("sync liked tracks failed, using the saved list", "error", err)
		return known, nil
	}

	fresh.checkedAt = time.Now()
	if owner != c.owner() {
		return fresh, nil
	}
	c.likedMu.Lock()
	c.likedIndex = fresh
	c.likedMu.Unlock()
	c.saveLikedIndex(owner, fresh)
	return fresh, nil
}

func (c *Client) editLikedIndex(uri string, liked bool) {
	c.likedMu.Lock()
	index := c.likedIndex
	if index == nil || index.oversized {
		c.likedMu.Unlock()
		return
	}
	edited := *index
	edited.uris = maps.Clone(index.uris)
	if liked {
		edited.uris[uri] = struct{}{}
	} else {
		delete(edited.uris, uri)
	}
	c.likedIndex = &edited
	c.likedMu.Unlock()
	c.saveLikedIndex(c.owner(), &edited)
}

func (c *Client) saveLikedIndex(owner string, index *likedIndex) {
	if index.oversized {
		return
	}
	saveCopy(c, owner, likedIndexName, savedLikedIndex{URIs: slices.Sorted(maps.Keys(index.uris)), Hidden: index.hidden})
}

func (c *Client) recallLikedIndex() *likedIndex {
	c.likedMu.RLock()
	index := c.likedIndex
	c.likedMu.RUnlock()
	if index != nil {
		return index
	}

	saved, ok := loadCopy[savedLikedIndex](c, likedIndexName)
	if !ok {
		return nil
	}
	index = &likedIndex{uris: make(map[string]struct{}, len(saved.URIs)), hidden: saved.Hidden}
	for _, uri := range saved.URIs {
		index.uris[uri] = struct{}{}
	}
	return index
}

func (c *Client) fetchLikedIndex(ctx context.Context, known *likedIndex) (*likedIndex, error) {
	index := &likedIndex{uris: make(map[string]struct{})}
	for offset := 0; ; offset += likedPageSize {
		page, err := c.savedTracks(ctx, offset, likedPageSize)
		if err != nil {
			return nil, err
		}
		if page.Total > likedIndexLimit {
			return &likedIndex{oversized: true}, nil
		}
		index.add(page)
		if known != nil && index.extends(known) {
			if merged := index.mergedWith(known); merged.size() == page.Total {
				return merged, nil
			}
			known = nil
		}
		if len(page.Items) < likedPageSize || offset+likedPageSize >= page.Total {
			index.hidden = max(0, page.Total-len(index.uris))
			return index, nil
		}
	}
}

func (c *Client) savedTracks(ctx context.Context, offset, limit int) (savedTracksResp, error) {
	var resp savedTracksResp
	endpoint := fmt.Sprintf("/me/tracks?offset=%d&limit=%d", offset, limit)
	err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp)
	return resp, err
}
