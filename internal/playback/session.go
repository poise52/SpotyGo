package playback

import (
	"context"
	"slices"
	"time"

	"spotygo/internal/domain"
)

const sessionSaveDelay = 2 * time.Second

type SessionStore interface {
	Load() (domain.PlaybackSession, error)
	Save(session domain.PlaybackSession) error
}

type sessionMark struct {
	trackURI, contextURI  string
	list                  *trackList
	cursor, size          int
	shuffled, wrap        bool
	detached              bool
	station               *station
	handoff               *handoff
	queueSize             int
	queueFirst, queueLast string
}

func (p *Player) loadSession() {
	saved, err := p.sessions.Load()
	if err != nil {
		p.log.Warn("load playback session failed", "error", err)
		return
	}
	for _, track := range saved.Queue {
		track.QueueID = p.nextID()
		track.QueueSource = domain.QueueSourceUser
		p.queue = append(p.queue, track)
	}
	if !saved.IsEmpty() {
		p.saved = &saved
	}
}

func (p *Player) keepSession() {
	defer close(p.keeperDone)
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-p.sessionDirty:
		}
		select {
		case <-p.ctx.Done():
			return
		case <-time.After(sessionSaveDelay):
			p.saveSession()
		}
	}
}

func (p *Player) saveSession() {
	p.mu.Lock()
	session, ready := p.snapshotLocked()
	p.mu.Unlock()
	if !ready {
		return
	}
	if err := p.sessions.Save(session); err != nil {
		p.log.Warn("save playback session failed", "error", err)
	}
}

func (p *Player) touchSessionLocked() {
	mark := sessionMark{
		contextURI: p.raw.ContextURI,
		list:       p.list,
		detached:   p.outsideList,
		station:    p.station,
		handoff:    p.handoff,
		queueSize:  len(p.queue),
	}
	if p.raw.Track != nil {
		mark.trackURI = p.raw.Track.URI
	}
	if p.list != nil {
		mark.cursor, mark.size = p.list.cursor, len(p.list.items)
		mark.shuffled, mark.wrap = p.list.shuffled, p.list.wrap
	}
	if len(p.queue) > 0 {
		mark.queueFirst, mark.queueLast = p.queue[0].QueueID, p.queue[len(p.queue)-1].QueueID
	}
	if mark == p.sessionMark {
		return
	}
	p.sessionMark = mark
	select {
	case p.sessionDirty <- struct{}{}:
	default:
	}
}

func (p *Player) snapshotLocked() (domain.PlaybackSession, bool) {
	if p.saved != nil || p.raw.Track == nil {
		return domain.PlaybackSession{}, false
	}
	session := domain.PlaybackSession{
		TrackURI:   p.raw.Track.URI,
		ContextURI: p.raw.ContextURI,
		Queue:      slices.Clone(p.queue),
	}
	if p.list != nil {
		session.List = p.list.snapshot()
		session.List.Detached = p.outsideList
	}
	if p.station != nil {
		session.Station = &domain.SessionStation{URI: p.station.uri, Seed: p.station.origin}
	}
	if p.handoff != nil {
		session.Handoff = &domain.SessionHandoff{Track: p.handoff.track, FromList: p.handoff.fromList}
	}
	return session, true
}

func (p *Player) restoreSessionLocked(update domain.EngineUpdate) {
	saved, state := p.saved, p.raw
	if saved == nil || !update.Connected || isUndecided(state) || state.ContextURI == "" {
		return
	}
	p.saved = nil
	if state.IsJam || (state.Status == domain.StatusPlaying && !update.Active) {
		return
	}

	sameTrack := saved.TrackURI == state.Track.URI
	p.sourceStarted = time.Now()
	if saved.List != nil && !isPlayableContext(state.ContextURI) {
		p.restoreListLocked(*saved, state.Track.URI)
	}
	if saved.Station != nil && saved.ContextURI == state.ContextURI {
		p.station = p.restoreStation(*saved.Station)
	}
	if saved.Handoff != nil && sameTrack {
		p.restoreHandoffLocked(*saved.Handoff)
	}
}

func (p *Player) restoreListLocked(saved domain.PlaybackSession, trackURI string) {
	list, ok := restoreTrackList(*saved.List, p.nextID)
	if !ok {
		return
	}
	detached := saved.List.Detached
	if trackURI != saved.TrackURI {
		queuedStarted := saved.Handoff != nil && !saved.Handoff.FromList && saved.Handoff.Track.URI == trackURI
		detached = queuedStarted
		if !queuedStarted && !list.moveToURI(trackURI) {
			return
		}
	}
	p.list = list
	p.outsideList = detached
	if list.nextOffset > 0 {
		p.extendLocked(list)
	}
}

func (p *Player) restoreStation(saved domain.SessionStation) *station {
	if saved.Seed == nil {
		return newStation(saved.URI, p.waveSeeds)
	}
	restored := newRadio(saved.URI, p.similarSeeds(*saved.Seed), *saved.Seed)
	restored.takeSeed()
	return restored
}

func (p *Player) restoreHandoffLocked(saved domain.SessionHandoff) {
	lost := &handoff{track: saved.Track, fromList: saved.FromList}
	if saved.FromList {
		if p.list == nil {
			return
		}
		next, ok := p.list.next()
		if !ok || next.URI != saved.Track.URI {
			return
		}
		lost.track = next
	} else {
		lost.track.QueueID = p.nextID()
		p.returnQueuedLocked(lost.track, 0)
	}
	p.stranded = lost
}

func (p *Player) standsByLocked() bool {
	return !p.active && p.remoteID == "" && p.raw.Track != nil && p.raw.Status != domain.StatusPlaying &&
		(p.list != nil || p.station != nil || p.handoff != nil || len(p.queue) > 0)
}

func (p *Player) wake(ctx context.Context) error {
	p.mu.Lock()
	standsBy := p.standsByLocked()
	p.mu.Unlock()
	if !standsBy {
		return nil
	}
	return p.activate(ctx)
}
