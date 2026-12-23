package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"spotygo/internal/domain"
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

	if limit <= 0 || limit > 10 {
		limit = 10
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

	meID := c.auth.AuthStatus().Username
	playlists := make([]domain.Playlist, 0, len(resp.Playlists.Items))
	for _, p := range resp.Playlists.Items {
		if p != nil {
			playlists = append(playlists, mapWebPlaylist(*p, meID, imgSize))
		}
	}

	return domain.SearchResult{
		Tracks:    tracks,
		Albums:    albums,
		Artists:   artists,
		Playlists: playlists,
	}, nil
}
