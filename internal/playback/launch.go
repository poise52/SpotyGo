package playback

import (
	"context"
	"slices"
	"time"

	"spotygo/internal/domain"
)

const (
	launchTimeout  = 3 * time.Second
	discardTimeout = 500 * time.Millisecond
)

type launch struct {
	spent    []string
	passed   int
	skipping bool
	expiry   *time.Timer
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
	current := &launch{}
	if p.launch != nil {
		current.spent, current.passed, current.skipping = p.launch.spent, p.launch.passed, p.launch.skipping
	}
	p.endLaunchLocked()

	handed := ""
	if p.handoff != nil && p.handoff.fromList {
		handed = p.handoff.track.URI
		current.spent, current.passed, current.skipping = []string{handed}, 0, false
		p.handoff = nil
	}
	current.expiry = time.AfterFunc(launchTimeout, func() { p.abandonLaunch(current) })
	p.launch = current
	p.publishLocked()
	return current, handed
}

func (p *Player) discardHanded(ctx context.Context, current *launch, uri string) {
	p.waitFor(ctx, discardTimeout, func() bool {
		return p.launch != current || indexQueued(p.raw.Queue, uri) >= 0
	})

	p.mu.Lock()
	position := indexQueued(p.raw.Queue, uri)
	if p.launch != current || !p.active || position < 0 {
		p.mu.Unlock()
		return
	}
	if position > 0 {
		position = countQueued(p.raw.Queue) - 1
	}
	passed := slices.Clone(p.raw.Queue[:position+1])
	current.spent = uris(passed)
	current.skipping = true
	handed := indexQueued(passed, uri)
	p.adoptLocked(slices.Delete(passed, handed, handed+1))
	p.mu.Unlock()

	for range current.spent {
		if err := p.engine.Next(ctx); err != nil {
			p.log.Warn("discard handed track failed", "error", err)
			return
		}
	}
}

func (p *Player) adoptLocked(tracks []domain.Track) {
	adopted := make([]domain.Track, len(tracks), len(tracks)+len(p.queue))
	for i := range tracks {
		adopted[i] = *p.describeLocked(&tracks[i])
		adopted[i].QueueID = p.nextID()
	}
	p.queue = append(adopted, p.queue...)
}

func (p *Player) discardsLocked(update domain.EngineUpdate) bool {
	current, track := p.launch, update.State.Track
	if current == nil || !current.skipping || track == nil {
		return false
	}
	if !update.TrackStarted {
		return current.passed > 0 && current.spent[current.passed-1] == track.URI
	}
	next := slices.Index(current.spent[current.passed:], track.URI)
	if next < 0 {
		return false
	}
	current.passed += next + 1
	return true
}

func (p *Player) abandonLaunch(current *launch) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.launch != current {
		return
	}
	p.endLaunchLocked()
	if current.skipping {
		p.raw = p.engine.State()
		p.followEngineLocked()
	}
	p.publishLocked()
	p.armHandoffLocked()
}

func (p *Player) followEngineLocked() {
	if p.list != nil && p.raw.Track != nil && p.list.moveToURI(p.raw.Track.URI) {
		p.outsideList = false
	}
}

func (p *Player) endLaunchLocked() {
	if p.launch == nil {
		return
	}
	p.launch.expiry.Stop()
	p.launch = nil
}
