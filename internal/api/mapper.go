package api

import (
	"strconv"
	"strings"

	"spotygo/internal/domain"
)

const trackURIPrefix = "spotify:track:"

type spImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type spOwner struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type spPlaylist struct {
	ID            string    `json:"id"`
	URI           string    `json:"uri"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Images        []spImage `json:"images"`
	Owner         spOwner   `json:"owner"`
	Collaborative bool      `json:"collaborative"`
	Items         struct {
		Total int `json:"total"`
	} `json:"items"`
	Tracks struct {
		Total int `json:"total"`
	} `json:"tracks"`
}

type spArtist struct {
	ID     string    `json:"id"`
	URI    string    `json:"uri"`
	Name   string    `json:"name"`
	Images []spImage `json:"images"`
}

type spAlbum struct {
	ID          string     `json:"id"`
	URI         string     `json:"uri"`
	Name        string     `json:"name"`
	Images      []spImage  `json:"images"`
	Artists     []spArtist `json:"artists"`
	ReleaseDate string     `json:"release_date"`
}

type spTrack struct {
	ID         string     `json:"id"`
	URI        string     `json:"uri"`
	Name       string     `json:"name"`
	Artists    []spArtist `json:"artists"`
	Album      spAlbum    `json:"album"`
	DurationMs int64      `json:"duration_ms"`
	Explicit   bool       `json:"explicit"`
	IsLocal    bool       `json:"is_local"`
}

type spDevice struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	IsActive      bool   `json:"is_active"`
	VolumePercent *int   `json:"volume_percent"`
}

func mapWebPlaylist(p spPlaylist, currentUserID, imageSize string) domain.Playlist {
	owner := strings.TrimSpace(p.Owner.DisplayName)
	if owner == "" {
		owner = p.Owner.ID
	}
	id := p.ID
	if id == "" {
		id = extractID(p.URI)
	}
	uri := p.URI
	if uri == "" && id != "" {
		uri = "spotify:playlist:" + id
	}
	canEdit := p.Collaborative || (currentUserID != "" && p.Owner.ID == currentUserID)
	trackCount := p.Items.Total
	if trackCount == 0 {
		trackCount = p.Tracks.Total
	}
	return domain.Playlist{
		ID:          id,
		URI:         uri,
		Name:        p.Name,
		Description: p.Description,
		ImageURL:    pickSpotifyImage(p.Images, imageSize),
		Owner:       owner,
		TrackCount:  trackCount,
		CanEdit:     canEdit,
	}
}

func mapWebArtist(a spArtist, imageSize string) domain.Artist {
	id := a.ID
	if id == "" {
		id = extractID(a.URI)
	}
	uri := a.URI
	if uri == "" && id != "" {
		uri = "spotify:artist:" + id
	}
	return domain.Artist{
		ID:       id,
		URI:      uri,
		Name:     a.Name,
		ImageURL: pickSpotifyImage(a.Images, imageSize),
	}
}

func mapWebArtists(items []spArtist, imageSize string) []domain.Artist {
	out := make([]domain.Artist, 0, len(items))
	for _, a := range items {
		out = append(out, mapWebArtist(a, imageSize))
	}
	return out
}

func mapWebAlbum(a spAlbum, imageSize string) domain.Album {
	id := a.ID
	if id == "" {
		id = extractID(a.URI)
	}
	uri := a.URI
	if uri == "" && id != "" {
		uri = "spotify:album:" + id
	}
	return domain.Album{
		ID:       id,
		URI:      uri,
		Name:     a.Name,
		ImageURL: pickSpotifyImage(a.Images, imageSize),
		Artists:  mapWebArtists(a.Artists, imageSize),
		Year:     parseReleaseYear(a.ReleaseDate),
	}
}

func mapWebTrack(t spTrack, fallbackAlbum *domain.Album, imageSize string) domain.Track {
	id := t.ID
	if id == "" {
		id = extractID(t.URI)
	}
	uri := t.URI
	if uri == "" && id != "" {
		uri = trackURIPrefix + id
	}
	album := mapWebAlbum(t.Album, imageSize)
	if fallbackAlbum != nil && album.ID == "" {
		album = *fallbackAlbum
	}
	return domain.Track{
		ID:         id,
		URI:        uri,
		Name:       t.Name,
		Artists:    mapWebArtists(t.Artists, imageSize),
		Album:      album,
		DurationMs: t.DurationMs,
		Explicit:   t.Explicit,
	}
}

func mapWebDevices(items []spDevice) []domain.ConnectDevice {
	out := make([]domain.ConnectDevice, 0, len(items))
	for _, d := range items {
		vol := 0
		if d.VolumePercent != nil {
			vol = *d.VolumePercent
		}
		if vol < 0 {
			vol = 0
		}
		if vol > 100 {
			vol = 100
		}
		out = append(out, domain.ConnectDevice{
			ID:       d.ID,
			Name:     d.Name,
			Type:     strings.ToLower(d.Type),
			IsActive: d.IsActive,
			Volume:   vol,
		})
	}
	return out
}

func pickSpotifyImage(images []spImage, preferredSize string) string {
	if len(images) == 0 {
		return ""
	}
	if len(images) == 1 {
		return images[0].URL
	}

	target := 300
	switch preferredSize {
	case "small":
		target = 64
	case "large":
		target = 640
	}

	bestURL := images[0].URL
	bestDiff := -1
	for _, img := range images {
		if img.URL == "" {
			continue
		}
		dim := max(img.Width, img.Height)
		if dim == 0 {
			if bestURL == "" {
				bestURL = img.URL
			}
			continue
		}
		diff := dim - target
		if diff < 0 {
			diff = -diff
		}
		if bestDiff == -1 || diff < bestDiff {
			bestDiff = diff
			bestURL = img.URL
		}
	}
	return bestURL
}

func parseReleaseYear(releaseDate string) int {
	if len(releaseDate) < 4 {
		return 0
	}
	year, err := strconv.Atoi(releaseDate[:4])
	if err != nil {
		return 0
	}
	return year
}

func extractID(uri string) string {
	parts := strings.Split(strings.TrimSpace(uri), ":")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}
