package service

import (
	"context"
	"errors"
	"sync"

	"spotygo/internal/domain"
)

type SettingsService struct {
	saving      sync.Mutex
	store       domain.SettingsStore
	onApply     func(ctx context.Context, prev, next domain.AppSettings) error
	soloistInfo func() domain.SoloistInfo
}

func NewSettingsService(
	store domain.SettingsStore,
	onApply func(ctx context.Context, prev, next domain.AppSettings) error,
	soloistInfo func() domain.SoloistInfo,
) *SettingsService {
	return &SettingsService{
		store:       store,
		onApply:     onApply,
		soloistInfo: soloistInfo,
	}
}

func (s *SettingsService) GetSettings() (domain.AppSettings, error) {
	return s.store.Load()
}

func (s *SettingsService) SaveSettings(ctx context.Context, next domain.AppSettings) (domain.AppSettings, error) {
	s.saving.Lock()
	defer s.saving.Unlock()

	prev, err := s.store.Load()
	if err != nil {
		prev = domain.DefaultAppSettings()
	}

	if err := s.store.Save(next); err != nil {
		return prev, err
	}

	normalized, err := s.store.Load()
	if err != nil {
		return next, err
	}

	if s.onApply != nil {
		if err := s.onApply(ctx, prev, normalized); err != nil {
			return prev, errors.Join(err, s.store.Save(prev))
		}
	}

	return normalized, nil
}

func (s *SettingsService) GetSoloistInfo() domain.SoloistInfo {
	if s.soloistInfo == nil {
		return domain.SoloistInfo{Status: domain.SoloistNotFound, ExpiresInDays: -1, AudioDevices: []domain.AudioDevice{}}
	}
	return s.soloistInfo()
}
