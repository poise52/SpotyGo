package soloist

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"spotygo/internal/domain"
)

const linkGracePeriod = 5 * time.Second

var keySetupHint = []byte("setup-api-key")

type keyMonitor struct {
	out        io.Writer
	keyMissing atomic.Bool
}

func (m *keyMonitor) Write(p []byte) (int, error) {
	if bytes.Contains(p, keySetupHint) {
		m.keyMissing.Store(true)
	}
	return m.out.Write(p)
}

func launchFailure(err error) domain.SoloistStatus {
	switch {
	case errors.Is(err, errBinaryNotFound):
		return domain.SoloistNotFound
	case errors.Is(err, errKeyMissing):
		return domain.SoloistKeyMissing
	default:
		return domain.SoloistFailed
	}
}

func (e *Engine) setStatus(status domain.SoloistStatus) {
	e.mu.Lock()
	changed := e.status != status
	e.status = status
	e.mu.Unlock()
	if changed {
		e.bus.Emit(domain.EventSoloistChanged, status)
	}
}

func (e *Engine) trackLink(linked bool) {
	e.mu.Lock()
	e.stopLinkTimerLocked()
	if !linked {
		e.linkTimer = time.AfterFunc(linkGracePeriod, e.reportUnlinked)
	}
	e.mu.Unlock()
	if linked {
		e.setStatus(domain.SoloistReady)
	}
}

func (e *Engine) stopLinkTimerLocked() {
	if e.linkTimer != nil {
		e.linkTimer.Stop()
		e.linkTimer = nil
	}
}

func (e *Engine) reportUnlinked() {
	e.mu.RLock()
	unlinked := e.conn != nil && !e.loggedIn
	e.mu.RUnlock()
	if unlinked {
		e.setStatus(domain.SoloistNotLinked)
	}
}
