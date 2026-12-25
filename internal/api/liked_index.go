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
	shifted   bool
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

func (i *likedIndex) set(uri string, liked bool) {
	if liked {
		i.uris[uri] = struct{}{}
	} else {
		delete(i.uris, uri)
	}
}

func (c *Client) syncLikedIndex(ctx context.Context) (*likedIndex, error) {
	known := c.recallLikedIndex()
	if known != nil && time.Since(known.checkedAt) < likedStateMaxAge {
		return known, nil
	}

	owner, asked := c.owner(), c.tickLikes()
	base := known
	if known != nil && known.shifted {
		base = nil
	}
	fresh, err := c.fetchLikedIndex(ctx, base)
	if err != nil {
		if known == nil || ctx.Err() != nil {
			return nil, err
		}
		c.log.Warn("sync liked tracks failed, using the saved list", "error", err)
		return known, nil
	}

	fresh.checkedAt = time.Now()
	if c.keepLikedIndex(asked, fresh) {
		c.saveLikedIndex(owner)
	}
	return fresh, nil
}

func (c *Client) keepLikedIndex(asked uint64, fresh *likedIndex) bool {
	c.likedMu.Lock()
	defer c.likedMu.Unlock()
	if asked < c.likedReset {
		return false
	}
	if !fresh.oversized {
		for uri, state := range c.likedCache {
			if state.editedAt > asked {
				fresh.set(uri, state.liked)
			}
		}
	}
	c.likedIndex = fresh
	return true
}

func (c *Client) editLiked(session uint64, uri string, liked bool) {
	owner := c.owner()
	c.likedMu.Lock()
	if session < c.likedReset {
		c.likedMu.Unlock()
		return
	}
	c.likedClock++
	c.likedCache[uri] = likedState{liked: liked, checkedAt: time.Now(), editedAt: c.likedClock}
	index := c.likedIndex
	if index == nil || index.oversized {
		c.likedMu.Unlock()
		return
	}
	edited := *index
	edited.uris = maps.Clone(index.uris)
	edited.set(uri, liked)
	c.likedIndex = &edited
	c.likedMu.Unlock()
	c.saveLikedIndex(owner)
}

func (c *Client) saveLikedIndex(owner string) {
	c.likedMu.RLock()
	index := c.likedIndex
	c.likedMu.RUnlock()
	if index == nil || index.oversized || index.shifted {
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
	index, total := &likedIndex{uris: make(map[string]struct{})}, -1
	for offset := 0; ; offset += likedPageSize {
		page, err := c.savedTracks(ctx, offset, likedPageSize)
		if err != nil {
			return nil, err
		}
		if page.Total > likedIndexLimit {
			return &likedIndex{oversized: true}, nil
		}
		index.add(page)
		if total >= 0 && page.Total != total {
			index.shifted, known = true, nil
		}
		lost := total - page.Total
		total = page.Total
		if lost > 0 {
			offset = max(0, offset-lost) - likedPageSize
			continue
		}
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
