package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	librespot "github.com/devgianlu/go-librespot"
)

type StateStore struct {
	mu   sync.Mutex
	path string
}

func NewStateStore(appName string) (*StateStore, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}

	dir := filepath.Join(configDir, appName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	return &StateStore{
		path: filepath.Join(dir, "state.json"),
	}, nil
}

func (s *StateStore) Load() (*librespot.AppState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return &librespot.AppState{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state file: %w", err)
	}

	var state librespot.AppState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state file: %w", err)
	}
	return &state, nil
}

func (s *StateStore) Save(state *librespot.AppState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	state.Lock()
	data, err := json.MarshalIndent(state, "", "  ")
	state.Unlock()
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("commit state file: %w", err)
	}
	return nil
}

func (s *StateStore) HasCredentials() bool {
	state, err := s.Load()
	if err != nil || state == nil {
		return false
	}
	return len(state.Credentials.Data) > 0
}

func (s *StateStore) ClearCredentials() error {
	state, err := s.Load()
	if err != nil {
		return err
	}
	state.Credentials.Username = ""
	state.Credentials.Data = nil
	return s.Save(state)
}
