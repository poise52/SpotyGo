package soloist

import (
	"log/slog"
	"sync"
	"time"

	"spotygo/internal/domain"
)

const volumeSaveDelay = time.Second

type volumeMemory struct {
	log   *slog.Logger
	store domain.VolumeStore

	mu    sync.Mutex
	last  int
	timer *time.Timer
}

func newVolumeMemory(log *slog.Logger, store domain.VolumeStore) *volumeMemory {
	last, err := store.Load()
	if err != nil {
		log.Warn("load volume failed, using default", "error", err)
	}
	return &volumeMemory{log: log, store: store, last: last}
}

func (m *volumeMemory) recall() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}

func (m *volumeMemory) remember(volume int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if volume == m.last {
		return
	}
	m.last = volume
	if m.timer == nil {
		m.timer = time.AfterFunc(volumeSaveDelay, m.flush)
	}
}

func (m *volumeMemory) flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.timer == nil {
		return
	}
	m.timer.Stop()
	m.timer = nil
	if err := m.store.Save(m.last); err != nil {
		m.log.Warn("save volume failed", "error", err)
	}
}
