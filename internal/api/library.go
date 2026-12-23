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

type playlistsPageResp struct {
	Items []spPlaylist `json:"items"`
	Total int          `json:"total"`
}

type playlistTracksResp struct {
	Items []struct {
		Item  *spTrack `json:"item"`
		Track *spTrack `json:"track"`
	} `json:"items"`
	Total int `json:"total"`
}

type savedAlbumsResp struct {
	Items []struct {
		Album spAlbum `json:"album"`
	} `json:"items"`
	Total int `json:"total"`
}

type followedArtistsResp struct {
	Artists struct {
		Items []spArtist `json:"items"`
		Total int        `json:"total"`
	} `json:"artists"`
}

type artistAlbumsResp struct {
	Items []spAlbum `json:"items"`
	Total int       `json:"total"`
}

type albumFullResp struct {
	spAlbum
	Tracks struct {
		Items []spTrack `json:"items"`
		Total int       `json:"total"`
	} `json:"tracks"`
}

type albumTracksResp struct {
	Items []spTrack `json:"items"`
	Total int       `json:"total"`
}

type recentlyPlayedResp struct {
	Items []struct {
		Track spTrack `json:"track"`
	} `json:"items"`
}

type playerQueueResp struct {
	Queue []spTrack `json:"queue"`
}

type connectDevicesResp struct {
	Devices []spDevice `json:"devices"`
}

func (c *Client) GetPlaylists(ctx context.Context, offset, limit int) ([]domain.Playlist, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var resp playlistsPageResp
	endpoint := fmt.Sprintf("/me/playlists?offset=%d&limit=%d", offset, limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}

	meID := c.auth.AuthStatus().Username
	imgSize := c.currentImageSize()
	out := make([]domain.Playlist, 0, len(resp.Items))
	for _, p := range resp.Items {
		out = append(out, mapWebPlaylist(p, meID, imgSize))
	}
	return out, nil
}

func (c *Client) GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (domain.TrackPage, error) {
	id := extractID(playlistID)
	if id == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var resp playlistTracksResp
	endpoint := fmt.Sprintf("/playlists/%s/items?offset=%d&limit=%d", url.PathEscape(id), offset, limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		if !isHTTPStatus(err, http.StatusNotFound) {
			return domain.TrackPage{}, err
		}
		legacyEndpoint := fmt.Sprintf("/playlists/%s/tracks?offset=%d&limit=%d", url.PathEscape(id), offset, limit)
		if legacyErr := c.doJSON(ctx, http.MethodGet, legacyEndpoint, nil, &resp); legacyErr != nil {
			return domain.TrackPage{}, legacyErr
		}
	}

	imgSize := c.currentImageSize()
	items := make([]domain.Track, 0, len(resp.Items))
	for _, entry := range resp.Items {
		track := entry.Item
		if track == nil {
			track = entry.Track
		}
		if track == nil || track.IsLocal || !strings.HasPrefix(track.URI, "spotify:track:") {
			continue
		}
		items = append(items, mapWebTrack(*track, nil, imgSize))
	}

	return domain.TrackPage{
		Items:  items,
		Total:  resp.Total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) GetLikedTracks(ctx context.Context, offset, limit int) (domain.TrackPage, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var resp playlistTracksResp
	endpoint := fmt.Sprintf("/me/tracks?offset=%d&limit=%d", offset, limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return domain.TrackPage{}, err
	}

	imgSize := c.currentImageSize()
	items := make([]domain.Track, 0, len(resp.Items))
	for _, entry := range resp.Items {
		track := entry.Item
		if track == nil {
			track = entry.Track
		}
		if track == nil || track.IsLocal || !strings.HasPrefix(track.URI, "spotify:track:") {
			continue
		}
		items = append(items, mapWebTrack(*track, nil, imgSize))
	}

	if len(items) > 0 {
		c.likedMu.Lock()
		for _, t := range items {
			c.likedCache[t.URI] = true
		}
		c.likedMu.Unlock()
	}

	return domain.TrackPage{
		Items:  items,
		Total:  resp.Total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) GetLibraryAlbums(ctx context.Context, offset, limit int) ([]domain.Album, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var resp savedAlbumsResp
	endpoint := fmt.Sprintf("/me/albums?offset=%d&limit=%d", offset, limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}

	imgSize := c.currentImageSize()
	out := make([]domain.Album, 0, len(resp.Items))
	for _, item := range resp.Items {
		out = append(out, mapWebAlbum(item.Album, imgSize))
	}
	return out, nil
}

func (c *Client) GetLibraryArtists(ctx context.Context, offset, limit int) ([]domain.Artist, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset > 0 {
		return []domain.Artist{}, nil
	}

	var resp followedArtistsResp
	endpoint := fmt.Sprintf("/me/following?type=artist&limit=%d", limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}

	imgSize := c.currentImageSize()
	return mapWebArtists(resp.Artists.Items, imgSize), nil
}

func (c *Client) GetArtist(ctx context.Context, artistURI string) (domain.Artist, error) {
	id := extractID(artistURI)
	if id == "" {
		return domain.Artist{}, domain.ErrInvalidURI
	}

	var resp spArtist
	if err := c.doJSON(ctx, http.MethodGet, "/artists/"+url.PathEscape(id), nil, &resp); err != nil {
		return domain.Artist{}, err
	}
	return mapWebArtist(resp, c.currentImageSize()), nil
}

func (c *Client) GetArtistAlbums(ctx context.Context, artistURI string, limit int) ([]domain.Album, error) {
	id := extractID(artistURI)
	if id == "" {
		return nil, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 10 {
		limit = 10
	}

	var resp artistAlbumsResp
	endpoint := fmt.Sprintf("/artists/%s/albums?include_groups=album,single&limit=%d", url.PathEscape(id), limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}

	imgSize := c.currentImageSize()
	seen := make(map[string]struct{}, len(resp.Items))
	out := make([]domain.Album, 0, len(resp.Items))
	for _, raw := range resp.Items {
		album := mapWebAlbum(raw, imgSize)
		key := fmt.Sprintf("%s|%d", strings.ToLower(strings.TrimSpace(album.Name)), album.Year)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, album)
	}
	return out, nil
}

func (c *Client) GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) (domain.TrackPage, error) {
	id := extractID(albumURI)
	if id == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var full albumFullResp
	if err := c.doJSON(ctx, http.MethodGet, "/albums/"+url.PathEscape(id), nil, &full); err != nil {
		return domain.TrackPage{}, err
	}

	imgSize := c.currentImageSize()
	albumMeta := mapWebAlbum(full.spAlbum, imgSize)

	rawTracks := full.Tracks.Items
	total := full.Tracks.Total
	if offset > 0 || len(rawTracks) == 0 {
		var page albumTracksResp
		endpoint := fmt.Sprintf("/albums/%s/tracks?offset=%d&limit=%d", url.PathEscape(id), offset, limit)
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &page); err != nil {
			return domain.TrackPage{}, err
		}
		rawTracks = page.Items
		total = page.Total
	} else if len(rawTracks) > limit {
		rawTracks = rawTracks[:limit]
	}

	items := make([]domain.Track, 0, len(rawTracks))
	for _, t := range rawTracks {
		if t.IsLocal {
			continue
		}
		items = append(items, mapWebTrack(t, &albumMeta, imgSize))
	}

	return domain.TrackPage{
		Items:  items,
		Total:  total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (domain.TrackPage, error) {
	artistID := extractID(artistURI)
	if artistID == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var (
		wg        sync.WaitGroup
		artist    domain.Artist
		artistErr error
		albums    []domain.Album
		albumsErr error
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		artist, artistErr = c.GetArtist(ctx, artistID)
	}()
	go func() {
		defer wg.Done()
		albums, albumsErr = c.GetArtistAlbums(ctx, artistID, 10)
	}()
	wg.Wait()

	if artistErr != nil && albumsErr != nil {
		return domain.TrackPage{}, artistErr
	}

	imgSize := c.currentImageSize()
	primarySearch := make([]domain.Track, 0, 10)
	secondarySearch := make([]domain.Track, 0, 10)
	albumTracks := make([]domain.Track, 0, 40)

	var fetchWG sync.WaitGroup
	if name := strings.TrimSpace(artist.Name); name != "" {
		fetchWG.Add(1)
		go func() {
			defer fetchWG.Done()
			var searchResp searchAPIResp
			query := fmt.Sprintf("artist:\"%s\"", name)
			endpoint := "/search?q=" + url.QueryEscape(query) + "&type=track&limit=10"
			if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &searchResp); err != nil {
				return
			}
			for _, raw := range searchResp.Tracks.Items {
				if raw.IsLocal || !strings.HasPrefix(raw.URI, "spotify:track:") {
					continue
				}
				track := mapWebTrack(raw, nil, imgSize)
				matched := false
				for _, a := range track.Artists {
					if a.ID == artistID {
						matched = true
						break
					}
				}
				if matched {
					primarySearch = append(primarySearch, track)
				} else {
					secondarySearch = append(secondarySearch, track)
				}
			}
		}()
	}

	maxAlbums := min(4, len(albums))
	if maxAlbums > 0 {
		albumBuckets := make([][]domain.Track, maxAlbums)
		var albumWG sync.WaitGroup
		sem := make(chan struct{}, 2)
		for i := 0; i < maxAlbums; i++ {
			albumMeta := albums[i]
			if albumMeta.ID == "" {
				continue
			}
			albumWG.Add(1)
			go func(idx int, meta domain.Album) {
				defer albumWG.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				var page albumTracksResp
				endpoint := fmt.Sprintf("/albums/%s/tracks?limit=10", url.PathEscape(meta.ID))
				if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &page); err != nil {
					return
				}
				bucket := make([]domain.Track, 0, len(page.Items))
				for _, raw := range page.Items {
					if raw.IsLocal || !strings.HasPrefix(raw.URI, "spotify:track:") {
						continue
					}
					bucket = append(bucket, mapWebTrack(raw, &meta, imgSize))
				}
				albumBuckets[idx] = bucket
			}(i, albumMeta)
		}
		albumWG.Wait()
		for _, bucket := range albumBuckets {
			albumTracks = append(albumTracks, bucket...)
		}
	}

	fetchWG.Wait()

	seenURI := make(map[string]struct{}, 60)
	seenName := make(map[string]struct{}, 60)
	merged := make([]domain.Track, 0, 60)
	appendUnique := func(tracks []domain.Track) {
		for _, t := range tracks {
			if t.URI == "" {
				continue
			}
			if _, ok := seenURI[t.URI]; ok {
				continue
			}
			normName := strings.ToLower(strings.TrimSpace(t.Name))
			if normName != "" {
				if _, ok := seenName[normName]; ok {
					continue
				}
				seenName[normName] = struct{}{}
			}
			seenURI[t.URI] = struct{}{}
			merged = append(merged, t)
		}
	}

	appendUnique(primarySearch)
	appendUnique(albumTracks)
	appendUnique(secondarySearch)

	total := len(merged)
	if offset >= total {
		return domain.TrackPage{Items: []domain.Track{}, Total: total, Offset: offset, Limit: limit}, nil
	}
	end := min(offset+limit, total)
	return domain.TrackPage{
		Items:  merged[offset:end],
		Total:  total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) GetRecentlyPlayed(ctx context.Context, limit int) ([]domain.Track, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}

	var resp recentlyPlayedResp
	endpoint := fmt.Sprintf("/me/player/recently-played?limit=%d", limit)
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}

	imgSize := c.currentImageSize()
	seen := make(map[string]struct{}, len(resp.Items))
	out := make([]domain.Track, 0, len(resp.Items))
	for _, item := range resp.Items {
		if item.Track.IsLocal || !strings.HasPrefix(item.Track.URI, "spotify:track:") {
			continue
		}
		if _, ok := seen[item.Track.URI]; ok {
			continue
		}
		seen[item.Track.URI] = struct{}{}
		out = append(out, mapWebTrack(item.Track, nil, imgSize))
	}
	return out, nil
}

func (c *Client) GetPlayerQueue(ctx context.Context) ([]domain.Track, error) {
	var resp playerQueueResp
	if err := c.doJSON(ctx, http.MethodGet, "/me/player/queue", nil, &resp); err != nil {
		return nil, err
	}

	imgSize := c.currentImageSize()
	out := make([]domain.Track, 0, len(resp.Queue))
	for _, raw := range resp.Queue {
		if raw.IsLocal || !strings.HasPrefix(raw.URI, "spotify:track:") {
			continue
		}
		out = append(out, mapWebTrack(raw, nil, imgSize))
	}
	return out, nil
}

func (c *Client) GetContextTracks(ctx context.Context, contextURI string, offset, limit int) (domain.TrackPage, error) {
	uri := strings.TrimSpace(contextURI)
	if uri == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	switch {
	case strings.HasPrefix(uri, "spotify:playlist:"):
		return c.GetPlaylistTracks(ctx, uri, offset, limit)
	case strings.HasPrefix(uri, "spotify:album:"):
		return c.GetAlbumTracks(ctx, uri, offset, limit)
	case strings.HasPrefix(uri, "spotify:artist:"):
		return c.GetArtistTracks(ctx, uri, offset, limit)
	case strings.HasPrefix(uri, "spotify:user:") && strings.HasSuffix(uri, ":collection"),
		uri == "spotify:collection:tracks":
		return c.GetLikedTracks(ctx, offset, limit)
	default:
		return domain.TrackPage{Items: []domain.Track{}, Offset: offset, Limit: limit}, nil
	}
}

func (c *Client) GetTrackRadio(ctx context.Context, trackURI string, offset, limit int) (domain.TrackPage, error) {
	id := extractID(trackURI)
	if id == "" {
		return domain.TrackPage{}, domain.ErrInvalidURI
	}
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}

	var seed spTrack
	if err := c.doJSON(ctx, http.MethodGet, "/tracks/"+url.PathEscape(id), nil, &seed); err != nil {
		return domain.TrackPage{}, err
	}

	imgSize := c.currentImageSize()
	seen := map[string]struct{}{seed.URI: {}}
	combined := make([]domain.Track, 0, 30)

	appendUnique := func(tracks []domain.Track) {
		for _, t := range tracks {
			if t.URI == "" {
				continue
			}
			if _, exists := seen[t.URI]; exists {
				continue
			}
			seen[t.URI] = struct{}{}
			combined = append(combined, t)
		}
	}

	if len(seed.Artists) > 0 && seed.Artists[0].ID != "" {
		if top, err := c.GetArtistTracks(ctx, seed.Artists[0].ID, 0, 20); err == nil {
			appendUnique(top.Items)
		}
	}

	queryParts := make([]string, 0, 2)
	if len(seed.Artists) > 0 && strings.TrimSpace(seed.Artists[0].Name) != "" {
		queryParts = append(queryParts, seed.Artists[0].Name)
	} else if strings.TrimSpace(seed.Name) != "" {
		queryParts = append(queryParts, seed.Name)
	}

	if len(queryParts) > 0 {
		var searchResp searchAPIResp
		endpoint := "/search?q=" + url.QueryEscape(strings.Join(queryParts, " ")) + "&type=track&limit=10"
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &searchResp); err == nil {
			searched := make([]domain.Track, 0, len(searchResp.Tracks.Items))
			for _, t := range searchResp.Tracks.Items {
				if !t.IsLocal && strings.HasPrefix(t.URI, "spotify:track:") {
					searched = append(searched, mapWebTrack(t, nil, imgSize))
				}
			}
			appendUnique(searched)
		}
	}

	total := len(combined)
	if offset >= total {
		return domain.TrackPage{Items: []domain.Track{}, Total: total, Offset: offset, Limit: limit}, nil
	}
	end := min(offset+limit, total)
	return domain.TrackPage{
		Items:  combined[offset:end],
		Total:  total,
		Offset: offset,
		Limit:  limit,
	}, nil
}

func (c *Client) warmLikedCache(ctx context.Context) {
	c.likedMu.RLock()
	warmed := c.likedWarmed
	c.likedMu.RUnlock()
	if warmed {
		return
	}

	for page := 0; page < 4; page++ {
		res, err := c.GetLikedTracks(ctx, page*50, 50)
		if err != nil {
			break
		}
		if len(res.Items) < 50 || (res.Total > 0 && (page+1)*50 >= res.Total) {
			break
		}
	}

	c.likedMu.Lock()
	c.likedWarmed = true
	c.likedMu.Unlock()
}

func (c *Client) GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error) {
	result := make(map[string]bool, len(uris))
	uniqueURIs := make([]string, 0, len(uris))
	uniqueIDs := make([]string, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))

	for _, rawURI := range uris {
		uri := strings.TrimSpace(rawURI)
		if !strings.HasPrefix(uri, "spotify:track:") {
			continue
		}
		id := extractID(uri)
		if id == "" {
			continue
		}
		if _, ok := seen[uri]; ok {
			continue
		}
		seen[uri] = struct{}{}
		uniqueURIs = append(uniqueURIs, uri)
		uniqueIDs = append(uniqueIDs, id)
	}

	if len(uniqueURIs) == 0 {
		return result, nil
	}

	const batchSize = 20
	useLegacy := false
	useCacheOnly := false

	for start := 0; start < len(uniqueURIs); start += batchSize {
		end := min(start+batchSize, len(uniqueURIs))
		batchURIs := uniqueURIs[start:end]
		batchIDs := uniqueIDs[start:end]

		var flags []bool
		if !useLegacy && !useCacheOnly {
			endpoint := "/me/library/contains?uris=" + url.QueryEscape(strings.Join(batchURIs, ","))
			err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &flags)
			if err != nil {
				if isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
					useLegacy = true
				} else {
					return nil, err
				}
			}
		}

		if useLegacy && !useCacheOnly {
			endpoint := "/me/tracks/contains?ids=" + url.QueryEscape(strings.Join(batchIDs, ","))
			err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &flags)
			if err != nil {
				if isHTTPStatus(err, http.StatusForbidden, http.StatusNotFound) {
					useCacheOnly = true
				} else {
					return nil, err
				}
			}
		}

		if useCacheOnly {
			c.warmLikedCache(ctx)
			c.likedMu.RLock()
			for _, u := range uniqueURIs {
				result[u] = c.likedCache[u]
			}
			c.likedMu.RUnlock()
			return result, nil
		}

		c.likedMu.Lock()
		for i, liked := range flags {
			if i < len(batchURIs) {
				u := batchURIs[i]
				result[u] = liked
				c.likedCache[u] = liked
			}
		}
		c.likedMu.Unlock()
	}

	return result, nil
}

func (c *Client) SetLiked(ctx context.Context, uri string, liked bool) error {
	trimmed := strings.TrimSpace(uri)
	if !strings.HasPrefix(trimmed, "spotify:track:") {
		return domain.ErrInvalidURI
	}
	id := extractID(trimmed)
	if id == "" {
		return domain.ErrInvalidURI
	}

	method := http.MethodDelete
	if liked {
		method = http.MethodPut
	}

	endpoint := "/me/library?uris=" + url.QueryEscape(trimmed)
	err := c.doJSON(ctx, method, endpoint, nil, nil)
	if err != nil {
		if !isHTTPStatus(err, http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound) {
			return err
		}
		legacyEndpoint := "/me/tracks?ids=" + url.QueryEscape(id)
		if legacyErr := c.doJSON(ctx, method, legacyEndpoint, nil, nil); legacyErr != nil {
			return legacyErr
		}
	}

	c.likedMu.Lock()
	c.likedCache[trimmed] = liked
	c.likedMu.Unlock()
	return nil
}

func (c *Client) AddTrackToPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	plID := extractID(playlistURI)
	if plID == "" {
		return domain.ErrInvalidURI
	}
	tURI := strings.TrimSpace(trackURI)
	if !strings.HasPrefix(tURI, "spotify:track:") {
		return domain.ErrInvalidURI
	}

	payload := map[string][]string{"uris": {tURI}}
	endpoint := fmt.Sprintf("/playlists/%s/items", url.PathEscape(plID))
	err := c.doJSON(ctx, http.MethodPost, endpoint, payload, nil)
	if err != nil && isHTTPStatus(err, http.StatusNotFound) {
		legacyEndpoint := fmt.Sprintf("/playlists/%s/tracks", url.PathEscape(plID))
		return c.doJSON(ctx, http.MethodPost, legacyEndpoint, payload, nil)
	}
	return err
}

func (c *Client) RemoveTrackFromPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	plID := extractID(playlistURI)
	if plID == "" {
		return domain.ErrInvalidURI
	}
	tURI := strings.TrimSpace(trackURI)
	if !strings.HasPrefix(tURI, "spotify:track:") {
		return domain.ErrInvalidURI
	}

	endpoint := fmt.Sprintf("/playlists/%s/items", url.PathEscape(plID))
	body := map[string]any{"items": []map[string]string{{"uri": tURI}}}
	err := c.doJSON(ctx, http.MethodDelete, endpoint, body, nil)
	if err != nil && isHTTPStatus(err, http.StatusNotFound) {
		legacyEndpoint := fmt.Sprintf("/playlists/%s/tracks", url.PathEscape(plID))
		legacyBody := map[string]any{"tracks": []map[string]string{{"uri": tURI}}}
		return c.doJSON(ctx, http.MethodDelete, legacyEndpoint, legacyBody, nil)
	}
	return err
}

func (c *Client) StartPlayback(ctx context.Context, contextURI string, uris []string, offsetURI string, positionMs int64, preferredDevice string) error {
	ctxURI := strings.TrimSpace(contextURI)
	offURI := strings.TrimSpace(offsetURI)
	body := make(map[string]any, 4)
	if positionMs > 0 {
		body["position_ms"] = positionMs
	}

	if len(uris) > 0 {
		cleanURIs := make([]string, 0, len(uris))
		hasOffset := false
		for _, raw := range uris {
			u := strings.TrimSpace(raw)
			if !strings.HasPrefix(u, "spotify:track:") {
				continue
			}
			cleanURIs = append(cleanURIs, u)
			if u == offURI {
				hasOffset = true
			}
		}
		if len(cleanURIs) == 0 {
			return domain.ErrInvalidURI
		}
		body["uris"] = cleanURIs
		if hasOffset {
			body["offset"] = map[string]string{"uri": offURI}
		}
	} else if ctxURI != "" {
		body["context_uri"] = ctxURI
		if strings.HasPrefix(offURI, "spotify:track:") {
			body["offset"] = map[string]string{"uri": offURI}
		}
	} else if offURI != "" {
		body["uris"] = []string{offURI}
	} else {
		return domain.ErrInvalidURI
	}

	err := c.doJSON(ctx, http.MethodPut, "/me/player/play", body, nil)
	if err == nil || !isHTTPStatus(err, http.StatusNotFound) {
		return err
	}

	devices, devErr := c.GetConnectDevices(ctx)
	if devErr != nil || len(devices) == 0 {
		return err
	}

	targetID := ""
	pref := strings.TrimSpace(preferredDevice)
	if pref != "" {
		for _, d := range devices {
			if d.ID != "" && strings.EqualFold(strings.TrimSpace(d.Name), pref) {
				targetID = d.ID
				break
			}
		}
	}
	if targetID == "" {
		for _, d := range devices {
			if d.ID != "" && d.IsActive {
				targetID = d.ID
				break
			}
		}
	}
	if targetID == "" {
		for _, d := range devices {
			if d.ID != "" {
				targetID = d.ID
				break
			}
		}
	}
	if targetID == "" {
		return err
	}

	return c.doJSON(ctx, http.MethodPut, "/me/player/play?device_id="+url.QueryEscape(targetID), body, nil)
}

func (c *Client) GetConnectDevices(ctx context.Context) ([]domain.ConnectDevice, error) {
	var resp connectDevicesResp
	if err := c.doJSON(ctx, http.MethodGet, "/me/player/devices", nil, &resp); err != nil {
		return nil, err
	}
	return mapWebDevices(resp.Devices), nil
}

func (c *Client) TransferPlayback(ctx context.Context, deviceID string) error {
	trimmed := strings.TrimSpace(deviceID)
	if trimmed == "" {
		return errors.New("device id is required")
	}
	body := map[string]any{
		"device_ids": []string{trimmed},
		"play":       false,
	}
	return c.doJSON(ctx, http.MethodPut, "/me/player", body, nil)
}

func (c *Client) SkipNext(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/me/player/next", nil, nil)
}

func (c *Client) SkipPrev(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/me/player/previous", nil, nil)
}

func (c *Client) SetVolume(ctx context.Context, volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/me/player/volume?volume_percent=%d", volume), nil, nil)
}

func (c *Client) SetShuffle(ctx context.Context, enabled bool) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/me/player/shuffle?state=%t", enabled), nil, nil)
}

func (c *Client) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	state := "off"
	switch mode {
	case domain.RepeatContext:
		state = "context"
	case domain.RepeatTrack:
		state = "track"
	}
	return c.doJSON(ctx, http.MethodPut, "/me/player/repeat?state="+state, nil, nil)
}
