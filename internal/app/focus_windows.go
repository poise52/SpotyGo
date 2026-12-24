//go:build windows

package app

import "golang.org/x/sys/windows"

const anyProcess = 0xFFFFFFFF

func shareFocusRight() {
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(anyProcess)
}
