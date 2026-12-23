//go:build darwin && purego

package app

import (
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func enableSeamlessBackdrop(window application.Window) {
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			handle := objc.ID(uintptr(window.NativeWindow()))
			if handle == 0 {
				return
			}
			webview := findWebview(handle.Send(objc.RegisterName("contentView")))
			if webview == 0 || !respondsTo(webview, "_setDrawsBackground:") {
				return
			}
			webview.Send(objc.RegisterName("_setDrawsBackground:"), false)
		})
	})
}

func findWebview(contentView objc.ID) objc.ID {
	subviews := contentView.Send(objc.RegisterName("subviews"))
	webviewClass := objc.GetClass("WKWebView")
	for index := range objc.Send[uint](subviews, objc.RegisterName("count")) {
		view := subviews.Send(objc.RegisterName("objectAtIndex:"), index)
		if objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), webviewClass) {
			return view
		}
	}
	return 0
}

func respondsTo(object objc.ID, selector string) bool {
	return objc.Send[bool](object, objc.RegisterName("respondsToSelector:"), objc.RegisterName(selector))
}
