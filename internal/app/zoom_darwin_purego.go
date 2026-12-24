//go:build darwin && purego

package app

import (
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	fullScreenStyleMask  = 1 << 14
	defaultRefreshRate   = 60
	restoredFrameScaling = 0.7
)

type cgPoint struct{ X, Y float64 }

type cgSize struct{ Width, Height float64 }

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

type windowZoom struct {
	restore   cgRect
	target    cgRect
	zoomingIn bool
	stop      chan struct{}
}

var (
	registerZoom sync.Once
	windowZooms  = map[objc.ID]*windowZoom{}
)

func enableSmoothZoom(window application.Window) {
	var handle objc.ID
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			handle = objc.ID(uintptr(window.NativeWindow()))
			if handle == 0 {
				return
			}
			windowZooms[handle] = &windowZoom{}
			registerZoom.Do(func() {
				handle.Class().AddMethod(
					objc.RegisterName("zoom:"),
					objc.NewIMP(func(self objc.ID, _ objc.SEL, _ objc.ID) {
						if zoom, ok := windowZooms[self]; ok {
							zoom.toggle(self)
						}
					}),
					"v@:@",
				)
			})
		})
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			if zoom, ok := windowZooms[handle]; ok {
				zoom.cancel()
				delete(windowZooms, handle)
			}
		})
	})
}

func (z *windowZoom) toggle(window objc.ID) {
	if objc.Send[uint](window, objc.RegisterName("styleMask"))&fullScreenStyleMask != 0 {
		return
	}
	screen := window.Send(objc.RegisterName("screen"))
	if screen == 0 {
		return
	}

	start := windowFrame(window)
	visible := objc.Send[cgRect](screen, objc.RegisterName("visibleFrame"))
	animating := z.cancel()
	if animating {
		z.zoomingIn = !z.zoomingIn
	} else {
		z.zoomingIn = start != visible
	}

	z.target = visible
	if !z.zoomingIn {
		z.target = z.restoredFrame(visible)
	} else if !animating {
		z.restore = start
	}

	duration := objc.Send[float64](window, objc.RegisterName("animationResizeTime:"), z.target)
	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if duration <= 0 || objc.Send[bool](workspace, objc.RegisterName("accessibilityDisplayShouldReduceMotion")) {
		setWindowFrame(window, z.target)
		return
	}

	refreshRate := objc.Send[int](screen, objc.RegisterName("maximumFramesPerSecond"))
	if refreshRate <= 0 {
		refreshRate = defaultRefreshRate
	}
	z.stop = make(chan struct{})
	go z.animate(window, start, z.target, time.Duration(duration*float64(time.Second)), time.Second/time.Duration(refreshRate), z.stop)
}

func (z *windowZoom) cancel() bool {
	if z.stop == nil {
		return false
	}
	close(z.stop)
	z.stop = nil
	return true
}

func (z *windowZoom) restoredFrame(visible cgRect) cgRect {
	if z.restore.Size.Width > 0 && z.restore != visible {
		return z.restore
	}
	size := cgSize{Width: visible.Size.Width * restoredFrameScaling, Height: visible.Size.Height * restoredFrameScaling}
	return cgRect{
		Origin: cgPoint{
			X: visible.Origin.X + (visible.Size.Width-size.Width)/2,
			Y: visible.Origin.Y + (visible.Size.Height-size.Height)/2,
		},
		Size: size,
	}
}

func (z *windowZoom) animate(window objc.ID, from, to cgRect, duration, interval time.Duration, stop chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	startedAt := time.Now()
	finished := false
	for !finished {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		application.InvokeSync(func() {
			if z.stop != stop {
				finished = true
				return
			}
			progress := min(1, float64(time.Since(startedAt))/float64(duration))
			if progress == 1 {
				setWindowFrame(window, to)
				z.stop = nil
				finished = true
				return
			}
			setWindowFrame(window, interpolateFrame(from, to, easeInOut(progress)))
		})
	}
}

func easeInOut(progress float64) float64 {
	if progress < 0.5 {
		return 4 * progress * progress * progress
	}
	remaining := 2 - 2*progress
	return 1 - remaining*remaining*remaining/2
}

func interpolateFrame(from, to cgRect, progress float64) cgRect {
	mix := func(a, b float64) float64 { return a + (b-a)*progress }
	return cgRect{
		Origin: cgPoint{X: mix(from.Origin.X, to.Origin.X), Y: mix(from.Origin.Y, to.Origin.Y)},
		Size:   cgSize{Width: mix(from.Size.Width, to.Size.Width), Height: mix(from.Size.Height, to.Size.Height)},
	}
}

func windowFrame(window objc.ID) cgRect {
	return objc.Send[cgRect](window, objc.RegisterName("frame"))
}

func setWindowFrame(window objc.ID, frame cgRect) {
	window.Send(objc.RegisterName("setFrame:display:"), frame, true)
}
