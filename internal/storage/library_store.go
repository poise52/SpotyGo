package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type LibraryStore struct {
	mu  sync.Mutex
	dir string
}

func NewLibraryStore(appName string) (*LibraryStore, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user cache dir: %w", err)
	}
	return &LibraryStore{dir: filepath.Join(cacheDir, appName, "library")}, nil
}

func (s *LibraryStore) Load(name string, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path(name))
	if err != nil {
		return fmt.Errorf("read saved %s: %w", name, err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode saved %s: %w", name, err)
	}
	return nil
}

func (s *LibraryStore) Save(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create library cache dir: %w", err)
	}
	return writeAtomic(s.path(name), data)
}

func (s *LibraryStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.RemoveAll(s.dir); err != nil {
		return fmt.Errorf("clear library cache: %w", err)
	}
	return nil
}

func (s *LibraryStore) path(name string) string {
	return filepath.Join(s.dir, name+".json")
}
