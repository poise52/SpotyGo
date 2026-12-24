package app

import (
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	mainWindow = "main"
	miniWindow = "mini"

	miniWindowMargin = 24
)

var windowBackground = application.NewRGB(5, 5, 5)

type windowSwitcher struct {
	mu     sync.Mutex
	app    *application.App
	active application.Window
	frames map[string]application.Rect
	view   string
	closed atomic.Bool
}

func newWindowSwitcher() *windowSwitcher {
	return &windowSwitcher{frames: make(map[string]application.Rect)}
}

func (s *windowSwitcher) Start(app *application.App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app = app
	s.open(mainWindowOptions())
}

func (s *windowSwitcher) Stop() {
	s.closed.Store(true)
}

func (s *windowSwitcher) ShowMini(view string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.active.Name() == miniWindow {
		return
	}
	s.view = view
	s.replace(s.miniWindowOptions())
}

func (s *windowSwitcher) ShowMain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.active.Name() == mainWindow {
		return
	}
	s.replace(mainWindowOptions())
}

func (s *windowSwitcher) Focus() {
	s.mu.Lock()
	window := s.active
	s.mu.Unlock()
	if s.closed.Load() || window == nil {
		return
	}
	window.UnMinimise()
	window.Focus()
}

func (s *windowSwitcher) TakeView() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	view := s.view
	s.view = ""
	return view
}

func (s *windowSwitcher) replace(options application.WebviewWindowOptions) {
	previous := s.active
	s.frames[previous.Name()] = previous.Bounds()
	next := s.open(options)
	next.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		previous.Close()
	})
}

func (s *windowSwitcher) open(options application.WebviewWindowOptions) application.Window {
	frame, remembered := s.frames[options.Name]
	if remembered {
		options.InitialPosition = application.WindowXY
		options.X, options.Y = frame.X, frame.Y
		options.Width, options.Height = frame.Width, frame.Height
	}
	window := s.app.Window.NewWithOptions(options)
	if remembered {
		window.SetBounds(frame)
	}
	s.active = window

	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if s.closed.Load() || !s.isActive(window) {
			return
		}
		if options.Name == miniWindow {
			event.Cancel()
			go s.ShowMain()
			return
		}
		go s.app.Quit()
	})
	if options.Name == miniWindow {
		enableBackgroundPointer(window)
	} else {
		enableSmoothZoom(window)
		enableSeamlessBackdrop(window)
	}
	return window
}

func (s *windowSwitcher) isActive(window application.Window) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active == window
}

func (s *windowSwitcher) miniWindowOptions() application.WebviewWindowOptions {
	options := application.WebviewWindowOptions{
		Name:             miniWindow,
		Title:            AppName,
		Width:            300,
		Height:           316,
		MinWidth:         300,
		MinHeight:        220,
		AlwaysOnTop:      true,
		Frameless:        true,
		BackgroundColour: windowBackground,
		URL:              "/?window=" + miniWindow,
		Mac: application.MacWindow{
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
		Windows: application.WindowsWindow{Theme: application.Dark},
	}
	if screen, err := s.active.GetScreen(); err == nil && screen != nil {
		area := screen.WorkArea
		options.InitialPosition = application.WindowXY
		options.X = area.X + area.Width - options.Width - miniWindowMargin
		options.Y = area.Y + area.Height - options.Height - miniWindowMargin
	}
	return options
}

func mainWindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:             mainWindow,
		Title:            AppName,
		Width:            1120,
		Height:           720,
		MinWidth:         880,
		MinHeight:        580,
		BackgroundColour: windowBackground,
		URL:              "/",
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 38,
		},
		Windows: application.WindowsWindow{Theme: application.Dark},
	}
}
