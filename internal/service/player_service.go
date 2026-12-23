package service

import (
	"context"
	"sync"

	"spotygo/internal/domain"
)

type PlayerService struct {
	mu      sync.RWMutex
	engine  domain.PlayerEngine
	library domain.LibraryProvider
}

func NewPlayerService(engine domain.PlayerEngine, library domain.LibraryProvider) *PlayerService {
	return &PlayerService{
		engine:  engine,
		library: library,
	}
}

//wails:ignore
func (s *PlayerService) SetEngine(engine domain.PlayerEngine) {
	s.mu.Lock()
	s.engine = engine
	s.mu.Unlock()
}

func (s *PlayerService) currentEngine() domain.PlayerEngine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.engine
}

func (s *PlayerService) GetState() domain.PlayerState {
	return s.currentEngine().State()
}

func (s *PlayerService) Play(ctx context.Context, uri string, contextURI string) error {
	return s.currentEngine().Play(ctx, uri, contextURI)
}

func (s *PlayerService) Resume(ctx context.Context) error {
	return s.currentEngine().Resume(ctx)
}

func (s *PlayerService) Pause(ctx context.Context) error {
	return s.currentEngine().Pause(ctx)
}

func (s *PlayerService) TogglePlay(ctx context.Context) error {
	return s.currentEngine().TogglePlay(ctx)
}

func (s *PlayerService) Next(ctx context.Context) error {
	return s.currentEngine().Next(ctx)
}

func (s *PlayerService) Prev(ctx context.Context) error {
	return s.currentEngine().Prev(ctx)
}

func (s *PlayerService) Seek(ctx context.Context, positionMs int64) error {
	return s.currentEngine().Seek(ctx, positionMs)
}

func (s *PlayerService) SetVolume(ctx context.Context, volume int) error {
	return s.currentEngine().SetVolume(ctx, volume)
}

func (s *PlayerService) SetShuffle(ctx context.Context, enabled bool) error {
	return s.currentEngine().SetShuffle(ctx, enabled)
}

func (s *PlayerService) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	return s.currentEngine().SetRepeat(ctx, mode)
}

func (s *PlayerService) AddToQueue(ctx context.Context, trackURI string) error {
	return s.currentEngine().AddToQueue(ctx, trackURI)
}

func (s *PlayerService) GetConnectDevices(ctx context.Context) ([]domain.ConnectDevice, error) {
	return s.library.GetConnectDevices(ctx)
}

func (s *PlayerService) TransferPlayback(ctx context.Context, deviceID string) error {
	return s.library.TransferPlayback(ctx, deviceID)
}

func (s *PlayerService) GetJamInfo(ctx context.Context) (domain.JamInfo, error) {
	info, err := s.library.GetJamInfo(ctx)
	if info.Members == nil {
		info.Members = []domain.JamMember{}
	}
	if s.currentEngine().State().IsJam && !info.Active {
		info.Active = true
	}
	return info, err
}

func (s *PlayerService) SetJamControl(ctx context.Context, allow bool) error {
	return s.library.SetJamControl(ctx, allow)
}

func (s *PlayerService) EndOrLeaveJam(ctx context.Context) error {
	return s.library.EndOrLeaveJam(ctx)
}
