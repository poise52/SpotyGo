package service

import (
	"context"

	"spotygo/internal/domain"
)

type LibraryService struct {
	provider domain.LibraryProvider
}

func NewLibraryService(provider domain.LibraryProvider) *LibraryService {
	return &LibraryService{provider: provider}
}

func (s *LibraryService) GetPlaylists(ctx context.Context, offset, limit int) ([]domain.Playlist, error) {
	return s.provider.GetPlaylists(ctx, offset, limit)
}

func (s *LibraryService) GetPlaylist(ctx context.Context, playlistURI string) (domain.Playlist, error) {
	return s.provider.GetPlaylist(ctx, playlistURI)
}

func (s *LibraryService) GetFeaturedPlaylists(ctx context.Context) ([]domain.Playlist, error) {
	return s.provider.GetFeaturedPlaylists(ctx)
}

func (s *LibraryService) GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetPlaylistTracks(ctx, playlistID, offset, limit)
}

func (s *LibraryService) GetLikedTracks(ctx context.Context, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetLikedTracks(ctx, offset, limit)
}

func (s *LibraryService) GetLibraryAlbums(ctx context.Context, offset, limit int) ([]domain.Album, error) {
	return s.provider.GetLibraryAlbums(ctx, offset, limit)
}

func (s *LibraryService) GetLibraryArtists(ctx context.Context, offset, limit int) ([]domain.Artist, error) {
	return s.provider.GetLibraryArtists(ctx, offset, limit)
}

func (s *LibraryService) GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetAlbumTracks(ctx, albumURI, offset, limit)
}

func (s *LibraryService) GetArtist(ctx context.Context, artistURI string) (domain.Artist, error) {
	return s.provider.GetArtist(ctx, artistURI)
}

func (s *LibraryService) GetArtistAlbums(ctx context.Context, artistURI string, limit int) ([]domain.Album, error) {
	return s.provider.GetArtistAlbums(ctx, artistURI, limit)
}

func (s *LibraryService) GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetArtistTracks(ctx, artistURI, offset, limit)
}

func (s *LibraryService) GetRecentlyPlayed(ctx context.Context, limit int) ([]domain.Track, error) {
	return s.provider.GetRecentlyPlayed(ctx, limit)
}

func (s *LibraryService) GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error) {
	return s.provider.GetLikedStates(ctx, uris)
}

func (s *LibraryService) SetLiked(ctx context.Context, uri string, liked bool) error {
	return s.provider.SetLiked(ctx, uri, liked)
}

func (s *LibraryService) AddTrackToPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	return s.provider.AddTrackToPlaylist(ctx, playlistURI, trackURI)
}

func (s *LibraryService) RemoveTrackFromPlaylist(ctx context.Context, playlistURI, trackURI string) error {
	return s.provider.RemoveTrackFromPlaylist(ctx, playlistURI, trackURI)
}

func (s *LibraryService) Search(ctx context.Context, query string, limit int) (domain.SearchResult, error) {
	return s.provider.Search(ctx, query, limit)
}

func (s *LibraryService) SearchPlaylists(ctx context.Context, query string, limit int) ([]domain.Playlist, error) {
	return s.provider.SearchPlaylists(ctx, query, limit)
}
