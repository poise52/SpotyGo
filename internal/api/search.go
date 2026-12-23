package api

import (
	"context"
	"strings"
	"sync"

	"github.com/devgianlu/go-librespot/daemon"
	"spotygo/internal/domain"
)

func (c *Client) Search(ctx context.Context, query string, limit int) (domain.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return domain.SearchResult{
			Tracks:  []domain.Track{},
			Albums:  []domain.Album{},
			Artists: []domain.Artist{},
		}, nil
	}

	if limit <= 0 || limit > 25 {
		limit = 10
	}

	reqData := daemon.ApiRequestDataSearch{
		Query:  query,
		Offset: 0,
		Limit:  limit,
	}

	result := domain.SearchResult{
		Tracks:  []domain.Track{},
		Albums:  []domain.Album{},
		Artists: []domain.Artist{},
	}

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)

	setErr := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}

	wg.Add(3)

	go func() {
		defer wg.Done()
		raw, err := c.req.Request(ctx, daemon.ApiRequestTypeSearchTracks, reqData)
		if err != nil {
			setErr(err)
			return
		}
		if resp, ok := raw.(*daemon.ApiSearchTracks); ok && resp != nil {
			tracks := make([]domain.Track, 0, len(resp.Items))
			for _, item := range resp.Items {
				if strings.HasPrefix(item.Uri, "spotify:track:") {
					tracks = append(tracks, mapSearchTrack(item))
				}
			}
			mu.Lock()
			result.Tracks = tracks
			mu.Unlock()
		}
	}()

	go func() {
		defer wg.Done()
		raw, err := c.req.Request(ctx, daemon.ApiRequestTypeSearchAlbums, reqData)
		if err != nil {
			setErr(err)
			return
		}
		if resp, ok := raw.(*daemon.ApiSearchAlbums); ok && resp != nil {
			albums := make([]domain.Album, 0, len(resp.Items))
			for _, item := range resp.Items {
				albums = append(albums, mapAlbum(item))
			}
			mu.Lock()
			result.Albums = albums
			mu.Unlock()
		}
	}()

	go func() {
		defer wg.Done()
		raw, err := c.req.Request(ctx, daemon.ApiRequestTypeSearchArtists, reqData)
		if err != nil {
			setErr(err)
			return
		}
		if resp, ok := raw.(*daemon.ApiSearchArtists); ok && resp != nil {
			artists := make([]domain.Artist, 0, len(resp.Items))
			for _, item := range resp.Items {
				artists = append(artists, mapArtist(item))
			}
			mu.Lock()
			result.Artists = artists
			mu.Unlock()
		}
	}()

	wg.Wait()

	if len(result.Tracks) == 0 && len(result.Albums) == 0 && len(result.Artists) == 0 && firstErr != nil {
		return result, firstErr
	}
	return result, nil
}
