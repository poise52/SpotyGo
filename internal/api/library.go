package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devgianlu/go-librespot/daemon"
	"spotygo/internal/domain"
)

func (c *Client) GetPlaylists(ctx context.Context, offset, limit int) ([]domain.Playlist, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	raw, err := c.req.Request(ctx, daemon.ApiRequestTypeLibraryPlaylists, daemon.ApiRequestDataLibraryPage{
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("fetch playlists: %w", err)
	}

	resp, ok := raw.(*daemon.ApiLibraryPlaylists)
	if !ok || resp == nil {
		return []domain.Playlist{}, nil
	}

	return mapPlaylists(resp.Items), nil
}

func (c *Client) GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (domain.TrackPage, error) {
	uri := playlistID
	if !strings.HasPrefix(uri, "spotify:") {
		uri = "spotify:playlist:" + playlistID
	}
	return c.loadContextTracks(ctx, uri, offset, limit)
}

func (c *Client) GetLikedTracks(ctx context.Context, offset, limit int) (domain.TrackPage, error) {
	status := c.req.AuthStatus()
	if !status.Authenticated || status.Username == "" {
		return domain.TrackPage{}, domain.ErrNotAuthenticated
	}

	uri := fmt.Sprintf("spotify:user:%s:collection", status.Username)
	return c.loadContextTracks(ctx, uri, offset, limit)
}

func (c *Client) GetLibraryAlbums(ctx context.Context, offset, limit int) ([]domain.Album, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	raw, err := c.req.Request(ctx, daemon.ApiRequestTypeLibraryAlbums, daemon.ApiRequestDataLibraryPage{
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("fetch library albums: %w", err)
	}

	resp, ok := raw.(*daemon.ApiLibraryAlbums)
	if !ok || resp == nil {
		return []domain.Album{}, nil
	}

	return mapAlbums(resp.Items), nil
}

func (c *Client) GetLibraryArtists(ctx context.Context, offset, limit int) ([]domain.Artist, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	raw, err := c.req.Request(ctx, daemon.ApiRequestTypeLibraryArtists, daemon.ApiRequestDataLibraryPage{
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("fetch library artists: %w", err)
	}

	resp, ok := raw.(*daemon.ApiLibraryArtists)
	if !ok || resp == nil {
		return []domain.Artist{}, nil
	}

	return mapArtists(resp.Items), nil
}

func (c *Client) GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) (domain.TrackPage, error) {
	uri := strings.TrimSpace(albumURI)
	if uri == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if !strings.HasPrefix(uri, "spotify:") {
		uri = "spotify:album:" + uri
	}
	return c.loadContextTracks(ctx, uri, offset, limit)
}

func (c *Client) GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (domain.TrackPage, error) {
	uri := strings.TrimSpace(artistURI)
	if uri == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if !strings.HasPrefix(uri, "spotify:") {
		uri = "spotify:artist:" + uri
	}
	return c.loadContextTracks(ctx, uri, offset, limit)
}

func (c *Client) GetContextTracks(ctx context.Context, contextURI string, offset, limit int) (domain.TrackPage, error) {
	uri := strings.TrimSpace(contextURI)
	if uri == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	return c.loadContextTracks(ctx, uri, offset, limit)
}

func (c *Client) GetTrackRadio(ctx context.Context, trackURI string, offset, limit int) (domain.TrackPage, error) {
	trimmed := strings.TrimSpace(trackURI)
	id := extractID(trimmed)
	if id == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	return c.loadContextTracks(ctx, "spotify:station:track:"+id, offset, limit)
}

func (c *Client) AddTrackToPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	plURI := strings.TrimSpace(playlistURI)
	if plURI == "" {
		return domain.ErrInvalidURI
	}
	if !strings.HasPrefix(plURI, "spotify:") {
		plURI = "spotify:playlist:" + plURI
	}
	tURI := strings.TrimSpace(trackURI)
	if !strings.HasPrefix(tURI, "spotify:track:") {
		return domain.ErrInvalidURI
	}

	_, err := c.req.Request(ctx, daemon.ApiRequestTypePlaylistAddTracks, daemon.ApiPlaylistAddTracks{
		PlaylistUri: plURI,
		Uris:        []string{tURI},
	})
	if err != nil {
		return fmt.Errorf("add track to playlist: %w", err)
	}
	return nil
}

func (c *Client) RemoveTrackFromPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	plURI := strings.TrimSpace(playlistURI)
	if plURI == "" {
		return domain.ErrInvalidURI
	}
	if !strings.HasPrefix(plURI, "spotify:") {
		plURI = "spotify:playlist:" + plURI
	}
	tURI := strings.TrimSpace(trackURI)
	if !strings.HasPrefix(tURI, "spotify:track:") {
		return domain.ErrInvalidURI
	}

	_, err := c.req.Request(ctx, daemon.ApiRequestTypePlaylistRemoveTrack, daemon.ApiPlaylistRemoveTrack{
		PlaylistUri: plURI,
		Uri:         tURI,
	})
	if err != nil {
		return fmt.Errorf("remove track from playlist: %w", err)
	}
	return nil
}

func (c *Client) GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error) {
	result := make(map[string]bool, len(uris))
	unique := make([]string, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))

	for _, rawURI := range uris {
		uri := strings.TrimSpace(rawURI)
		if !strings.HasPrefix(uri, "spotify:track:") {
			continue
		}
		if _, ok := seen[uri]; ok {
			continue
		}
		seen[uri] = struct{}{}
		unique = append(unique, uri)
	}

	if len(unique) == 0 {
		return result, nil
	}

	const batchSize = 50
	for start := 0; start < len(unique); start += batchSize {
		end := min(start+batchSize, len(unique))
		batch := unique[start:end]

		raw, err := c.req.Request(ctx, daemon.ApiRequestTypeGetLiked, batch)
		if err != nil {
			return nil, fmt.Errorf("fetch liked states: %w", err)
		}

		resp, ok := raw.(*daemon.ApiLikedStates)
		if !ok || resp == nil {
			continue
		}
		for _, item := range resp.Items {
			result[item.Uri] = item.Liked
		}
	}

	return result, nil
}

func (c *Client) SetLiked(ctx context.Context, uri string, liked bool) error {
	trimmed := strings.TrimSpace(uri)
	if !strings.HasPrefix(trimmed, "spotify:track:") {
		return domain.ErrInvalidURI
	}

	_, err := c.req.Request(ctx, daemon.ApiRequestTypeSetLiked, daemon.ApiSetLiked{
		Uris:  []string{trimmed},
		Liked: liked,
	})
	if err != nil {
		return fmt.Errorf("set liked state: %w", err)
	}
	return nil
}

func (c *Client) GetConnectDevices(ctx context.Context) ([]domain.ConnectDevice, error) {
	raw, err := c.req.Request(ctx, daemon.ApiRequestTypeConnectDevices, nil)
	if err != nil {
		if errors.Is(err, daemon.ErrNotFound) {
			return []domain.ConnectDevice{}, nil
		}
		return nil, fmt.Errorf("fetch connect devices: %w", err)
	}

	resp, ok := raw.(*daemon.ApiConnectDevices)
	if !ok || resp == nil {
		return []domain.ConnectDevice{}, nil
	}

	return mapConnectDevices(resp.Devices), nil
}

func (c *Client) TransferPlayback(ctx context.Context, deviceID string) error {
	trimmed := strings.TrimSpace(deviceID)
	if trimmed == "" {
		return errors.New("device id is required")
	}

	_, err := c.req.Request(ctx, daemon.ApiRequestTypeConnectTransfer, daemon.ApiConnectTransfer{
		DeviceId: trimmed,
	})
	if err != nil {
		return fmt.Errorf("transfer playback: %w", err)
	}
	return nil
}

func (c *Client) loadContextTracks(ctx context.Context, contextURI string, offset, limit int) (domain.TrackPage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	waitCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var latest *daemon.ApiContextTracks
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	for {
		raw, err := c.req.Request(waitCtx, daemon.ApiRequestTypeContextTracks, daemon.ApiRequestDataContextTracks{
			Uri: contextURI,
		})
		if err != nil {
			if latest != nil {
				break
			}
			return domain.TrackPage{}, fmt.Errorf("fetch context tracks: %w", err)
		}

		if resp, ok := raw.(*daemon.ApiContextTracks); ok && resp != nil {
			latest = resp
			if resp.Ready && pageResolved(resp, offset, limit) {
				break
			}
		}

		select {
		case <-waitCtx.Done():
			return buildTrackPage(latest, offset, limit), nil
		case <-ticker.C:
		}
	}

	return buildTrackPage(latest, offset, limit), nil
}

func pageResolved(resp *daemon.ApiContextTracks, offset, limit int) bool {
	if len(resp.Tracks) == 0 || offset >= len(resp.Tracks) {
		return true
	}
	end := min(offset+limit, len(resp.Tracks))
	for _, item := range resp.Tracks[offset:end] {
		if item.Track == nil {
			return false
		}
	}
	return true
}

func buildTrackPage(resp *daemon.ApiContextTracks, offset, limit int) domain.TrackPage {
	if resp == nil || len(resp.Tracks) == 0 || offset >= len(resp.Tracks) {
		return domain.TrackPage{Items: []domain.Track{}, Offset: offset, Limit: limit}
	}

	end := min(offset+limit, len(resp.Tracks))
	items := make([]domain.Track, 0, end-offset)

	for _, entry := range resp.Tracks[offset:end] {
		if !strings.HasPrefix(entry.Uri, "spotify:track:") {
			continue
		}
		if entry.Track != nil {
			items = append(items, mapApiTrack(entry.Track))
		} else {
			items = append(items, domain.Track{
				ID:   extractID(entry.Uri),
				URI:  entry.Uri,
				Name: "Загрузка...",
			})
		}
	}

	return domain.TrackPage{
		Items:  items,
		Total:  resp.Length,
		Offset: offset,
		Limit:  limit,
	}
}
