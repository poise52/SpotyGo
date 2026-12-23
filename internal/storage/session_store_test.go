package storage

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"spotygo/internal/domain"
)

func TestSessionStoreLifecycle(t *testing.T) {
	store := &SessionStore{path: filepath.Join(t.TempDir(), "playback_session.json")}
	if session, err := store.Load(); err != nil || !session.IsEmpty() {
		t.Fatalf("missing file must give an empty session, got %+v, %v", session, err)
	}

	want := domain.PlaybackSession{
		TrackURI: "spotify:track:a",
		Queue:    []domain.Track{{URI: "spotify:track:b", Name: "B"}},
		List:     &domain.SessionList{Source: "spotify:artist:a", Tracks: []domain.Track{{URI: "spotify:track:a"}}, Order: []int{0}},
		Station:  &domain.SessionStation{URI: domain.WaveURI},
	}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(store.path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode %v, %v", info.Mode(), err)
	}
	if got, err := store.Load(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}

	if err := store.Save(domain.PlaybackSession{TrackURI: "spotify:track:a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty session must remove the file, got %v", err)
	}
}

func TestSessionStoreReportsDamagedFile(t *testing.T) {
	store := &SessionStore{path: filepath.Join(t.TempDir(), "playback_session.json")}
	if err := os.WriteFile(store.path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if session, err := store.Load(); err == nil || !session.IsEmpty() {
		t.Fatalf("got %+v, %v", session, err)
	}
}
