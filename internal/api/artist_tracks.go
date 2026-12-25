package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"spotygo/internal/domain"
)

const (
	artistAlbumLimit  = 10
	artistAlbumsShown = 4
)

func (c *Client) GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (domain.TrackPage, error) {
	artistID := extractID(artistURI)
	if artistID == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	offset = max(0, offset)

	var (
		wg                   sync.WaitGroup
		own, others, albums  []domain.Track
		searchErr, albumsErr error
	)
	wg.Go(func() { own, others, searchErr = c.searchArtistTracks(ctx, artistID) })
	wg.Go(func() { albums, albumsErr = c.artistAlbumTracks(ctx, artistID) })
	wg.Wait()

	tracks := uniqueTracks(slices.Concat(own, albums, others))
	if err := errors.Join(searchErr, albumsErr); err != nil && len(tracks) == 0 {
		return domain.TrackPage{}, err
	}
	total := len(tracks)
	return domain.TrackPage{
		Items:  tracks[min(offset, total):min(offset+limit, total)],
		Total:  total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) searchArtistTracks(ctx context.Context, artistID string) (own, others []domain.Track, err error) {
	artist, err := c.GetArtist(ctx, artistID)
	name := strings.TrimSpace(artist.Name)
	if err != nil || name == "" {
		return nil, nil, err
	}
	query := url.QueryEscape(fmt.Sprintf("artist:%q", name))
	found, err := lookUp[searchAPIResp](ctx, c, "/search?q="+query+"&type=track&limit=10")
	if err != nil {
		return nil, nil, err
	}
	for _, track := range c.mapPlayable(found.Tracks.Items, nil) {
		if slices.ContainsFunc(track.Artists, func(author domain.Artist) bool { return author.ID == artistID }) {
			own = append(own, track)
		} else {
			others = append(others, track)
		}
	}
	return own, others, nil
}

func (c *Client) artistAlbumTracks(ctx context.Context, artistID string) ([]domain.Track, error) {
	albums, err := c.GetArtistAlbums(ctx, artistID, artistAlbumLimit)
	if err != nil {
		return nil, err
	}
	albums = slices.DeleteFunc(albums, func(album domain.Album) bool { return album.ID == "" })
	albums = albums[:min(len(albums), artistAlbumsShown)]

	var wg sync.WaitGroup
	tracks, failures := make([][]domain.Track, len(albums)), make([]error, len(albums))
	for i, album := range albums {
		wg.Go(func() {
			endpoint := fmt.Sprintf("/albums/%s/tracks?limit=10", url.PathEscape(album.ID))
			page, err := lookUp[albumTracksResp](ctx, c, endpoint)
			tracks[i], failures[i] = c.mapPlayable(page.Items, &album), err
		})
	}
	wg.Wait()
	return slices.Concat(tracks...), errors.Join(failures...)
}

func (c *Client) mapPlayable(raw []spTrack, album *domain.Album) []domain.Track {
	imgSize := c.currentImageSize()
	tracks := make([]domain.Track, 0, len(raw))
	for _, item := range raw {
		if !item.IsLocal && strings.HasPrefix(item.URI, trackURIPrefix) {
			tracks = append(tracks, mapWebTrack(item, album, imgSize))
		}
	}
	return tracks
}

func uniqueTracks(tracks []domain.Track) []domain.Track {
	seen := make(map[string]struct{}, 2*len(tracks))
	unique := make([]domain.Track, 0, len(tracks))
	for _, track := range tracks {
		name := strings.ToLower(strings.TrimSpace(track.Name))
		_, repeatedURI := seen[track.URI]
		_, repeatedName := seen[name]
		if repeatedURI || name != "" && repeatedName {
			continue
		}
		seen[track.URI], seen[name] = struct{}{}, struct{}{}
		unique = append(unique, track)
	}
	return unique
}
