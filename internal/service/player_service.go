package service

import (
	"context"

	"spotygo/internal/domain"
)

type PlayerService struct {
	engine domain.PlayerEngine
}

func NewPlayerService(engine domain.PlayerEngine) *PlayerService {
	return &PlayerService{engine: engine}
}

func (s *PlayerService) GetState() domain.PlayerState {
	return s.engine.State()
}

func (s *PlayerService) Play(ctx context.Context, uri string, contextURI string) error {
	return s.engine.Play(ctx, uri, contextURI)
}

func (s *PlayerService) Resume(ctx context.Context) error {
	return s.engine.Resume(ctx)
}

func (s *PlayerService) Pause(ctx context.Context) error {
	return s.engine.Pause(ctx)
}

func (s *PlayerService) TogglePlay(ctx context.Context) error {
	return s.engine.TogglePlay(ctx)
}

func (s *PlayerService) Next(ctx context.Context) error {
	return s.engine.Next(ctx)
}

func (s *PlayerService) Prev(ctx context.Context) error {
	return s.engine.Prev(ctx)
}

func (s *PlayerService) Seek(ctx context.Context, positionMs int64) error {
	return s.engine.Seek(ctx, positionMs)
}

func (s *PlayerService) SetVolume(ctx context.Context, volume int) error {
	return s.engine.SetVolume(ctx, volume)
}

func (s *PlayerService) SetShuffle(ctx context.Context, enabled bool) error {
	return s.engine.SetShuffle(ctx, enabled)
}

func (s *PlayerService) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	return s.engine.SetRepeat(ctx, mode)
}

func (s *PlayerService) AddToQueue(ctx context.Context, trackURI string) error {
	return s.engine.AddToQueue(ctx, trackURI)
}
