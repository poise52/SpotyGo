package api

import (
	"context"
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
