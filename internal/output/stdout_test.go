package output

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerFollowsReplacedStdout(t *testing.T) {
	original := os.Stdout
	t.Cleanup(func() { os.Stdout = original })

	first := createFile(t, "first.log")
	second := createFile(t, "second.log")
	logger := slog.New(slog.NewTextHandler(Stdout{}, nil))

	os.Stdout = first
	logger.Info("before")
	os.Stdout = second
	logger.Info("after")

	expectOnly(t, first.Name(), "msg=before", "msg=after")
	expectOnly(t, second.Name(), "msg=after", "msg=before")
}

func createFile(t *testing.T, name string) *os.File {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func expectOnly(t *testing.T, path, wanted, unwanted string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), wanted) || strings.Contains(string(content), unwanted) {
		t.Fatalf("%s holds %q, want %q without %q", filepath.Base(path), content, wanted, unwanted)
	}
}
