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

func (s *LibraryService) GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetPlaylistTracks(ctx, playlistID, offset, limit)
}

func (s *LibraryService) GetLikedTracks(ctx context.Context, offset, limit int) (domain.TrackPage, error) {
	return s.provider.GetLikedTracks(ctx, offset, limit)
}

func (s *LibraryService) Search(ctx context.Context, query string, limit int) (domain.SearchResult, error) {
	return s.provider.Search(ctx, query, limit)
}
