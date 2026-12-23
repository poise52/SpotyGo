package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sync"

	"spotygo/internal/domain"
)

const (
	spotifyOEmbedURL    = "https://open.spotify.com/oembed"
	spotifyPlaylistPage = "https://open.spotify.com/playlist/"
	spotifyOwnerName    = "Spotify"
	previewConcurrency  = 4
)

var playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

var featuredPlaylists = []domain.Playlist{
	{ID: "37i9dQZF1DXcBWIGoYBM5M", Name: "Today's Top Hits"},
	{ID: "37i9dQZEVXbMDoHDwVN2tF", Name: "Top 50 - Global"},
	{ID: "37i9dQZF1DX0XUsuxWHRQd", Name: "RapCaviar"},
	{ID: "37i9dQZF1DX4dyzvuaRJ0n", Name: "mint"},
	{ID: "37i9dQZF1DWXRqgorJj26U", Name: "Rock Classics"},
	{ID: "37i9dQZF1DX10zKzsJ2jva", Name: "Viva Latino"},
	{ID: "37i9dQZF1DWWQRwui0ExPn", Name: "lofi beats"},
	{ID: "37i9dQZF1DWZeKCadgRdKQ", Name: "Deep Focus"},
	{ID: "37i9dQZF1DX4sWSpwq3LiO", Name: "Peaceful Piano"},
	{ID: "37i9dQZF1DX5Ejj0EkURtP", Name: "All Out 2010s"},
	{ID: "37i9dQZF1DX4o1oenSJRJd", Name: "All Out 2000s"},
	{ID: "37i9dQZF1DX4UtSsGT1Sbe", Name: "All Out 80s"},
}

type playlistPreview struct {
	Title        string `json:"title"`
	ThumbnailURL string `json:"thumbnail_url"`
}

func (c *Client) GetPlaylist(ctx context.Context, playlistURI string) (domain.Playlist, error) {
	id := extractID(playlistURI)
	if !playlistIDPattern.MatchString(id) {
		return domain.Playlist{}, domain.ErrInvalidURI
	}

	var resp spPlaylist
	err := c.doJSON(ctx, http.MethodGet, "/playlists/"+id, nil, &resp)
	if err == nil {
		return mapWebPlaylist(resp, c.auth.AuthStatus().Username, c.currentImageSize()), nil
	}
	if !isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
		return domain.Playlist{}, err
	}
	preview, previewErr := c.playlistPreview(ctx, id)
	if previewErr != nil {
		return domain.Playlist{}, err
	}
	return previewedPlaylist(domain.Playlist{ID: id}, preview), nil
}

func (c *Client) GetFeaturedPlaylists(ctx context.Context) ([]domain.Playlist, error) {
	out := make([]domain.Playlist, len(featuredPlaylists))
	slots := make(chan struct{}, previewConcurrency)
	var wg sync.WaitGroup
	for i, featured := range featuredPlaylists {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			preview, err := c.playlistPreview(ctx, featured.ID)
			if err != nil {
				preview = playlistPreview{}
			}
			out[i] = previewedPlaylist(featured, preview)
		})
	}
	wg.Wait()
	return out, ctx.Err()
}

func previewedPlaylist(playlist domain.Playlist, preview playlistPreview) domain.Playlist {
	playlist.URI = "spotify:playlist:" + playlist.ID
	playlist.Owner = spotifyOwnerName
	playlist.ImageURL = preview.ThumbnailURL
	if preview.Title != "" {
		playlist.Name = preview.Title
	}
	return playlist
}

func (c *Client) playlistPreview(ctx context.Context, id string) (playlistPreview, error) {
	if cached, ok := c.previews.Load(id); ok {
		return cached.(playlistPreview), nil
	}

	endpoint := c.previewURL + "?url=" + url.QueryEscape(spotifyPlaylistPage+id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return playlistPreview{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return playlistPreview{}, fmt.Errorf("load playlist preview: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return playlistPreview{}, fmt.Errorf("load playlist preview: status %d", resp.StatusCode)
	}

	var preview playlistPreview
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&preview); err != nil {
		return playlistPreview{}, fmt.Errorf("decode playlist preview: %w", err)
	}
	c.previews.Store(id, preview)
	return preview, nil
}
