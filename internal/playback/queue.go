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
	jam := p.raw.IsJam
	playsElsewhere := !p.active && p.raw.Track != nil && !p.standsByLocked()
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

func (p *Player) Dequeue(queueID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.takeQueuedLocked(queueID); !ok && !p.removeFromListLocked(queueID) {
		return
	}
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

func (p *Player) takeQueuedLocked(queueID string) (domain.Track, bool) {
	i := slices.IndexFunc(p.queue, func(track domain.Track) bool { return track.QueueID == queueID })
	if queueID == "" || i < 0 {
		return domain.Track{}, false
	}
	track := p.queue[i]
	p.queue = slices.Delete(slices.Clone(p.queue), i, i+1)
	return track, true
}

func (p *Player) armHandoffLocked() {
	if p.handoffTimer != nil {
		p.handoffTimer.Stop()
		p.handoffTimer = nil
	}
	switch {
	case p.canHandOffLocked():
		p.handoffTimer = time.AfterFunc(max(0, p.remainingLocked()-handoffLead), p.handOffDue)
	case p.canContinueStationLocked():
		p.handoffTimer = time.AfterFunc(max(0, p.remainingLocked()-stationLead), p.continueStation)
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
	p.operations.Lock()
	defer p.operations.Unlock()

	p.mu.Lock()
	if p.ctx.Err() != nil || !p.canHandOffLocked() {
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
		next.track, _ = p.takeQueuedLocked(p.queue[0].QueueID)
	} else {
		next.track, _ = p.list.next()
		next.fromList = true
	}
	p.mu.Unlock()

	if err := p.handOver(p.ctx, next); err != nil {
		p.log.Warn("hand over next track failed", "error", err)
	}
}

func (p *Player) handOver(ctx context.Context, next *handoff) error {
	p.mu.Lock()
	p.handoff = next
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
		p.handoff = nil
		if !next.fromList {
			p.queue = slices.Insert(slices.Clone(p.queue), 0, next.track)
		}
	}
	p.publishLocked()
	return err
}
