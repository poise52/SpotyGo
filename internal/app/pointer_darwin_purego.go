//go:build darwin && purego

package app

import (
	"maps"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	pointerEvent = "window:pointer"

	trackEnteredAndExited = 0x01
	trackActiveAlways     = 0x80
	trackInVisibleRect    = 0x200
)

var (
	pointerTracker   = sync.OnceValues(newPointerTracker)
	acceptFirstClick = sync.OnceValue(overrideFirstMouse)
	pointerWindows   = map[objc.ID]application.Window{}
)

func enableBackgroundPointer(window application.Window) {
	var webview objc.ID
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			handle := objc.ID(uintptr(window.NativeWindow()))
			if handle == 0 || webview != 0 {
				return
			}
			webview = findWebview(handle.Send(objc.RegisterName("contentView")))
			tracker, err := pointerTracker()
			if webview == 0 || err != nil {
				return
			}
			if err := acceptFirstClick(); err == nil {
				pointerWindows[webview] = window
			}
			pointerWindows[tracker] = window
			trackPointer(webview, tracker)
		})
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			maps.DeleteFunc(pointerWindows, func(_ objc.ID, tracked application.Window) bool { return tracked == window })
		})
	})
}

func newPointerTracker() (objc.ID, error) {
	report := func(inside bool) any {
		return func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if window, ok := pointerWindows[self]; ok {
				window.EmitEvent(pointerEvent, inside)
			}
		}
	}
	class, err := objc.RegisterClass("SpotyGoPointerTracker", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("mouseEntered:"), Fn: report(true)},
		{Cmd: objc.RegisterName("mouseExited:"), Fn: report(false)},
	})
	if err != nil {
		return 0, err
	}
	return objc.ID(class).Send(objc.RegisterName("new")), nil
}

func overrideFirstMouse() error {
	runtime, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	var replaceMethod func(class objc.Class, name objc.SEL, imp objc.IMP, types string) objc.IMP
	purego.RegisterLibFunc(&replaceMethod, runtime, "class_replaceMethod")

	var original func(self objc.ID, cmd objc.SEL, event objc.ID) bool
	previous := replaceMethod(
		objc.GetClass("WKWebView"),
		objc.RegisterName("acceptsFirstMouse:"),
		objc.NewIMP(func(self objc.ID, cmd objc.SEL, event objc.ID) bool {
			if _, floating := pointerWindows[self]; floating {
				return true
			}
			return original != nil && original(self, cmd, event)
		}),
		"B@:@",
	)
	if previous != 0 {
		purego.RegisterFunc(&original, uintptr(previous))
	}
	return nil
}

func trackPointer(view, tracker objc.ID) {
	area := objc.ID(objc.GetClass("NSTrackingArea")).Send(objc.RegisterName("alloc")).Send(
		objc.RegisterName("initWithRect:options:owner:userInfo:"),
		cgRect{},
		uint(trackEnteredAndExited|trackActiveAlways|trackInVisibleRect),
		tracker,
		objc.ID(0),
	)
	view.Send(objc.RegisterName("addTrackingArea:"), area)
	area.Send(objc.RegisterName("release"))
}
