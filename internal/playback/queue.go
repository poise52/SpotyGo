package playback

import (
	"context"
	"slices"
	"strings"
	"time"

	"spotygo/internal/domain"
)

func (p *Player) Enqueue(ctx context.Context, track domain.Track) error {
	if !strings.HasPrefix(track.URI, trackURIPrefix) {
		return domain.ErrInvalidURI
	}

	p.mu.Lock()
	jam, playsElsewhere := p.raw.IsJam, p.playsElsewhereLocked()
	p.mu.Unlock()

	if jam {
		return p.engine.AddToQueue(ctx, track.URI)
	}
	if playsElsewhere {
		if err := p.catalog.QueueTrack(ctx, track.URI); err == nil {
			return nil
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	track.QueueID = p.nextID()
	track.QueueSource = domain.QueueSourceUser
	p.queue = append(p.queue, track)
	p.publishLocked()
	p.armHandoffLocked()
	return nil
}

func (p *Player) playsElsewhereLocked() bool {
	return !p.active && p.raw.Track != nil && !p.standsByLocked()
}

func (p *Player) Dequeue(queueID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, place := p.takeQueuedLocked(queueID); place < 0 && !p.removeFromListLocked(queueID) {
		return
	}
	p.settleHandoffLocked()
	p.publishLocked()
	p.armHandoffLocked()
}

func (p *Player) removeFromListLocked(queueID string) bool {
	if p.list == nil {
		return false
	}
	if p.outsideList && p.list.current().QueueID == queueID {
		if len(p.list.items) == 1 {
			p.list, p.outsideList = nil, false
			return true
		}
		p.list.stepBack()
	}
	return p.list.remove(queueID)
}

func (p *Player) ClearQueue() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue = nil
	p.publishLocked()
	p.armHandoffLocked()
}

func (p *Player) takeQueuedLocked(queueID string) (domain.Track, int) {
	place := slices.IndexFunc(p.queue, func(track domain.Track) bool { return track.QueueID == queueID })
	if queueID == "" || place < 0 {
		return domain.Track{}, -1
	}
	track := p.queue[place]
	p.queue = slices.Delete(slices.Clone(p.queue), place, place+1)
	return track, place
}

func (p *Player) returnQueuedLocked(track domain.Track, place int) {
	p.queue = slices.Insert(slices.Clone(p.queue), min(place, len(p.queue)), track)
}

func (p *Player) armHandoffLocked() {
	if p.handoffTimer != nil {
		p.handoffTimer.Stop()
		p.handoffTimer = nil
	}
	p.noticeStationSoundLocked()
	switch {
	case p.canHandOffLocked():
		p.handoffTimer = time.AfterFunc(max(0, p.remainingLocked()-handoffLead), p.handOffDue)
	case p.canReplaceHandedLocked():
		p.handoffTimer = time.AfterFunc(max(0, p.remainingLocked()-replaceLead), p.replaceHanded)
	case p.canContinueStationLocked():
		p.handoffTimer = time.AfterFunc(max(0, p.untilStationTurnLocked()), p.continueStation)
	}
}

func (p *Player) canHandOffLocked() bool {
	if !p.active || p.handoff != nil || p.launch != nil || p.raw.IsJam || p.raw.DurationMs <= 0 ||
		p.raw.Status != domain.StatusPlaying || p.raw.Repeat == domain.RepeatTrack {
		return false
	}
	if len(p.queue) > 0 {
		return true
	}
	if p.list == nil {
		return false
	}
	_, ok := p.list.next()
	return ok
}

func (p *Player) remainingLocked() time.Duration {
	position := p.raw.PositionAt(time.Now().UnixMilli())
	return time.Duration(p.raw.DurationMs-position) * time.Millisecond
}

func (p *Player) handOffDue() {
	ctx, end, err := p.begin(p.ctx)
	if err != nil {
		return
	}
	defer end()

	p.mu.Lock()
	if !p.canHandOffLocked() {
		p.mu.Unlock()
		return
	}
	if p.remainingLocked() > handoffLead+time.Second {
		p.armHandoffLocked()
		p.mu.Unlock()
		return
	}
	next := &handoff{}
	if len(p.queue) > 0 {
		next.track, next.place = p.takeQueuedLocked(p.queue[0].QueueID)
	} else {
		next.track, _ = p.list.next()
		next.fromList = true
	}
	p.mu.Unlock()

	if err := p.handOver(ctx, next); err != nil {
		p.log.Warn("hand over next track failed", "error", err)
	}
}

func (p *Player) handOver(ctx context.Context, next *handoff) error {
	p.mu.Lock()
	p.handoff = next
	p.stranded = nil
	p.publishLocked()
	p.mu.Unlock()

	sendCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	err := p.engine.AddToQueue(sendCtx, next.track.URI)
	if err == nil {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handoff == next {
		p.returnHandoffLocked()
	}
	p.publishLocked()
	return err
}

func (h *handoff) promises(track domain.Track) bool {
	return h != nil && !h.recalled && track.QueueID == "" &&
		h.track.URI == track.URI && h.track.QueueSource == track.QueueSource
}

func (p *Player) returnHandoffLocked() {
	handed := p.handoff
	p.handoff = nil
	if handed != nil && !handed.fromList {
		p.returnQueuedLocked(handed.track, handed.place)
	}
}

func (p *Player) strandHandoffLocked(connected bool) {
	handed := p.handoff
	p.returnHandoffLocked()
	if handed != nil && !connected {
		p.stranded = handed
	}
}

func (p *Player) reclaimHandoffLocked() {
	lost := p.stranded
	if lost == nil || p.handoff != nil || indexQueued(p.raw.Queue, lost.track.URI) < 0 {
		return
	}
	p.stranded = nil
	if lost.fromList {
		if p.list == nil || p.list.positionOf(lost.track.QueueID) < 0 {
			return
		}
	} else if _, place := p.takeQueuedLocked(lost.track.QueueID); place < 0 {
		return
	}
	p.handoff = lost
	p.settleHandoffLocked()
}

func (p *Player) reviewHandoffLocked() {
	if p.handoff != nil {
		p.handoff.recalled = false
	}
	p.settleHandoffLocked()
}

func (p *Player) settleHandoffLocked() {
	if p.handoff == nil || !p.handoff.fromList || p.handoff.recalled || p.list == nil {
		return
	}
	handed := p.handoff.track.QueueID
	if p.list.shuffled {
		p.list.playNext(handed)
	}
	next, ok := p.list.next()
	p.handoff.recalled = !ok || next.QueueID != handed
}

func (p *Player) nextNativeLocked() int {
	spent := p.spentLocked()
	return slices.IndexFunc(p.raw.Queue, func(track domain.Track) bool {
		return track.QueueSource == domain.QueueSourceUser && !slices.Contains(spent, track.URI)
	})
}

func (p *Player) canReplaceHandedLocked() bool {
	return p.handoff != nil && p.handoff.recalled && p.active && p.launch == nil && !p.raw.IsJam &&
		p.raw.DurationMs > 0 && p.raw.Status == domain.StatusPlaying && p.raw.Repeat != domain.RepeatTrack
}

func (p *Player) replaceHanded() {
	ctx, end, err := p.begin(p.ctx)
	if err != nil {
		return
	}
	defer end()

	p.mu.Lock()
	if !p.canReplaceHandedLocked() {
		p.mu.Unlock()
		return
	}
	if p.remainingLocked() > replaceLead+time.Second {
		p.armHandoffLocked()
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, stationDeadline)
	defer cancel()
	if err := p.advance(ctx); err != nil {
		p.log.Warn("replace handed track failed", "error", err)
	}
}
