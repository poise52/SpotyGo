package playback

import (
	"context"
	"time"

	"spotygo/internal/domain"
)

const (
	launchTimeout  = 3 * time.Second
	discardTimeout = 500 * time.Millisecond
)

type launch struct {
	discarded string
	skipped   bool
	expiry    *time.Timer
}

func (p *Player) launchTrack(ctx context.Context, start func() error) error {
	current, handed := p.beginLaunch()
	if handed != "" {
		p.discardHanded(ctx, current, handed)
	}
	if err := start(); err != nil {
		p.abandonLaunch(current)
		return err
	}
	return nil
}

func (p *Player) beginLaunch() (*launch, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endLaunchLocked()
	current := &launch{}
	current.expiry = time.AfterFunc(launchTimeout, func() { p.abandonLaunch(current) })
	p.launch = current

	handed := ""
	if p.handoff != nil && p.handoff.fromList {
		handed = p.handoff.track.URI
		p.handoff = nil
	}
	p.publishLocked()
	return current, handed
}

func (p *Player) discardHanded(ctx context.Context, current *launch, uri string) {
	p.waitFor(ctx, discardTimeout, func() bool {
		return p.launch != current || indexQueued(p.raw.Queue, uri) >= 0
	})

	p.mu.Lock()
	pending := p.launch == current && p.active && indexQueued(p.raw.Queue, uri) == 0
	if pending {
		current.discarded = uri
	}
	p.mu.Unlock()
	if !pending {
		return
	}
	if err := p.engine.Next(ctx); err != nil {
		p.log.Warn("discard handed track failed", "error", err)
	}
}

func (p *Player) discardsLocked(update domain.EngineUpdate) bool {
	current, track := p.launch, update.State.Track
	if current == nil || track == nil || track.URI != current.discarded {
		return false
	}
	if update.TrackStarted && current.skipped {
		return false
	}
	current.skipped = current.skipped || update.TrackStarted
	return true
}

func (p *Player) abandonLaunch(current *launch) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.launch != current {
		return
	}
	p.endLaunchLocked()
	if current.discarded != "" {
		p.raw = p.engine.State()
	}
	p.publishLocked()
	p.armHandoffLocked()
}

func (p *Player) endLaunchLocked() {
	if p.launch == nil {
		return
	}
	p.launch.expiry.Stop()
	p.launch = nil
}
