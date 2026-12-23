package storage

import (
	"os"
	"path/filepath"
	"testing"

	"spotygo/internal/domain"
)

func TestSettingsStoreLifecycleAndPermissions(t *testing.T) {
	store := &SettingsStore{path: filepath.Join(t.TempDir(), "settings.json")}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != domain.DefaultAppSettings() {
		t.Fatalf("expected defaults on missing file, got %+v", got)
	}

	in := domain.AppSettings{
		AudioDevice:         "  DAC  ",
		ExclusiveAudio:      true,
		VolumeNormalization: "QUIET",
		InitialVolume:       150,
		SoloistPath:         "  /usr/local/bin/soloist  ",
		ImageSize:           "INVALID",
		Language:            "EN",
		SpotifyClientID:     "  cid123  ",
		OAuthRedirectPort:   -1,
	}
	if err := store.Save(in); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AudioDevice != "DAC" || loaded.VolumeNormalization != "quiet" || loaded.InitialVolume != 100 || loaded.ImageSize != "medium" || loaded.Language != "en" || loaded.SpotifyClientID != "cid123" || loaded.OAuthRedirectPort != 8888 {
		t.Fatalf("unexpected loaded settings: %+v", loaded)
	}
}
