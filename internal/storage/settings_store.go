package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}

	dir := filepath.Join(configDir, appName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	return &SettingsStore{
		path: filepath.Join(dir, "settings.json"),
	}, nil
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

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return fmt.Errorf("write temp settings file: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit settings file: %w", err)
	}
	return nil
}

func NormalizeSettings(s domain.AppSettings) domain.AppSettings {
	s.AudioDevice = strings.TrimSpace(s.AudioDevice)
	s.SoloistPath = strings.TrimSpace(s.SoloistPath)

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

	switch strings.ToLower(strings.TrimSpace(s.AudioBackend)) {
	case "soloist", "go-librespot":
		s.AudioBackend = strings.ToLower(strings.TrimSpace(s.AudioBackend))
	default:
		s.AudioBackend = "soloist"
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

	return s
}
