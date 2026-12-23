package spotify

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"spotygo/internal/domain"

	"github.com/devgianlu/go-librespot/daemon"
)

type bridgeServer struct {
	log             *slog.Logger
	bus             domain.EventBus
	emitPlayerState bool

	requests  chan daemon.ApiRequest
	closeOnce sync.Once
	closed    chan struct{}

	mu       sync.RWMutex
	state    domain.PlayerState
	auth     domain.AuthStatus
	authCode *domain.DeviceAuthInfo
}

var _ daemon.ApiServer = (*bridgeServer)(nil)

func newBridgeServer(log *slog.Logger, bus domain.EventBus, deviceName string, emitPlayerState bool) *bridgeServer {
	return &bridgeServer{
		log:             log,
		bus:             bus,
		emitPlayerState: emitPlayerState,
		requests:        make(chan daemon.ApiRequest, 16),
		closed:          make(chan struct{}),
		state: domain.PlayerState{
			Status:     domain.StatusStopped,
			Volume:     80,
			Repeat:     domain.RepeatOff,
			DeviceName: deviceName,
		},
	}
}

func (b *bridgeServer) Receive() <-chan daemon.ApiRequest {
	return b.requests
}

func (b *bridgeServer) Close() error {
	b.closeOnce.Do(func() {
		close(b.closed)
	})
	return nil
}

func (b *bridgeServer) Request(ctx context.Context, reqType daemon.ApiRequestType, data any) (any, error) {
	req, wait := daemon.NewApiRequest(reqType, data)

	select {
	case b.requests <- req:
	case <-b.closed:
		return nil, domain.ErrNotAuthenticated
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	return wait(ctx)
}

func (b *bridgeServer) SetAuthCode(auth *daemon.ApiDeviceAuth) {
	var info *domain.DeviceAuthInfo
	if auth != nil {
		info = &domain.DeviceAuthInfo{
			URL:       auth.Url,
			Code:      auth.Code,
			ExpiresAt: auth.ExpiresAt.Format(time.RFC3339),
		}
	}

	b.mu.Lock()
	b.authCode = info
	b.mu.Unlock()

	if b.bus != nil {
		b.bus.Emit(domain.EventAuthCode, info)
	}
}

func (b *bridgeServer) Emit(ev *daemon.ApiEvent) {
	if ev == nil {
		return
	}

	now := time.Now().UnixMilli()

	switch ev.Type {
	case daemon.ApiEventTypePlaybackReady:
		go b.syncStatus()
		return

	case daemon.ApiEventTypePlaybackError:
		if data, ok := ev.Data.(daemon.ApiEventDataPlaybackError); ok {
			b.emitError(mapPlaybackError(data))
		}
		return
	}

	b.mu.Lock()
	switch ev.Type {
	case daemon.ApiEventTypeMetadata:
		if meta, ok := ev.Data.(daemon.ApiEventDataMetadata); ok {
			apiTrack := daemon.ApiTrack(meta)
			track := mapApiTrack(&apiTrack)
			b.state.Track = track
			b.state.DurationMs = track.DurationMs
			b.state.PositionMs = apiTrack.Position
			b.state.UpdatedAtMs = now
		}

	case daemon.ApiEventTypeWillPlay:
		b.state.Status = domain.StatusLoading
		b.state.UpdatedAtMs = now

	case daemon.ApiEventTypePlaying:
		b.state.Status = domain.StatusPlaying
		if data, ok := ev.Data.(daemon.ApiEventDataPlaying); ok {
			b.state.ContextURI = data.ContextUri
			b.state.IsJam = strings.HasPrefix(b.state.ContextURI, "spotify:list:jam-list:")
		}
		b.state.UpdatedAtMs = now

	case daemon.ApiEventTypePaused:
		b.state.Status = domain.StatusPaused
		b.state.PositionMs = b.currentInterpolatedPositionLocked(now)
		b.state.UpdatedAtMs = now

	case daemon.ApiEventTypeStopped, daemon.ApiEventTypeNotPlaying, daemon.ApiEventTypeInactive:
		b.state.Status = domain.StatusStopped
		b.state.PositionMs = 0
		b.state.UpdatedAtMs = now

	case daemon.ApiEventTypeSeek:
		if data, ok := ev.Data.(daemon.ApiEventDataSeek); ok {
			b.state.PositionMs = int64(data.Position)
			if data.Duration > 0 {
				b.state.DurationMs = int64(data.Duration)
			}
			b.state.UpdatedAtMs = now
		}

	case daemon.ApiEventTypeVolume:
		if data, ok := ev.Data.(daemon.ApiEventDataVolume); ok && data.Max > 0 {
			b.state.Volume = int((data.Value * 100) / data.Max)
		}

	case daemon.ApiEventTypeShuffleContext:
		if data, ok := ev.Data.(daemon.ApiEventDataShuffleContext); ok {
			b.state.Shuffle = data.Value
		}

	case daemon.ApiEventTypeRepeatContext:
		if data, ok := ev.Data.(daemon.ApiEventDataRepeatContext); ok {
			if data.Value {
				b.state.Repeat = domain.RepeatContext
			} else if b.state.Repeat == domain.RepeatContext {
				b.state.Repeat = domain.RepeatOff
			}
		}

	case daemon.ApiEventTypeRepeatTrack:
		if data, ok := ev.Data.(daemon.ApiEventDataRepeatTrack); ok {
			if data.Value {
				b.state.Repeat = domain.RepeatTrack
			} else if b.state.Repeat == domain.RepeatTrack {
				b.state.Repeat = domain.RepeatOff
			}
		}

	default:
		b.mu.Unlock()
		return
	}

	snapshot := b.state
	b.mu.Unlock()

	b.emitState(snapshot)
}

func (b *bridgeServer) syncStatus() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	raw, err := b.Request(ctx, daemon.ApiRequestTypeStatus, nil)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			b.log.Warn("sync status failed", "error", err)
		}
		return
	}

	status, ok := raw.(*daemon.ApiStatus)
	if !ok || status == nil {
		return
	}

	now := time.Now().UnixMilli()

	b.mu.Lock()
	b.auth = domain.AuthStatus{
		Authenticated: status.Username != "",
		Username:      status.Username,
		DisplayName:   status.Username,
		IsPremium:     true,
	}
	b.authCode = nil

	b.state.DeviceName = status.DeviceName
	if status.ContextUri != nil {
		b.state.ContextURI = *status.ContextUri
		b.state.IsJam = strings.HasPrefix(b.state.ContextURI, "spotify:list:jam-list:")
	}
	if status.VolumeSteps > 0 {
		b.state.Volume = int((status.Volume * 100) / status.VolumeSteps)
	}
	b.state.Shuffle = status.ShuffleContext
	switch {
	case status.RepeatTrack:
		b.state.Repeat = domain.RepeatTrack
	case status.RepeatContext:
		b.state.Repeat = domain.RepeatContext
	default:
		b.state.Repeat = domain.RepeatOff
	}

	switch {
	case status.Stopped:
		b.state.Status = domain.StatusStopped
	case status.Buffering:
		b.state.Status = domain.StatusLoading
	case status.Paused:
		b.state.Status = domain.StatusPaused
	default:
		b.state.Status = domain.StatusPlaying
	}

	if status.Track != nil {
		track := mapApiTrack(status.Track)
		b.state.Track = track
		b.state.DurationMs = track.DurationMs
		b.state.PositionMs = status.Track.Position
	}
	b.state.UpdatedAtMs = now

	authSnap := b.auth
	stateSnap := b.state
	b.mu.Unlock()

	if b.bus != nil {
		b.bus.Emit(domain.EventAuthCode, nil)
		b.bus.Emit(domain.EventAuthChanged, authSnap)
		if b.emitPlayerState {
			b.bus.Emit(domain.EventPlayerState, stateSnap)
		}
	}
}

func (b *bridgeServer) State() domain.PlayerState {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.state
}

func (b *bridgeServer) AuthStatus() domain.AuthStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.auth
}

func (b *bridgeServer) currentInterpolatedPositionLocked(now int64) int64 {
	if b.state.Status != domain.StatusPlaying || b.state.UpdatedAtMs == 0 {
		return b.state.PositionMs
	}
	pos := b.state.PositionMs + (now - b.state.UpdatedAtMs)
	if b.state.DurationMs > 0 && pos > b.state.DurationMs {
		return b.state.DurationMs
	}
	if pos < 0 {
		return 0
	}
	return pos
}

func (b *bridgeServer) emitState(state domain.PlayerState) {
	if b.bus != nil && b.emitPlayerState {
		b.bus.Emit(domain.EventPlayerState, state)
	}
}

func (b *bridgeServer) emitError(appErr *domain.AppError) {
	if b.bus != nil && appErr != nil {
		b.bus.Emit(domain.EventAppError, appErr)
	}
}

func mapApiTrack(t *daemon.ApiTrack) *domain.Track {
	if t == nil {
		return nil
	}

	artists := make([]domain.Artist, 0, len(t.ArtistNames))
	for i, name := range t.ArtistNames {
		uri := ""
		if i < len(t.ArtistUris) {
			uri = t.ArtistUris[i]
		}
		artists = append(artists, domain.Artist{
			ID:   extractSpotifyID(uri),
			URI:  uri,
			Name: name,
		})
	}

	coverURL := ""
	if t.AlbumCoverUrl != nil {
		coverURL = *t.AlbumCoverUrl
	}

	return &domain.Track{
		ID:      extractSpotifyID(t.Uri),
		URI:     t.Uri,
		Name:    t.Name,
		Artists: artists,
		Album: domain.Album{
			ID:       extractSpotifyID(t.AlbumUri),
			URI:      t.AlbumUri,
			Name:     t.AlbumName,
			ImageURL: coverURL,
		},
		DurationMs: int64(t.Duration),
	}
}

func extractSpotifyID(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func mapPlaybackError(data daemon.ApiEventDataPlaybackError) *domain.AppError {
	msg := strings.ToLower(data.Message + " " + data.Kind)
	switch {
	case strings.Contains(msg, "premium") || strings.Contains(msg, "aes key with code 1"):
		return domain.NewAppError(domain.ErrCodePremiumRequired, "Spotify отклонил ключ аудио (нужен Premium или есть ограничение аккаунта)", domain.ErrPremiumRequired)
	case strings.Contains(msg, "network") || strings.Contains(msg, "timeout") || strings.Contains(msg, "eof"):
		return domain.NewAppError(domain.ErrCodeNetwork, "Потеряна связь со Spotify", domain.ErrNetwork)
	case data.Unplayable:
		return domain.NewAppError(domain.ErrCodeTrackUnavailable, "Трек недоступен для воспроизведения", domain.ErrTrackUnavailable)
	default:
		text := data.Message
		if text == "" {
			text = "Ошибка воспроизведения"
		}
		return domain.NewAppError(domain.ErrCodeUnknown, text, nil)
	}
}
