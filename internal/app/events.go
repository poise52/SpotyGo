package app

import (
	"spotygo/internal/domain"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type wailsEventBus struct {
	mu  sync.RWMutex
	app *application.App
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

func (b *wailsEventBus) Emit(eventName string, payload any) {
	b.mu.RLock()
	a := b.app
	b.mu.RUnlock()

	if a == nil {
		return
	}
	a.Event.Emit(eventName, payload)
}
