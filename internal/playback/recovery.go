package playback

import (
	"context"
	"time"

	"spotygo/internal/domain"
)

const (
	recoveryWindow    = 30 * time.Second
	positionTolerance = 2 * time.Second
)

type interruption struct {
	trackURI   string
	positionMs int64
	deadline   time.Time
}

func (p *Player) recoverLocked(previous domain.PlayerState, wasActive bool, update domain.EngineUpdate) *interruption {
	if !update.Connected {
		if wasActive && previous.Track != nil && previous.Status == domain.StatusPlaying && !previous.IsJam {
			now := time.Now()
			p.interrupted = &interruption{
				trackURI:   previous.Track.URI,
				positionMs: previous.PositionAt(now.UnixMilli()),
				deadline:   now.Add(recoveryWindow),
			}
		}
		return nil
	}

	lost, state := p.interrupted, update.State
	if lost == nil || isUndecided(state) {
		return nil
	}
	p.interrupted = nil
	if !lost.matches(state) || time.Now().After(lost.deadline) {
		return nil
	}
	return lost
}

func isUndecided(state domain.PlayerState) bool {
	return state.Track == nil || state.Status == domain.StatusStopped || state.Status == domain.StatusLoading
}

func (i *interruption) matches(state domain.PlayerState) bool {
	return state.Status == domain.StatusPaused && state.Track != nil && state.Track.URI == i.trackURI
}

func (p *Player) resumeInterrupted(lost *interruption) {
	ctx, end, err := p.begin(p.ctx)
	if err != nil {
		return
	}
	defer end()

	p.mu.Lock()
	ready, restoredMs := lost.matches(p.raw), p.raw.PositionMs
	p.mu.Unlock()
	if !ready {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if max(lost.positionMs-restoredMs, restoredMs-lost.positionMs) > positionTolerance.Milliseconds() {
		if err := p.engine.Seek(ctx, lost.positionMs); err != nil {
			p.log.Warn("restore position after engine restart failed", "error", err)
		}
	}
	if err := p.engine.Resume(ctx); err != nil {
		p.log.Warn("resume after engine restart failed", "error", err)
	}
}
