package service

import (
	"context"
	"strings"

	"spotygo/internal/domain"
	"spotygo/internal/playback"
)

type PlayerService struct {
	player  *playback.Player
	engine  domain.PlayerEngine
	library domain.LibraryProvider
}

func NewPlayerService(player *playback.Player, engine domain.PlayerEngine, library domain.LibraryProvider) *PlayerService {
	return &PlayerService{player: player, engine: engine, library: library}
}

func (s *PlayerService) GetState() domain.PlayerState {
	return s.player.State()
}

func (s *PlayerService) PlayTrack(ctx context.Context, trackURI string) error {
	if !strings.HasPrefix(trackURI, "spotify:track:") {
		return domain.ErrInvalidURI
	}
	return s.player.PlayTrack(ctx, trackURI)
}

func (s *PlayerService) PlayContext(ctx context.Context, contextURI, trackURI string) error {
	if !strings.HasPrefix(contextURI, "spotify:") {
		return domain.ErrInvalidURI
	}
	return s.player.PlayContext(ctx, contextURI, trackURI)
}

func (s *PlayerService) PlayTracks(ctx context.Context, tracks []domain.Track, startURI, sourceURI string) error {
	return s.player.PlayTracks(ctx, tracks, startURI, sourceURI)
}

func (s *PlayerService) PlayWave(ctx context.Context) error {
	return s.player.PlayWave(ctx)
}

func (s *PlayerService) PlayRadio(ctx context.Context, seed domain.Track) error {
	return s.player.PlayRadio(ctx, seed)
}

func (s *PlayerService) TogglePlay(ctx context.Context) error {
	return s.player.Toggle(ctx)
}

func (s *PlayerService) Next(ctx context.Context) error {
	return s.player.Next(ctx)
}

func (s *PlayerService) Prev(ctx context.Context) error {
	return s.player.Prev(ctx)
}

func (s *PlayerService) Seek(ctx context.Context, positionMs int64) error {
	return s.engine.Seek(ctx, positionMs)
}

func (s *PlayerService) SetVolume(ctx context.Context, volume int) error {
	return s.player.SetVolume(ctx, volume)
}

func (s *PlayerService) SetShuffle(ctx context.Context, enabled bool) error {
	return s.player.SetShuffle(ctx, enabled)
}

func (s *PlayerService) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	return s.player.SetRepeat(ctx, mode)
}

func (s *PlayerService) AddToQueue(ctx context.Context, track domain.Track) error {
	return s.player.Enqueue(ctx, track)
}

func (s *PlayerService) RemoveFromQueue(queueID string) {
	s.player.Dequeue(queueID)
}

func (s *PlayerService) ClearQueue() {
	s.player.ClearQueue()
}

func (s *PlayerService) PlayQueued(ctx context.Context, track domain.Track) error {
	return s.player.PlayQueued(ctx, track)
}

func (s *PlayerService) GetConnectDevices(ctx context.Context) ([]domain.ConnectDevice, error) {
	return s.library.GetConnectDevices(ctx)
}

func (s *PlayerService) TransferPlayback(ctx context.Context, deviceID string) error {
	return s.player.Transfer(ctx, deviceID)
}

func (s *PlayerService) GetJamInfo(ctx context.Context) (domain.JamInfo, error) {
	info, err := s.library.GetJamInfo(ctx)
	if info.Members == nil {
		info.Members = []domain.JamMember{}
	}
	info.Active = info.Active || s.player.State().IsJam
	return info, err
}

func (s *PlayerService) SetJamControl(ctx context.Context, allow bool) error {
	return s.library.SetJamControl(ctx, allow)
}

func (s *PlayerService) EndOrLeaveJam(ctx context.Context) error {
	if err := s.library.EndOrLeaveJam(ctx); err != nil {
		return s.engine.Deactivate(ctx)
	}
	return nil
}
