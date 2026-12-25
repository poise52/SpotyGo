package playback

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const (
	likedTracksURI     = "spotify:collection:tracks"
	remoteWindow       = 50
	remoteWindowBefore = 10
	deviceLookupTries  = 4
	jamExitTimeout     = 2 * time.Second
	deviceLookupDelay  = 400 * time.Millisecond
)

func (p *Player) PlayTrack(ctx context.Context, uri string) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()

	if handled, err := p.playRemotely(ctx, domain.PlaybackRequest{TrackURIs: []string{uri}}); handled {
		return err
	}
	return p.playNative(ctx, func() error { return p.engine.Play(ctx, uri, "") })
}

func (p *Player) PlayContext(ctx context.Context, contextURI, trackURI string) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return p.playContext(ctx, contextURI, trackURI)
}

func (p *Player) playContext(ctx context.Context, contextURI, trackURI string) error {
	request := domain.PlaybackRequest{ContextURI: contextURI}
	if supportsOffset(contextURI) {
		request.OffsetURI = trackURI
	}
	if handled, err := p.playRemotely(ctx, request); handled {
		return err
	}
	return p.playNative(ctx, func() error {
		if p.State().IsJam {
			if err := p.leaveJamContext(ctx, contextURI); err != nil || request.OffsetURI == "" {
				return err
			}
		}
		if request.OffsetURI == "" {
			return p.engine.Play(ctx, contextURI, "")
		}
		return p.startOnEngineDevice(ctx, request)
	})
}

func (p *Player) playNative(ctx context.Context, start func() error) error {
	if err := p.activate(ctx); err != nil {
		return err
	}
	if err := p.restoreEngineModes(ctx); err != nil {
		return err
	}
	if err := p.launchTrack(ctx, start); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dropSourceLocked()
	p.publishLocked()
	return nil
}

func (p *Player) restoreEngineModes(ctx context.Context) error {
	p.mu.Lock()
	list, view, raw := p.list, p.view, p.raw
	p.mu.Unlock()
	if list == nil {
		return nil
	}
	if view.Shuffle != raw.Shuffle {
		if err := p.engine.SetShuffle(ctx, view.Shuffle); err != nil {
			return err
		}
	}
	if view.Repeat != raw.Repeat {
		return p.engine.SetRepeat(ctx, view.Repeat)
	}
	return nil
}

func (p *Player) PlayTracks(ctx context.Context, tracks []domain.Track, startURI, sourceURI string) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return p.playTracks(ctx, tracks, startURI, sourceURI)
}

func (p *Player) playTracks(ctx context.Context, tracks []domain.Track, startURI, sourceURI string) error {
	p.mu.Lock()
	tracks, nextOffset := p.loadedTracksLocked(sourceURI, tracks)
	list, err := newTrackList(sourceURI, tracks, startURI, p.view.Shuffle, p.view.Repeat == domain.RepeatContext, p.nextID)
	jam, repeatsContext := p.raw.IsJam, p.raw.Repeat == domain.RepeatContext
	p.mu.Unlock()
	if err != nil {
		return err
	}

	current := list.current().URI
	remote := domain.PlaybackRequest{TrackURIs: windowAround(tracks, current), OffsetURI: current}
	if handled, err := p.playRemotely(ctx, remote); handled {
		return err
	}
	if err := p.activate(ctx); err != nil {
		return err
	}
	if jam && p.leaveJamContext(ctx, list.current().Album.URI) == nil {
		jam = false
	}
	if !jam && repeatsContext {
		if err := p.engine.SetRepeat(ctx, domain.RepeatOff); err != nil {
			return err
		}
	}
	if err := p.launchTrack(ctx, func() error { return p.engine.Play(ctx, current, "") }); err != nil {
		return err
	}
	if jam {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.dropSourceLocked()
	p.list = list
	p.sourceStarted = time.Now()
	if nextOffset > 0 {
		list.nextOffset = nextOffset
		p.extendLocked(list)
	}
	p.publishLocked()
	p.armHandoffLocked()
	return nil
}

func (p *Player) loadedTracksLocked(sourceURI string, tracks []domain.Track) ([]domain.Track, int) {
	switch {
	case sourceURI != likedTracksURI:
		return tracks, 0
	case p.list == nil || p.list.source != sourceURI || !p.list.continues(tracks):
		return tracks, len(tracks)
	}
	return slices.Clone(p.list.items), p.list.nextOffset
}

func (p *Player) extendLocked(list *trackList) {
	ctx, stop := context.WithCancel(p.ctx)
	p.stopExtend = stop
	go p.extendList(ctx, list, list.nextOffset)
}

func (p *Player) extendList(ctx context.Context, list *trackList, offset int) {
	delay := retryMin
	for {
		page, err := p.catalog.GetContextTracks(ctx, list.source, offset, upcomingLimit)
		if errors.Is(err, domain.ErrNotAuthenticated) {
			return
		}
		if err != nil {
			if ctx.Err() == nil && delay == retryMin {
				p.log.Warn("extend track list failed, will retry", "source", list.source, "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			delay = min(2*delay, retryMax)
			continue
		}
		delay = retryMin
		offset += page.Limit
		finished := page.Limit <= 0 || offset >= page.Total

		p.mu.Lock()
		if ctx.Err() != nil || p.list != list {
			p.mu.Unlock()
			return
		}
		short := len(list.upcoming(upcomingLimit)) < upcomingLimit
		list.append(page.Items, p.nextID)
		list.nextOffset = offset
		if finished {
			list.nextOffset = 0
		}
		p.settleHandoffLocked()
		if short || finished || list.shuffled {
			p.publishLocked()
			p.armHandoffLocked()
		}
		p.mu.Unlock()
		if finished {
			return
		}
	}
}

func (p *Player) PlayQueued(ctx context.Context, track domain.Track) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if err := p.wake(ctx); err != nil {
		return err
	}

	p.mu.Lock()
	if queued, place := p.takeQueuedLocked(track.QueueID); place >= 0 {
		p.mu.Unlock()
		return p.playFromQueue(ctx, queued, place)
	}
	if track.QueueID != "" && p.list != nil && p.list.positionOf(track.QueueID) >= 0 {
		p.mu.Unlock()
		return p.playFromList(ctx, track)
	}
	pending := p.handoff
	handed := pending.promises(track)
	if handed || track.QueueSource == domain.QueueSourceUser {
		position := indexQueued(p.raw.Queue, track.URI)
		p.mu.Unlock()
		if position < 0 && !handed {
			return domain.ErrTrackUnavailable
		}
		return p.skipToQueued(ctx, max(0, position), pending)
	}
	contextURI, native, current := p.raw.ContextURI, slices.Clone(p.view.Queue), p.station
	p.mu.Unlock()

	position := slices.IndexFunc(native, func(item domain.Track) bool {
		return item.QueueID == "" && item.URI == track.URI && item.QueueSource == track.QueueSource
	})
	switch {
	case position < 0:
		return domain.ErrTrackUnavailable
	case position == 0:
		return p.engine.Next(ctx)
	case track.QueueSource == domain.QueueSourceContext && supportsOffset(contextURI):
		return p.playContext(ctx, contextURI, track.URI)
	}
	tail := slices.DeleteFunc(native[position:], func(item domain.Track) bool {
		return item.QueueID != "" || item.QueueSource != track.QueueSource
	})
	if current == nil {
		return p.playTracks(ctx, tail, track.URI, contextURI)
	}
	if err := p.playTracks(ctx, tail, track.URI, current.uri); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enterStationLocked(current)
	return nil
}

func (p *Player) playFromQueue(ctx context.Context, track domain.Track, place int) error {
	p.mu.Lock()
	direct := p.list != nil || p.raw.Track == nil
	pending := p.handoff
	p.mu.Unlock()

	if !direct {
		if err := p.handOver(ctx, &handoff{track: track, place: place}); err != nil {
			return err
		}
		p.waitFor(ctx, handoffTimeout, func() bool {
			return p.handoff == nil || indexQueued(p.raw.Queue, track.URI) >= 0
		})
		p.mu.Lock()
		position := lastQueued(p.raw.Queue, track.URI)
		p.mu.Unlock()
		return p.skipToQueued(ctx, max(0, position), pending)
	}

	err := p.activate(ctx)
	if err == nil {
		err = p.launchTrack(ctx, func() error { return p.engine.Play(ctx, track.URI, "") })
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.returnQueuedLocked(track, place)
	} else {
		p.outsideList = p.list != nil
	}
	p.publishLocked()
	return err
}

func (p *Player) skip(ctx context.Context) error {
	p.mu.Lock()
	starts := p.starts
	p.mu.Unlock()
	if err := p.engine.Next(ctx); err != nil {
		return err
	}
	p.waitFor(ctx, handoffTimeout, func() bool { return p.starts != starts })
	return nil
}

func (p *Player) skipToQueued(ctx context.Context, position int, pending *handoff) error {
	p.mu.Lock()
	passed := slices.Clone(p.raw.Queue[:min(position, len(p.raw.Queue))])
	list, place := p.list, ""
	if list != nil {
		place = list.current().QueueID
	}
	p.mu.Unlock()

	for range position + 1 {
		if err := p.skip(ctx); err != nil {
			return err
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if len(passed) == 0 || !p.active || p.raw.IsJam {
		return nil
	}
	if handed := indexPending(passed, pending); handed >= 0 {
		if !pending.fromList {
			passed[handed] = pending.track
		} else {
			passed = slices.Delete(passed, handed, handed+1)
			if list != nil && p.list == list {
				list.moveTo(place)
				p.outsideList = true
			}
		}
	}
	p.adoptLocked(passed)
	p.publishLocked()
	p.armHandoffLocked()
	return nil
}

func indexPending(tracks []domain.Track, pending *handoff) int {
	if pending == nil {
		return -1
	}
	return indexQueued(tracks, pending.track.URI)
}

func (p *Player) playFromList(ctx context.Context, track domain.Track) error {
	p.mu.Lock()
	list, outside := p.list, p.outsideList
	if list == nil {
		p.mu.Unlock()
		return domain.ErrTrackUnavailable
	}
	previous := list.current()
	list.moveTo(track.QueueID)
	p.mu.Unlock()

	err := p.playListCurrent(ctx)
	if err == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list == list {
		list.moveTo(previous.QueueID)
		p.outsideList = outside
		if !outside {
			p.followEngineLocked()
		}
		p.publishLocked()
	}
	return err
}

func (p *Player) playListCurrent(ctx context.Context) error {
	if err := p.activate(ctx); err != nil {
		return err
	}
	p.mu.Lock()
	if p.list == nil {
		p.mu.Unlock()
		return domain.ErrTrackUnavailable
	}
	uri := p.list.current().URI
	p.sourceStarted = time.Now()
	p.outsideList = false
	p.mu.Unlock()
	return p.launchTrack(ctx, func() error { return p.engine.Play(ctx, uri, "") })
}

func (p *Player) Toggle(ctx context.Context) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()

	p.mu.Lock()
	idle, hasList := p.raw.Track == nil, p.list != nil
	current := p.station
	stalled := current != nil && current.stalled() && p.raw.Status != domain.StatusPlaying
	queued, place := domain.Track{}, -1
	if idle && !hasList && len(p.queue) > 0 {
		queued, place = p.takeQueuedLocked(p.queue[0].QueueID)
	}
	p.mu.Unlock()

	switch {
	case stalled:
		return p.advanceStation(ctx, current)
	case place >= 0:
		return p.playFromQueue(ctx, queued, place)
	case idle && hasList:
		return p.playListCurrent(ctx)
	}
	return p.engine.TogglePlay(ctx)
}

func (p *Player) Stop(ctx context.Context) error {
	p.mu.Lock()
	p.endSession()
	p.session, p.endSession = context.WithCancel(p.ctx)
	p.mu.Unlock()

	p.operations.Lock()
	defer p.operations.Unlock()

	p.mu.Lock()
	p.dropSourceLocked()
	p.queue = nil
	p.history = nil
	p.handoff = nil
	p.stranded = nil
	p.endLaunchLocked()
	p.interrupted = nil
	p.deviceID = ""
	p.remoteID = ""
	p.publishLocked()
	p.armHandoffLocked()
	p.mu.Unlock()

	if err := p.sessions.Save(domain.PlaybackSession{}); err != nil {
		p.log.Warn("clear playback session failed", "error", err)
	}
	return p.engine.Deactivate(ctx)
}

func (p *Player) Next(ctx context.Context) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if err := p.wake(ctx); err != nil {
		return err
	}

	p.mu.Lock()
	active := p.active
	p.mu.Unlock()
	if !active {
		return p.preferRemote(func() error { return p.catalog.SkipNext(ctx) }, func() error { return p.engine.Next(ctx) })
	}
	return p.advance(ctx)
}

func (p *Player) advance(ctx context.Context) error {
	p.mu.Lock()
	settled := p.launch == nil || p.nextNativeLocked() < 0
	p.mu.Unlock()
	if !settled {
		p.waitFor(ctx, handoffTimeout, func() bool { return p.launch == nil })
	}

	p.mu.Lock()
	if p.raw.IsJam {
		p.mu.Unlock()
		return p.engine.Next(ctx)
	}
	pending := p.handoff
	recalled := pending != nil && pending.recalled
	if position := p.nextNativeLocked(); position >= 0 {
		p.mu.Unlock()
		return p.skipToQueued(ctx, position, pending)
	}
	if pending != nil && !recalled {
		p.mu.Unlock()
		return p.skip(ctx)
	}
	if len(p.queue) > 0 {
		track, place := p.takeQueuedLocked(p.queue[0].QueueID)
		p.mu.Unlock()
		return p.playFromQueue(ctx, track, place)
	}
	if p.list != nil {
		if next, ok := p.list.next(); ok {
			p.mu.Unlock()
			return p.playFromList(ctx, next)
		}
	}
	exhausted, current := p.stationExhaustedLocked(), p.station
	p.mu.Unlock()
	switch {
	case exhausted:
		return p.advanceStation(ctx, current)
	case recalled:
		return p.passHanded(ctx)
	}
	return p.engine.Next(ctx)
}

func (p *Player) passHanded(ctx context.Context) error {
	if err := p.launchTrack(ctx, func() error { return p.engine.Next(ctx) }); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.outsideList = p.list != nil
	return nil
}

func (p *Player) Prev(ctx context.Context) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if err := p.wake(ctx); err != nil {
		return err
	}

	p.mu.Lock()
	if !p.active {
		p.mu.Unlock()
		return p.preferRemote(func() error { return p.catalog.SkipPrev(ctx) }, func() error { return p.engine.Prev(ctx) })
	}
	if p.list == nil || p.raw.IsJam {
		p.mu.Unlock()
		return p.engine.Prev(ctx)
	}
	position := time.Duration(p.raw.PositionAt(time.Now().UnixMilli())) * time.Millisecond
	target, ok := p.list.previous()
	if p.outsideList {
		target, ok = p.list.current(), true
	}
	p.mu.Unlock()
	if position > restartThreshold || !ok {
		return p.engine.Seek(ctx, 0)
	}
	return p.playFromList(ctx, target)
}

func (p *Player) SetShuffle(ctx context.Context, enabled bool) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()

	p.mu.Lock()
	if p.list != nil {
		defer p.mu.Unlock()
		if p.list.shuffled != enabled {
			p.list.setShuffled(enabled)
			p.reviewHandoffLocked()
		}
		p.publishLocked()
		p.armHandoffLocked()
		return nil
	}
	p.mu.Unlock()
	return p.route(
		func() error { return p.engine.SetShuffle(ctx, enabled) },
		func() error { return p.catalog.SetShuffle(ctx, enabled) },
	)
}

func (p *Player) SetRepeat(ctx context.Context, mode domain.RepeatMode) error {
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()

	p.mu.Lock()
	if p.list != nil {
		if mode != domain.RepeatTrack {
			p.list.wrap = mode == domain.RepeatContext
			p.reviewHandoffLocked()
			mode = domain.RepeatOff
		}
		native := p.raw.Repeat
		p.publishLocked()
		p.armHandoffLocked()
		p.mu.Unlock()
		if mode == native {
			return nil
		}
		return p.engine.SetRepeat(ctx, mode)
	}
	p.mu.Unlock()
	return p.route(
		func() error { return p.engine.SetRepeat(ctx, mode) },
		func() error { return p.catalog.SetRepeat(ctx, mode) },
	)
}

func (p *Player) SetVolume(ctx context.Context, volume int) error {
	return p.route(
		func() error { return p.engine.SetVolume(ctx, volume) },
		func() error { return p.catalog.SetVolume(ctx, volume) },
	)
}

func (p *Player) route(local, remote func() error) error {
	p.mu.Lock()
	active := p.active
	p.mu.Unlock()
	if active {
		return local()
	}
	return p.preferRemote(remote, local)
}

func (p *Player) preferRemote(remote, local func() error) error {
	if remote() == nil {
		return nil
	}
	return local()
}

func (p *Player) Transfer(ctx context.Context, deviceID string) error {
	devices, err := p.catalog.GetConnectDevices(ctx)
	if err != nil {
		return err
	}
	if err := p.catalog.TransferPlayback(ctx, deviceID); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.remoteID = deviceID
	for _, device := range devices {
		if device.ID == deviceID && p.ownsDeviceLocked(device) {
			p.deviceID = deviceID
			p.remoteID = ""
		}
	}
	if p.remoteID != "" {
		p.dropSourceLocked()
		p.publishLocked()
	}
	return nil
}

func (p *Player) playRemotely(ctx context.Context, request domain.PlaybackRequest) (bool, error) {
	p.mu.Lock()
	request.DeviceID = p.remoteID
	p.mu.Unlock()
	if request.DeviceID == "" {
		return false, nil
	}

	err := p.catalog.StartPlayback(ctx, request)
	if !errors.Is(err, domain.ErrDeviceNotFound) {
		return true, err
	}
	p.log.Warn("remote device is gone, playing here", "error", err)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.remoteID == request.DeviceID {
		p.remoteID = ""
	}
	return false, nil
}

func (p *Player) ownsDeviceLocked(device domain.ConnectDevice) bool {
	return strings.EqualFold(strings.TrimSpace(device.Name), p.raw.DeviceName)
}

func (p *Player) activate(ctx context.Context) error {
	p.mu.Lock()
	active := p.active
	p.mu.Unlock()
	if active {
		return nil
	}
	if err := p.engine.Activate(ctx); err != nil {
		return err
	}
	if !p.waitFor(ctx, activationTimeout, func() bool { return p.active }) {
		return domain.ErrDeviceNotFound
	}
	return nil
}

func (p *Player) leaveJamContext(ctx context.Context, contextURI string) error {
	if contextURI == "" {
		return domain.ErrJamActive
	}
	if err := p.engine.Play(ctx, contextURI, ""); err != nil {
		return err
	}
	if !p.waitFor(ctx, jamExitTimeout, func() bool { return !p.raw.IsJam }) {
		return domain.ErrJamActive
	}
	return nil
}

func (p *Player) startOnEngineDevice(ctx context.Context, request domain.PlaybackRequest) error {
	p.mu.Lock()
	request.DeviceID = p.deviceID
	p.mu.Unlock()

	if request.DeviceID != "" {
		err := p.catalog.StartPlayback(ctx, request)
		if !errors.Is(err, domain.ErrDeviceNotFound) {
			return err
		}
	}
	deviceID, err := p.findEngineDevice(ctx)
	if err != nil {
		return err
	}
	request.DeviceID = deviceID
	return p.catalog.StartPlayback(ctx, request)
}

func (p *Player) findEngineDevice(ctx context.Context) (string, error) {
	for attempt := range deviceLookupTries {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(deviceLookupDelay):
			}
		}
		devices, err := p.catalog.GetConnectDevices(ctx)
		if err != nil {
			return "", err
		}
		p.mu.Lock()
		for _, device := range devices {
			if device.ID != "" && p.ownsDeviceLocked(device) {
				p.deviceID = device.ID
				p.mu.Unlock()
				return device.ID, nil
			}
		}
		p.mu.Unlock()
	}
	return "", domain.ErrDeviceNotFound
}

func windowAround(tracks []domain.Track, uri string) []string {
	uris := make([]string, 0, len(tracks))
	for _, track := range tracks {
		if strings.HasPrefix(track.URI, trackURIPrefix) {
			uris = append(uris, track.URI)
		}
	}
	start := max(0, slices.Index(uris, uri)-remoteWindowBefore)
	return uris[start:min(len(uris), start+remoteWindow)]
}
