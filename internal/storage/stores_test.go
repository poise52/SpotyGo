package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"spotygo/internal/domain"
)

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(name, home)
	}
	return home
}

func filesIn(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, entry.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestStoresLiveInTheUserFolders(t *testing.T) {
	home := isolateHome(t)
	settings, settingsErr := NewSettingsStore("SpotyGo")
	tokens, tokensErr := NewTokenStore("SpotyGo")
	volume, volumeErr := NewVolumeStore("SpotyGo")
	sessions, sessionsErr := NewSessionStore("SpotyGo")
	library, libraryErr := NewLibraryStore("SpotyGo")
	if err := errors.Join(settingsErr, tokensErr, volumeErr, sessionsErr, libraryErr); err != nil {
		t.Fatal(err)
	}

	err := errors.Join(
		settings.Save(domain.DefaultAppSettings()),
		tokens.Save(OAuthToken{RefreshToken: "refresh"}),
		volume.Save(40),
		sessions.Save(domain.PlaybackSession{Queue: []domain.Track{{URI: "spotify:track:a"}}}),
		library.Save("albums-0", []string{"a"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	files := filesIn(t, home)
	if len(files) != 5 {
		t.Fatalf("expected five files, got %v", files)
	}
	for _, name := range files {
		if strings.HasSuffix(name, ".tmp") {
			t.Fatalf("a temporary file was left behind: %v", files)
		}
	}
}

func TestInterruptedWriteKeepsTheOldFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "volume.json")
	if err := writeAtomic(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(path, []byte("new")); err == nil {
		t.Fatal("a failed write was reported as saved")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
		t.Fatalf("the old file is gone: %q, %v", data, err)
	}
}

func TestFailedReplaceRemovesTheTemporaryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.MkdirAll(filepath.Join(path, "busy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(path, []byte("data")); err == nil {
		t.Fatal("a folder was replaced with a file")
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary file was left behind: %v", err)
	}
}

func TestDamagedFilesFallBackToDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "damaged.json")
	if err := os.WriteFile(path, []byte(`{"percent":`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := (&SettingsStore{path: path}).Load()
	if err == nil || settings != domain.DefaultAppSettings() {
		t.Fatalf("got %+v, %v", settings, err)
	}
	token, err := (&TokenStore{path: path}).Load()
	if err == nil || token != (OAuthToken{}) {
		t.Fatalf("a damaged token was accepted: %v", err)
	}
}

func expectPrivate(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("others can read %s: %v", filepath.Base(path), info.Mode().Perm())
	}
}

func FuzzNormalizedSettingsAreFinal(f *testing.F) {
	f.Add(" auto ", "LARGE", "ru", 8888)
	f.Add("quiet", "", "de", 0)
	f.Add("ſ", "K", "\u0130", 70000)
	f.Fuzz(func(t *testing.T, normalization, imageSize, language string, port int) {
		once := NormalizeSettings(domain.AppSettings{
			AudioDevice:         normalization,
			SoloistPath:         imageSize,
			SpotifyClientID:     language,
			VolumeNormalization: normalization,
			ImageSize:           imageSize,
			Language:            language,
			OAuthRedirectPort:   port,
		})
		if twice := NormalizeSettings(once); twice != once {
			t.Fatalf("settings change on every save: %+v, then %+v", once, twice)
		}
		if once.OAuthRedirectPort < 1 || once.OAuthRedirectPort > 65535 {
			t.Fatalf("port %d cannot be opened", once.OAuthRedirectPort)
		}
	})
}
