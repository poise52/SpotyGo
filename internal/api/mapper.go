package api

import (
	"strings"

	"github.com/devgianlu/go-librespot/daemon"
	"spotygo/internal/domain"
)

func mapPlaylists(items []daemon.ApiLibraryPlaylist) []domain.Playlist {
	out := make([]domain.Playlist, 0, len(items))
	for _, p := range items {
		out = append(out, domain.Playlist{
			ID:          extractID(p.Uri),
			URI:         p.Uri,
			Name:        p.Name,
			Description: p.Description,
			ImageURL:    derefString(p.ImageUrl),
			Owner:       p.OwnerUsername,
			TrackCount:  int(p.Length),
			CanEdit:     p.CanEdit,
		})
	}
	return out
}

func mapApiTrack(t *daemon.ApiTrack) domain.Track {
	return domain.Track{
		ID:      extractID(t.Uri),
		URI:     t.Uri,
		Name:    t.Name,
		Artists: mapArtistPairs(t.ArtistNames, t.ArtistUris),
		Album: domain.Album{
			ID:       extractID(t.AlbumUri),
			URI:      t.AlbumUri,
			Name:     t.AlbumName,
			ImageURL: derefString(t.AlbumCoverUrl),
		},
		DurationMs: int64(t.Duration),
	}
}

func mapSearchTrack(t daemon.ApiSearchTrack) domain.Track {
	return domain.Track{
		ID:      extractID(t.Uri),
		URI:     t.Uri,
		Name:    t.Name,
		Artists: mapArtistPairs(t.ArtistNames, t.ArtistUris),
		Album: domain.Album{
			ID:       extractID(t.AlbumUri),
			URI:      t.AlbumUri,
			Name:     t.AlbumName,
			ImageURL: derefString(t.AlbumCoverUrl),
		},
		DurationMs: int64(t.Duration),
	}
}

func mapAlbum(a daemon.ApiLibraryAlbum) domain.Album {
	artists := make([]domain.Artist, 0, len(a.ArtistNames))
	for _, name := range a.ArtistNames {
		artists = append(artists, domain.Artist{Name: name})
	}
	return domain.Album{
		ID:       extractID(a.Uri),
		URI:      a.Uri,
		Name:     a.Name,
		ImageURL: derefString(a.ImageUrl),
		Artists:  artists,
		Year:     a.Year,
	}
}

func mapAlbums(items []daemon.ApiLibraryAlbum) []domain.Album {
	out := make([]domain.Album, 0, len(items))
	for _, a := range items {
		out = append(out, mapAlbum(a))
	}
	return out
}

func mapArtist(a daemon.ApiLibraryArtist) domain.Artist {
	return domain.Artist{
		ID:       extractID(a.Uri),
		URI:      a.Uri,
		Name:     a.Name,
		ImageURL: derefString(a.ImageUrl),
	}
}

func mapArtists(items []daemon.ApiLibraryArtist) []domain.Artist {
	out := make([]domain.Artist, 0, len(items))
	for _, a := range items {
		out = append(out, mapArtist(a))
	}
	return out
}

func mapConnectDevices(items []daemon.ApiConnectDevice) []domain.ConnectDevice {
	out := make([]domain.ConnectDevice, 0, len(items))
	for _, d := range items {
		out = append(out, domain.ConnectDevice{
			ID:       d.Id,
			Name:     d.Name,
			Type:     d.Type,
			IsActive: d.IsActive,
			Volume:   normalizeConnectVolume(d.Volume),
		})
	}
	return out
}

func normalizeConnectVolume(v int32) int {
	if v <= 0 {
		return 0
	}
	if v >= 65535 {
		return 100
	}
	return int((int64(v)*100 + 32767) / 65535)
}

func mapArtistPairs(names, uris []string) []domain.Artist {
	artists := make([]domain.Artist, 0, len(names))
	for i, name := range names {
		uri := ""
		if i < len(uris) {
			uri = uris[i]
		}
		artists = append(artists, domain.Artist{
			ID:   extractID(uri),
			URI:  uri,
			Name: name,
		})
	}
	return artists
}

func extractID(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
