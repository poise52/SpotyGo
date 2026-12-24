package soloist

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"spotygo/internal/domain"
)

type memoryVolume struct {
	mu      sync.Mutex
	percent int
	saves   int
}

func (m *memoryVolume) Load() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.percent, nil
}

func (m *memoryVolume) Save(percent int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.percent = percent
	m.saves++
	return nil
}

func TestEngineRemembersItsOwnVolume(t *testing.T) {
	store := &memoryVolume{percent: 34}
	engine := NewEngine(slog.New(slog.NewTextHandler(io.Discard, nil)), &testEventBus{states: make(chan domain.PlayerState, 32)}, store, "SpotyGo-Test")
	receive := func(raw string) { engine.handleMessage(context.Background(), []byte(raw)) }
	if got := engine.State().Volume; got != 34 {
		t.Fatalf("started at %d, want the saved volume", got)
	}

	receive(`{"type":"volume_changed","volume":90}`)
	if got := engine.volume.recall(); got != 34 {
		t.Fatalf("volume of another device was remembered: %d", got)
	}

	receive(`{"type":"device_changed","is_active":true,"device_name":"SpotyGo-Test"}`)
	for _, step := range []string{"42", "46", "49"} {
		receive(`{"type":"volume_changed","volume":` + step + `}`)
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Load(); got != 49 || store.saves != 1 {
		t.Fatalf("saved %d in %d writes, want 49 in one", got, store.saves)
	}
}

func TestVolumeIsSavedWithoutClosing(t *testing.T) {
	store := &memoryVolume{percent: 50}
	memory := newVolumeMemory(slog.New(slog.NewTextHandler(io.Discard, nil)), store)
	memory.remember(20)
	deadline := time.Now().Add(volumeSaveDelay + time.Second)
	for {
		if got, _ := store.Load(); got == 20 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("volume was not saved")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
