package playback

import (
	"context"
	"time"

	"spotygo/internal/domain"
)

const recoveryWindow = 30 * time.Second

type interruption struct {
	trackURI string
	deadline time.Time
}

func (p *Player) trackInterruptionLocked(previous domain.PlayerState, wasActive bool, update domain.EngineUpdate) bool {
	if !update.Connected {
		if wasActive && previous.Track != nil && previous.Status == domain.StatusPlaying && !previous.IsJam {
			p.interrupted = &interruption{trackURI: previous.Track.URI, deadline: time.Now().Add(recoveryWindow)}
		}
		return false
	}
	if p.interrupted == nil || update.State.Track == nil {
		return false
	}
	lost := p.interrupted
	p.interrupted = nil
	return time.Now().Before(lost.deadline) && lost.resumes(update.State)
}

func (i *interruption) resumes(state domain.PlayerState) bool {
	return state.Status == domain.StatusPaused && state.Track != nil && state.Track.URI == i.trackURI
}

func (p *Player) resumeInterrupted(trackURI string) {
	p.operations.Lock()
	defer p.operations.Unlock()

	p.mu.Lock()
	ready := (&interruption{trackURI: trackURI}).resumes(p.raw)
	p.mu.Unlock()
	if !ready {
		return
	}
	ctx, cancel := context.WithTimeout(p.ctx, commandTimeout)
	defer cancel()
	if err := p.engine.Resume(ctx); err != nil {
		p.log.Warn("resume after engine restart failed", "error", err)
	}
}
