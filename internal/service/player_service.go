package service

import (
	"context"
	"strings"
	"sync"
	"time"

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

func isPlayableContextURI(uri string) bool {
	return strings.HasPrefix(uri, "spotify:playlist:") ||
		strings.HasPrefix(uri, "spotify:album:") ||
		strings.HasPrefix(uri, "spotify:artist:")
}

func (s *PlayerService) startPlaybackWithActivation(ctx context.Context, contextURI string, uris []string, offsetURI string, positionMs int64) error {
	eng := s.currentEngine()
	err := s.library.StartPlayback(ctx, contextURI, uris, offsetURI, positionMs, eng.State().DeviceName)
	if err == nil {
		return nil
	}

	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	activator, canActivate := eng.(interface{ Activate(context.Context) error })
	if !active && canActivate {
		if actErr := activator.Activate(ctx); actErr == nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
			return s.library.StartPlayback(ctx, contextURI, uris, offsetURI, positionMs, eng.State().DeviceName)
		}
	}
	return err
}

func (s *PlayerService) Play(ctx context.Context, uri string, contextURI string) error {
	u := strings.TrimSpace(uri)
	c := strings.TrimSpace(contextURI)

	if isPlayableContextURI(c) {
		if err := s.startPlaybackWithActivation(ctx, c, nil, u, 0); err == nil {
			return nil
		}
		return s.currentEngine().Play(ctx, u, c)
	}
	if isPlayableContextURI(u) {
		if err := s.startPlaybackWithActivation(ctx, u, nil, "", 0); err == nil {
			return nil
		}
		return s.currentEngine().Play(ctx, u, "")
	}

	engErr := s.currentEngine().Play(ctx, u, c)
	if engErr == nil {
		return nil
	}
	if u != "" {
		if err := s.startPlaybackWithActivation(ctx, "", []string{u}, u, 0); err == nil {
			return nil
		}
	}
	return engErr
}

func (s *PlayerService) PlayTracks(ctx context.Context, uris []string, startURI string) error {
	return s.PlayTracksAt(ctx, uris, startURI, 0)
}

func (s *PlayerService) PlayTracksAt(ctx context.Context, uris []string, startURI string, positionMs int64) error {
	seen := make(map[string]struct{}, len(uris))
	clean := make([]string, 0, len(uris))
	for _, raw := range uris {
		u := strings.TrimSpace(raw)
		if !strings.HasPrefix(u, "spotify:track:") {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		clean = append(clean, u)
	}

	start := strings.TrimSpace(startURI)
	if len(clean) == 0 && strings.HasPrefix(start, "spotify:track:") {
		clean = []string{start}
	}
	if len(clean) == 0 {
		return domain.ErrInvalidURI
	}

	idx := -1
	for i, u := range clean {
		if u == start {
			idx = i
			break
		}
	}

	var window []string
	if idx >= 0 {
		lo := max(0, idx-10)
		hi := min(len(clean), lo+50)
		window = clean[lo:hi]
	} else if strings.HasPrefix(start, "spotify:track:") {
		capLen := min(len(clean), 49)
		window = make([]string, 0, capLen+1)
		window = append(window, start)
		window = append(window, clean[:capLen]...)
	} else {
		window = clean[:min(len(clean), 50)]
	}

	err := s.startPlaybackWithActivation(ctx, "", window, start, positionMs)
	if err == nil {
		return nil
	}
	if start != "" {
		if engErr := s.currentEngine().Play(ctx, start, ""); engErr == nil {
			return nil
		}
	}
	return err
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
	eng := s.currentEngine()
	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	engErr := eng.Next(ctx)
	if active && engErr == nil {
		return nil
	}
	libErr := s.library.SkipNext(ctx)
	if engErr == nil || libErr == nil {
		return nil
	}
	return engErr
}

func (s *PlayerService) Prev(ctx context.Context) error {
	eng := s.currentEngine()
	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	engErr := eng.Prev(ctx)
	if active && engErr == nil {
		return nil
	}
	libErr := s.library.SkipPrev(ctx)
	if engErr == nil || libErr == nil {
		return nil
	}
	return engErr
}

func (s *PlayerService) Seek(ctx context.Context, positionMs int64) error {
	return s.currentEngine().Seek(ctx, positionMs)
}

func (s *PlayerService) SetVolume(ctx context.Context, volume int) error {
	eng := s.currentEngine()
	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	engErr := eng.SetVolume(ctx, volume)
	if active && engErr == nil {
		return nil
	}
	libErr := s.library.SetVolume(ctx, volume)
	if engErr == nil || libErr == nil {
		return nil
	}
	return engErr
}

func (s *PlayerService) SetShuffle(ctx context.Context, enabled bool) error {
	eng := s.currentEngine()
	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	engErr := eng.SetShuffle(ctx, enabled)
	if active && engErr == nil {
		if refresher, ok := eng.(interface{ RefreshQueue(context.Context) error }); ok {
			_ = refresher.RefreshQueue(ctx)
		}
		return nil
	}
	libErr := s.library.SetShuffle(ctx, enabled)
	if engErr == nil || libErr == nil {
		if refresher, ok := eng.(interface{ RefreshQueue(context.Context) error }); ok {
			_ = refresher.RefreshQueue(ctx)
		}
		return nil
	}
	return engErr
}

func (s *PlayerService) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	eng := s.currentEngine()
	active := false
	if checker, ok := eng.(interface{ IsActive() bool }); ok {
		active = checker.IsActive()
	}
	engErr := eng.SetRepeat(ctx, mode)
	if active && engErr == nil {
		return nil
	}
	libErr := s.library.SetRepeat(ctx, mode)
	if engErr == nil || libErr == nil {
		return nil
	}
	return engErr
}

func (s *PlayerService) GetQueue(ctx context.Context) ([]domain.Track, error) {
	eng := s.currentEngine()
	if refresher, ok := eng.(interface{ RefreshQueue(context.Context) error }); ok {
		go func() {
			rctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = refresher.RefreshQueue(rctx)
		}()
	}

	q := eng.State().Queue
	if len(q) > 0 && q[0].Name != "" {
		n := min(50, len(q))
		out := make([]domain.Track, n)
		copy(out, q[:n])
		return out, nil
	}
	return s.library.GetPlayerQueue(ctx)
}

func (s *PlayerService) ClearUserQueue(ctx context.Context) error {
	eng := s.currentEngine()
	state := eng.State()
	if state.IsJam {
		return nil
	}

	count := 0
	for _, t := range state.Queue {
		if t.QueueSource != "queue" {
			break
		}
		count++
		if count >= 50 {
			break
		}
	}
	if count == 0 {
		return nil
	}

	origVol := state.Volume
	wasPlaying := state.Status == domain.StatusPlaying
	curURI := ""
	if state.Track != nil {
		curURI = state.Track.URI
	}
	posMs := state.PositionMs
	ctxURI := state.ContextURI

	remainingContextURIs := make([]string, 0, len(state.Queue))
	for _, t := range state.Queue {
		if t.QueueSource != "queue" && t.URI != "" {
			remainingContextURIs = append(remainingContextURIs, t.URI)
		}
	}

	_ = eng.SetVolume(ctx, 0)
	defer func() {
		restoreCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = eng.SetVolume(restoreCtx, origVol)
	}()

	for i := 0; i < count; i++ {
		_ = eng.Next(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(90 * time.Millisecond):
		}
	}

	if isPlayableContextURI(ctxURI) && curURI != "" {
		_ = s.startPlaybackWithActivation(ctx, ctxURI, nil, curURI, posMs)
	} else if curURI != "" {
		uris := make([]string, 0, 1+len(remainingContextURIs))
		uris = append(uris, curURI)
		uris = append(uris, remainingContextURIs...)
		_ = s.PlayTracksAt(ctx, uris, curURI, posMs)
	}

	if !wasPlaying {
		_ = eng.Pause(ctx)
	}

	_ = s.RefreshQueue(ctx)
	return nil
}

func (s *PlayerService) AddToQueue(ctx context.Context, trackURI string) error {
	eng := s.currentEngine()
	if err := eng.AddToQueue(ctx, trackURI); err != nil {
		return err
	}
	if refresher, ok := eng.(interface{ RefreshQueue(context.Context) error }); ok {
		_ = refresher.RefreshQueue(ctx)
	}
	return nil
}

func (s *PlayerService) RefreshQueue(ctx context.Context) error {
	if refresher, ok := s.currentEngine().(interface{ RefreshQueue(context.Context) error }); ok {
		return refresher.RefreshQueue(ctx)
	}
	return nil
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
	if err := s.library.EndOrLeaveJam(ctx); err != nil {
		if deactivator, ok := s.currentEngine().(interface{ Deactivate(context.Context) error }); ok {
			return deactivator.Deactivate(ctx)
		}
		return err
	}
	return nil
}
