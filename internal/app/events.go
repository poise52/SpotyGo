package app

import (
	"spotygo/internal/domain"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type wailsEventBus struct {
	mu            sync.RWMutex
	app           *application.App
	onPlayerState func(domain.PlayerState)
}

var _ domain.EventBus = (*wailsEventBus)(nil)

func newWailsEventBus() *wailsEventBus {
	return &wailsEventBus{}
}

func (b *wailsEventBus) SetApp(a *application.App) {
	b.mu.Lock()
	b.app = a
	b.mu.Unlock()
}

func (b *wailsEventBus) ObservePlayer(observer func(domain.PlayerState)) {
	b.mu.Lock()
	b.onPlayerState = observer
	b.mu.Unlock()
}

func (b *wailsEventBus) Emit(eventName string, payload any) {
	b.mu.RLock()
	a, onPlayerState := b.app, b.onPlayerState
	b.mu.RUnlock()

	if state, ok := payload.(domain.PlayerState); ok && onPlayerState != nil {
		onPlayerState(state)
	}
	if a == nil {
		return
	}
	a.Event.Emit(eventName, payload)
}
