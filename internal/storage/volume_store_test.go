package storage

import (
	"os"
	"path/filepath"
	"testing"

	"spotygo/internal/domain"
)

func TestVolumeStoreLifecycle(t *testing.T) {
	store := &VolumeStore{path: filepath.Join(t.TempDir(), "volume.json")}
	if got, err := store.Load(); err != nil || got != domain.DefaultVolume {
		t.Fatalf("missing file gave %d, %v", got, err)
	}
	for saved, want := range map[int]int{49: 49, 0: 0, 180: 100, -5: 0} {
		if err := store.Save(saved); err != nil {
			t.Fatal(err)
		}
		if got, err := store.Load(); err != nil || got != want {
			t.Fatalf("saved %d, got %d, %v; want %d", saved, got, err, want)
		}
	}
}

func TestVolumeStoreReportsDamagedFile(t *testing.T) {
	store := &VolumeStore{path: filepath.Join(t.TempDir(), "volume.json")}
	if err := os.WriteFile(store.path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Load(); err == nil || got != domain.DefaultVolume {
		t.Fatalf("got %d, %v", got, err)
	}
}
