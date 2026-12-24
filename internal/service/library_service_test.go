package service

import (
	"context"
	"reflect"
	"testing"

	"spotygo/internal/domain"
)

func TestLibraryServiceOffersOnlyKnownRequests(t *testing.T) {
	provider := reflect.TypeFor[domain.LibraryProvider]()
	offered := reflect.TypeFor[*LibraryService]()
	for i := range offered.NumMethod() {
		method := offered.Method(i)
		source, ok := provider.MethodByName(method.Name)
		if !ok {
			t.Errorf("%s has no source", method.Name)
			continue
		}
		if method.Type.NumIn()-1 != source.Type.NumIn() || method.Type.NumOut() != source.Type.NumOut() {
			t.Errorf("%s differs from its source", method.Name)
			continue
		}
		for argument := range source.Type.NumIn() {
			if method.Type.In(argument+1) != source.Type.In(argument) {
				t.Errorf("%s takes other arguments than its source", method.Name)
			}
		}
	}
}

type recordingLibrary struct {
	domain.LibraryProvider
	got []any
}

func (l *recordingLibrary) GetPlaylistTracks(_ context.Context, id string, offset, limit int) (domain.TrackPage, error) {
	l.got = []any{id, offset, limit}
	return domain.TrackPage{Offset: offset, Limit: limit}, nil
}

func (l *recordingLibrary) GetAlbumTracks(_ context.Context, uri string, offset, limit int) (domain.TrackPage, error) {
	l.got = []any{uri, offset, limit}
	return domain.TrackPage{Offset: offset, Limit: limit}, nil
}

func (l *recordingLibrary) AddTrackToPlaylist(_ context.Context, playlist, track string) error {
	l.got = []any{playlist, track}
	return nil
}

func (l *recordingLibrary) RemoveTrackFromPlaylist(_ context.Context, playlist, track string) error {
	l.got = []any{playlist, track}
	return nil
}

func TestLibraryServiceKeepsTheOrderOfArguments(t *testing.T) {
	library := &recordingLibrary{}
	service := NewLibraryService(library)
	for name, tc := range map[string]struct {
		call func() error
		want []any
	}{
		"playlist": {func() error { _, err := service.GetPlaylistTracks(t.Context(), "p", 50, 25); return err }, []any{"p", 50, 25}},
		"album":    {func() error { _, err := service.GetAlbumTracks(t.Context(), "a", 50, 25); return err }, []any{"a", 50, 25}},
		"add":      {func() error { return service.AddTrackToPlaylist(t.Context(), "p", "t") }, []any{"p", "t"}},
		"remove":   {func() error { return service.RemoveTrackFromPlaylist(t.Context(), "p", "t") }, []any{"p", "t"}},
	} {
		if err := tc.call(); err != nil || !reflect.DeepEqual(library.got, tc.want) {
			t.Fatalf("%s passed %v, want %v (%v)", name, library.got, tc.want, err)
		}
	}
}
