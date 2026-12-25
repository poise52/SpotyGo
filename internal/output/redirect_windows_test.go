//go:build windows

package output

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestStartLogCreatesFirstFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	startAndWrite(t, path, 0, "first run")
	expectContent(t, path, "first run")
	if _, err := os.Stat(path + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous log exists after the first run: %v", err)
	}
}

func TestStartLogKeepsPreviousRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	startAndWrite(t, path, 0, "run 1")
	startAndWrite(t, path, 0, "run 2")
	startAndWrite(t, path, 0, "run 3")
	expectContent(t, path, "run 3")
	expectContent(t, path+".old", "run 2")
}

func TestStartLogLeavesRunningAppAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	running, err := startLog(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()

	started := time.Now()
	if _, err := startLog(path, 0); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("second start returned %v, want a sharing violation", err)
	}
	if spent := time.Since(started); spent > time.Second {
		t.Fatalf("second start waited %v without patience", spent)
	}
	if _, err := running.WriteString("still running"); err != nil {
		t.Fatal(err)
	}
	expectContent(t, path, "still running")
}

func TestStartLogWaitsForClosingApp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	closing, err := startLog(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	time.AfterFunc(200*time.Millisecond, func() {
		_, err := closing.WriteString("last words")
		written <- errors.Join(err, closing.Close())
	})

	startAndWrite(t, path, 10*time.Second, "new run")
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	expectContent(t, path, "new run")
	expectContent(t, path+".old", "last words")
}

func TestStartLogGivesUpOnStuckApp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	stuck, err := startLog(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stuck.Close()

	const patience = 200 * time.Millisecond
	started := time.Now()
	if _, err := startLog(path, patience); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("start returned %v, want a sharing violation", err)
	}
	if spent := time.Since(started); spent < patience {
		t.Fatalf("start gave up after %v, want at least %v", spent, patience)
	}
}

func startAndWrite(t *testing.T, path string, patience time.Duration, text string) {
	t.Helper()
	file, err := startLog(path, patience)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func expectContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s holds %q, want %q", filepath.Base(path), got, want)
	}
}
