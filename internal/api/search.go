package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"spotygo/internal/domain"
)

const (
	searchPageSize    = 10
	maxFoundPlaylists = 50
)

type searchAPIResp struct {
	Tracks struct {
		Items []spTrack `json:"items"`
	} `json:"tracks"`
	Albums struct {
		Items []spAlbum `json:"items"`
	} `json:"albums"`
	Artists struct {
		Items []spArtist `json:"items"`
	} `json:"artists"`
	Playlists struct {
		Items []*spPlaylist `json:"items"`
	} `json:"playlists"`
}

func (c *Client) Search(ctx context.Context, query string, limit int) (domain.SearchResult, error) {
	query = strings.TrimSpace(query)
	empty := domain.SearchResult{
		Tracks:    []domain.Track{},
		Albums:    []domain.Album{},
		Artists:   []domain.Artist{},
		Playlists: []domain.Playlist{},
	}
	if query == "" {
		return empty, nil
	}

	if limit <= 0 || limit > searchPageSize {
		limit = searchPageSize
	}

	var resp searchAPIResp
	endpoint := fmt.Sprintf("/search?q=%s&type=track,album,artist,playlist&limit=%d", url.QueryEscape(query), limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return empty, err
	}

	imgSize := c.currentImageSize()
	tracks := make([]domain.Track, 0, len(resp.Tracks.Items))
	for _, t := range resp.Tracks.Items {
		if t.IsLocal || !strings.HasPrefix(t.URI, "spotify:track:") {
			continue
		}
		tracks = append(tracks, mapWebTrack(t, nil, imgSize))
	}

	albums := make([]domain.Album, 0, len(resp.Albums.Items))
	for _, a := range resp.Albums.Items {
		albums = append(albums, mapWebAlbum(a, imgSize))
	}

	artists := mapWebArtists(resp.Artists.Items, imgSize)

	return domain.SearchResult{
		Tracks:    tracks,
		Albums:    albums,
		Artists:   artists,
		Playlists: c.mapFoundPlaylists(resp.Playlists.Items),
	}, nil
}

func (c *Client) SearchPlaylists(ctx context.Context, query string, limit int) ([]domain.Playlist, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []domain.Playlist{}, nil
	}
	if limit <= 0 || limit > maxFoundPlaylists {
		limit = maxFoundPlaylists
	}

	pages := make([][]domain.Playlist, (limit+searchPageSize-1)/searchPageSize)
	failures := make([]error, len(pages))
	var wg sync.WaitGroup
	for page := range pages {
		wg.Go(func() {
			var resp searchAPIResp
			endpoint := fmt.Sprintf("/search?q=%s&type=playlist&limit=%d&offset=%d", url.QueryEscape(query), searchPageSize, page*searchPageSize)
			failures[page] = c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp)
			pages[page] = c.mapFoundPlaylists(resp.Playlists.Items)
		})
	}
	wg.Wait()

	found := make([]domain.Playlist, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, page := range pages {
		for _, playlist := range page {
			if _, exists := seen[playlist.URI]; exists || len(found) == limit {
				continue
			}
			seen[playlist.URI] = struct{}{}
			found = append(found, playlist)
		}
	}
	if len(found) == 0 {
		return found, errors.Join(failures...)
	}
	return found, nil
}

func (c *Client) mapFoundPlaylists(items []*spPlaylist) []domain.Playlist {
	userID, imageSize := c.auth.AuthStatus().Username, c.currentImageSize()
	playlists := make([]domain.Playlist, 0, len(items))
	for _, item := range items {
		if item != nil {
			playlists = append(playlists, mapWebPlaylist(*item, userID, imageSize))
		}
	}
	return playlists
}
