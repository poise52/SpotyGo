package service

import (
	"context"
	"errors"
	"testing"

	"spotygo/internal/domain"
)

type memorySettings struct {
	value   domain.AppSettings
	loadErr error
	saveErr error
}

func (m *memorySettings) Load() (domain.AppSettings, error) { return m.value, m.loadErr }

func (m *memorySettings) Save(settings domain.AppSettings) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.value, m.loadErr = settings, nil
	return nil
}

func TestSavedSettingsAreAppliedOnce(t *testing.T) {
	store := &memorySettings{value: domain.AppSettings{Language: "en"}}
	var applied [][2]string
	service := NewSettingsService(store, func(_ context.Context, prev, next domain.AppSettings) error {
		applied = append(applied, [2]string{prev.Language, next.Language})
		return nil
	}, nil)

	saved, err := service.SaveSettings(t.Context(), domain.AppSettings{Language: "ru"})
	if err != nil || saved.Language != "ru" || len(applied) != 1 || applied[0] != [2]string{"en", "ru"} {
		t.Fatalf("got %+v, %v, applied %v", saved, err, applied)
	}
	if loaded, err := service.GetSettings(); err != nil || loaded.Language != "ru" {
		t.Fatalf("got %+v, %v", loaded, err)
	}
}

func TestUnsavedSettingsAreNotApplied(t *testing.T) {
	failure := errors.New("disk is full")
	store := &memorySettings{value: domain.AppSettings{Language: "en"}, saveErr: failure}
	service := NewSettingsService(store, func(context.Context, domain.AppSettings, domain.AppSettings) error {
		t.Fatal("settings were applied without being saved")
		return nil
	}, nil)
	if current, err := service.SaveSettings(t.Context(), domain.AppSettings{Language: "ru"}); !errors.Is(err, failure) || current.Language != "en" {
		t.Fatalf("got %+v, %v", current, err)
	}
}

func TestRefusedSettingsAreTakenBack(t *testing.T) {
	refusal := errors.New("soloist did not start")
	store := &memorySettings{value: domain.AppSettings{SoloistPath: "working"}}
	service := NewSettingsService(store, func(context.Context, domain.AppSettings, domain.AppSettings) error { return refusal }, nil)

	current, err := service.SaveSettings(t.Context(), domain.AppSettings{SoloistPath: "broken"})
	if !errors.Is(err, refusal) || current.SoloistPath != "working" || store.value.SoloistPath != "working" {
		t.Fatalf("got %+v, %v, stored %+v", current, err, store.value)
	}
}

func TestDamagedSettingsCanBeReplaced(t *testing.T) {
	store := &memorySettings{loadErr: errors.New("damaged")}
	previous := domain.AppSettings{}
	service := NewSettingsService(store, func(_ context.Context, prev, _ domain.AppSettings) error {
		previous = prev
		return nil
	}, nil)
	if _, err := service.SaveSettings(t.Context(), domain.AppSettings{Language: "ru"}); err != nil {
		t.Fatal(err)
	}
	if previous != domain.DefaultAppSettings() {
		t.Fatalf("unexpected previous settings: %+v", previous)
	}
}

func TestSoloistInfoWithoutAnEngine(t *testing.T) {
	info := NewSettingsService(&memorySettings{}, nil, nil).GetSoloistInfo()
	if info.Status != domain.SoloistNotFound || info.AudioDevices == nil || info.ExpiresInDays != -1 {
		t.Fatalf("unexpected info: %+v", info)
	}
	ready := func() domain.SoloistInfo { return domain.SoloistInfo{Status: domain.SoloistReady} }
	if info := NewSettingsService(&memorySettings{}, nil, ready).GetSoloistInfo(); info.Status != domain.SoloistReady {
		t.Fatalf("unexpected info: %+v", info)
	}
}
