package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"spotygo/internal/domain"
)

type SessionStore struct {
	mu   sync.Mutex
	path string
}

func NewSessionStore(appName string) (*SessionStore, error) {
	path, err := configPath(appName, "playback_session.json")
	if err != nil {
		return nil, err
	}
	return &SessionStore{path: path}, nil
}

func (s *SessionStore) Load() (domain.PlaybackSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return domain.PlaybackSession{}, nil
	}
	if err != nil {
		return domain.PlaybackSession{}, fmt.Errorf("read playback session: %w", err)
	}
	var session domain.PlaybackSession
	if err := json.Unmarshal(data, &session); err != nil {
		return domain.PlaybackSession{}, fmt.Errorf("decode playback session: %w", err)
	}
	return session, nil
}

func (s *SessionStore) Save(session domain.PlaybackSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if session.IsEmpty() {
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove playback session: %w", err)
		}
		return nil
	}
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode playback session: %w", err)
	}
	return writeAtomic(s.path, data)
}
