package soloist

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"

	"spotygo/internal/domain"
)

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

func launchStatus(err error) domain.SoloistStatus {
	switch {
	case err == nil:
		return domain.SoloistReady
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
