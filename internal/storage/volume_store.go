package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"spotygo/internal/domain"
)

type VolumeStore struct {
	path string
}

type savedVolume struct {
	Percent int `json:"percent"`
}

var _ domain.VolumeStore = (*VolumeStore)(nil)

func NewVolumeStore(appName string) (*VolumeStore, error) {
	path, err := configPath(appName, "volume.json")
	if err != nil {
		return nil, err
	}
	return &VolumeStore{path: path}, nil
}

func (s *VolumeStore) Load() (int, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return domain.DefaultVolume, nil
	}
	if err != nil {
		return domain.DefaultVolume, fmt.Errorf("read volume: %w", err)
	}
	var saved savedVolume
	if err := json.Unmarshal(data, &saved); err != nil {
		return domain.DefaultVolume, fmt.Errorf("decode volume: %w", err)
	}
	return domain.ClampVolume(saved.Percent), nil
}

func (s *VolumeStore) Save(percent int) error {
	data, err := json.Marshal(savedVolume{Percent: domain.ClampVolume(percent)})
	if err != nil {
		return fmt.Errorf("encode volume: %w", err)
	}
	return writeAtomic(s.path, data)
}
