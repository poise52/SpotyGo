package soloist

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func placeBinary(t *testing.T, dir string) string {
	t.Helper()
	name := "soloist"
	if runtime.GOOS == "windows" {
		name = "soloist.exe"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSoloistIsFoundInOrderOfPreference(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("PATH", "")
	t.Setenv("SPOTYGO_SOLOIST_BIN", "")

	expect := func(custom, want string) {
		t.Helper()
		if got, err := findSoloistBinary(custom); err != nil || got != want {
			t.Fatalf("found %q, %v, want %q", got, err, want)
		}
	}

	personal := placeBinary(t, filepath.Join(home, ".local", "bin"))
	expect("", personal)

	system := t.TempDir()
	onPath := placeBinary(t, system)
	t.Setenv("PATH", system)
	expect("", onPath)

	fromEnvironment := placeBinary(t, t.TempDir())
	t.Setenv("SPOTYGO_SOLOIST_BIN", fromEnvironment)
	expect("", fromEnvironment)

	chosen := placeBinary(t, t.TempDir())
	expect("  "+chosen+" ", chosen)

	for _, missing := range []string{filepath.Join(home, "missing"), home} {
		if got, err := findSoloistBinary(missing); !errors.Is(err, errBinaryNotFound) {
			t.Fatalf("a wrong path was replaced with %q, %v", got, err)
		}
	}
}

func TestHomebrewIsSearched(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no homebrew on windows")
	}
	if !slices.Contains(binaryCandidates("soloist"), "/opt/homebrew/bin/soloist") {
		t.Fatal("homebrew on apple silicon is not searched")
	}
}

func TestPlaybackCommands(t *testing.T) {
	engine, _, received, _ := newConnectedTestEngine(t)
	ctx := t.Context()
	expect := func(err error, command, uri string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		got := waitCmd(t, received)
		if sent, _ := got["uri"].(string); got["type"] != "command" || got["command"] != command || sent != uri {
			t.Fatalf("sent %v, want %s %s", got, command, uri)
		}
	}
	expect(engine.Play(ctx, "spotify:track:a", "spotify:album:b"), "play", "spotify:track:a")
	expect(engine.Play(ctx, "", "spotify:album:b"), "play", "spotify:album:b")
	expect(engine.TogglePlay(ctx), "play", "")
	engine.mutate(func(state *domain.PlayerState) { state.Status = domain.StatusPlaying })
	expect(engine.TogglePlay(ctx), "pause", "")
	engine.mutate(func(state *domain.PlayerState) { state.Status = domain.StatusLoading })
	expect(engine.TogglePlay(ctx), "pause", "")

	if err := engine.Play(ctx, "", ""); !errors.Is(err, domain.ErrInvalidURI) {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := engine.AddToQueue(ctx, ""); !errors.Is(err, domain.ErrInvalidURI) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCommandsWithoutSoloistFail(t *testing.T) {
	engine := newDetachedEngine()
	for name, err := range map[string]error{
		"play":    engine.Play(t.Context(), "spotify:track:a", ""),
		"volume":  engine.SetVolume(t.Context(), 10),
		"repeat":  engine.SetRepeat(t.Context(), domain.RepeatTrack),
		"refresh": engine.RefreshQueue(t.Context()),
	} {
		if !errors.Is(err, domain.ErrEngineOffline) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
	if engine.queueRequests != 0 {
		t.Fatalf("%d answers are still expected", engine.queueRequests)
	}
}
