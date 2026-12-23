package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"spotygo/internal/domain"
)

type SettingsStore struct {
	mu   sync.Mutex
	path string
}

var _ domain.SettingsStore = (*SettingsStore)(nil)

func NewSettingsStore(appName string) (*SettingsStore, error) {
	path, err := configPath(appName, "settings.json")
	if err != nil {
		return nil, err
	}
	return &SettingsStore{path: path}, nil
}

func (s *SettingsStore) Load() (domain.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	defaults := domain.DefaultAppSettings()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, fmt.Errorf("read settings file: %w", err)
	}

	settings := defaults
	if err := json.Unmarshal(data, &settings); err != nil {
		return defaults, fmt.Errorf("decode settings file: %w", err)
	}

	return NormalizeSettings(settings), nil
}

func (s *SettingsStore) Save(settings domain.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	normalized := NormalizeSettings(settings)
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	return writeAtomic(s.path, data)
}

func NormalizeSettings(s domain.AppSettings) domain.AppSettings {
	s.AudioDevice = strings.TrimSpace(s.AudioDevice)
	s.SoloistPath = strings.TrimSpace(s.SoloistPath)
	s.SpotifyClientID = strings.TrimSpace(s.SpotifyClientID)

	switch strings.ToLower(strings.TrimSpace(s.VolumeNormalization)) {
	case "off", "quiet", "normal", "loud", "auto":
		s.VolumeNormalization = strings.ToLower(strings.TrimSpace(s.VolumeNormalization))
	default:
		s.VolumeNormalization = "auto"
	}

	switch strings.ToLower(strings.TrimSpace(s.ImageSize)) {
	case "default", "small", "medium", "large", "xlarge":
		s.ImageSize = strings.ToLower(strings.TrimSpace(s.ImageSize))
	default:
		s.ImageSize = "medium"
	}

	switch strings.ToLower(strings.TrimSpace(s.Language)) {
	case "auto", "en", "ru":
		s.Language = strings.ToLower(strings.TrimSpace(s.Language))
	default:
		s.Language = "auto"
	}

	if s.InitialVolume < 0 {
		s.InitialVolume = 0
	}
	if s.InitialVolume > 100 {
		s.InitialVolume = 100
	}

	if s.OAuthRedirectPort <= 0 || s.OAuthRedirectPort > 65535 {
		s.OAuthRedirectPort = 8888
	}

	return s
}
