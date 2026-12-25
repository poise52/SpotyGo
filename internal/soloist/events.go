package soloist

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"spotygo/internal/domain"
)

func (e *Engine) handleMessage(ctx context.Context, raw []byte) {
	var env wsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		e.log.Warn("decode soloist envelope failed", "error", err)
		return
	}

	switch env.Type {
	case "auth_state":
		decodeEvent(e, raw, func(msg wsAuthState) { e.onAuthState(ctx, msg) })
	case "playback_state":
		decodeEvent(e, raw, func(msg wsPlaybackState) { e.onPlaybackState(ctx, msg) })
	case "playback_changed":
		decodeEvent(e, raw, func(msg wsPlaybackChanged) { e.onPlaybackChanged(ctx, msg) })
	case "track_changed":
		decodeEvent(e, raw, func(msg wsTrackChanged) { e.onTrackChanged(ctx, msg) })
	case "context_changed":
		decodeEvent(e, raw, func(msg wsContextChanged) { e.onContextChanged(ctx, msg) })
	case "queue_changed":
		decodeEvent(e, raw, func(msg wsQueueChanged) { e.onQueueChanged(ctx, msg) })
	case "position_sync":
		decodeEvent(e, raw, func(msg wsPositionSync) {
			e.mutate(func(state *domain.PlayerState) { applyPosition(state, msg.Position) })
		})
	case "options_changed":
		decodeEvent(e, raw, func(msg wsOptionsChanged) {
			e.mutate(func(state *domain.PlayerState) { applyOptions(state, msg.Options) })
		})
	case "volume_changed":
		decodeEvent(e, raw, e.onVolumeChanged)
	case "device_changed":
		decodeEvent(e, raw, e.onDeviceChanged)
	case "error":
		decodeEvent(e, raw, e.onError)
	}
}

func decodeEvent[T any](e *Engine, raw []byte, handle func(T)) {
	var msg T
	if err := json.Unmarshal(raw, &msg); err != nil {
		e.log.Warn("decode soloist event failed", "error", err)
		return
	}
	handle(msg)
}

func (e *Engine) mutate(change func(*domain.PlayerState)) {
	e.mu.Lock()
	change(&e.state)
	e.mu.Unlock()
	e.notify(false)
}

func (e *Engine) onAuthState(ctx context.Context, msg wsAuthState) {
	e.mu.Lock()
	justLoggedIn := msg.LoggedIn && !e.loggedIn
	e.loggedIn = msg.LoggedIn
	e.isActive = msg.IsActive
	if msg.DeviceName != "" {
		e.state.DeviceName = msg.DeviceName
	}
	e.mu.Unlock()
	e.notify(false)
	e.trackLink(msg.LoggedIn)
	if justLoggedIn {
		e.requestSnapshot(ctx)
	}
}

func (e *Engine) onDeviceChanged(msg wsDeviceChanged) {
	e.mu.Lock()
	e.isActive = msg.IsActive
	if msg.DeviceName != "" {
		e.state.DeviceName = msg.DeviceName
	}
	e.mu.Unlock()
	e.notify(false)
}

func (e *Engine) onPlaybackState(ctx context.Context, msg wsPlaybackState) {
	e.mu.Lock()
	trackStarted := e.applyItemLocked(msg.Item)
	idle := msg.Status == "idle"
	if msg.Item.URI == "" && idle {
		e.state.Track = nil
		e.state.DurationMs = 0
	}
	e.state.Status = mapStatus(msg.Status)
	applyContext(&e.state, msg.Context)
	applyPosition(&e.state, msg.Position)
	applyOptions(&e.state, msg.Options)
	applyActions(&e.state, msg.AvailableActions)
	e.isActive = msg.IsActive
	e.applyVolumeLocked(msg.Volume)
	needsQueue := !idle && len(e.state.Queue) == 0
	e.mu.Unlock()
	if msg.IsActive {
		e.volume.remember(msg.Volume)
	}

	e.notify(trackStarted)
	if needsQueue {
		e.scheduleQueueRefresh(ctx)
	}
}

func (e *Engine) onPlaybackChanged(ctx context.Context, msg wsPlaybackChanged) {
	e.mutate(func(state *domain.PlayerState) {
		now := time.Now().UnixMilli()
		state.PositionMs = state.PositionAt(now)
		state.UpdatedAtMs = now
		state.Status = mapStatus(msg.Status)
	})
	e.scheduleRemoteStateCheck(ctx)
}

func (e *Engine) onTrackChanged(ctx context.Context, msg wsTrackChanged) {
	if msg.Item.URI == "" {
		return
	}
	e.mu.Lock()
	if e.applyItemLocked(msg.Item) {
		e.state.PositionMs = 0
		e.state.UpdatedAtMs = time.Now().UnixMilli()
	}
	e.mu.Unlock()
	e.notify(true)
	e.scheduleQueueRefresh(ctx)
	e.scheduleRemoteStateCheck(ctx)
}

func (e *Engine) applyItemLocked(item wsItem) bool {
	track := mapItemToTrack(item)
	if track == nil {
		return false
	}
	previous := e.state.Track
	changed := previous == nil || previous.URI != track.URI
	if track.Name == "" {
		if known, ok := e.knownTracksLocked()[track.URI]; ok {
			track = &known
		}
	}
	e.state.Track = track
	if changed && len(e.state.Queue) > 0 && e.state.Queue[0].URI == track.URI {
		e.state.Queue = slices.Clone(e.state.Queue[1:])
	}
	if track.DurationMs > 0 || changed {
		e.state.DurationMs = track.DurationMs
	}
	return changed
}

func (e *Engine) onVolumeChanged(msg wsVolumeChanged) {
	e.mu.Lock()
	e.applyVolumeLocked(msg.Volume)
	active := e.isActive
	e.mu.Unlock()
	if active {
		e.volume.remember(msg.Volume)
	}
	e.notify(false)
}

func (e *Engine) applyVolumeLocked(percent int) {
	restored := e.state.Status == domain.StatusPaused && percent == e.volume.recall()
	if e.isActive || restored || e.state.Status == domain.StatusStopped {
		e.state.Volume = e.scale.fromEngine(percent)
	} else {
		e.state.Volume = domain.ClampVolume(percent)
	}
}

func (e *Engine) onContextChanged(ctx context.Context, msg wsContextChanged) {
	e.mutate(func(state *domain.PlayerState) { applyContext(state, msg.Context) })
	e.scheduleQueueRefresh(ctx)
}

func (e *Engine) onQueueChanged(ctx context.Context, msg wsQueueChanged) {
	e.mu.Lock()
	complete := e.queueRequests > 0 || len(msg.Upcoming) != queueBroadcastLimit
	e.queueRequests = max(0, e.queueRequests-1)
	accept := complete || len(e.state.Queue) <= queueBroadcastLimit
	if accept {
		known := e.knownTracksLocked()
		e.state.Queue = mapQueueEntries(msg.Upcoming, known)
		e.state.Previous = mapQueueEntries(msg.Previous, known)
	}
	e.mu.Unlock()

	if accept {
		e.notify(false)
	}
	if !complete {
		e.scheduleQueueRefresh(ctx)
	}
}

func (e *Engine) knownTracksLocked() map[string]domain.Track {
	known := make(map[string]domain.Track, len(e.state.Queue)+len(e.state.Previous)+1)
	remember := func(track domain.Track) {
		if track.Name != "" {
			known[track.URI] = track
		}
	}
	for _, track := range e.state.Previous {
		remember(track)
	}
	for _, track := range e.state.Queue {
		remember(track)
	}
	if e.state.Track != nil {
		remember(*e.state.Track)
	}
	return known
}

func (e *Engine) onError(msg wsError) {
	e.mu.Lock()
	e.queueRequests = 0
	e.mu.Unlock()
	e.reportError(msg.Message)
}

func applyContext(state *domain.PlayerState, context wsContext) {
	state.ContextURI = context.URI
	state.IsJam = strings.HasPrefix(context.URI, jamContextPrefix)
}

func applyPosition(state *domain.PlayerState, position wsPosition) {
	state.PositionMs = max(0, position.PositionMs)
	state.UpdatedAtMs = position.TimestampMs
	if state.UpdatedAtMs == 0 {
		state.UpdatedAtMs = time.Now().UnixMilli()
	}
}

func applyOptions(state *domain.PlayerState, options wsOptions) {
	state.Shuffle = options.Shuffle
	state.Repeat = mapRepeat(options.Repeat)
}

func applyActions(state *domain.PlayerState, actions wsActions) {
	_, state.CanShuffle = actions["shuffle"]
	_, state.CanRepeat = actions["set_repeat"]
}
