package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryStoreKeepsValuesUntilCleared(t *testing.T) {
	store := &LibraryStore{dir: filepath.Join(t.TempDir(), "library")}
	var got []string
	if err := store.Load("albums", &got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want a missing copy, got %v", err)
	}
	if err := store.Save("albums", []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Load("albums", &got); err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := store.Load("albums", &got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the copy survived clearing: %v", err)
	}
}
