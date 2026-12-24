//go:build !darwin || !purego

package app

import "github.com/wailsapp/wails/v3/pkg/application"

func enableSmoothZoom(application.Window) {}

func enableSeamlessBackdrop(application.Window) {}

func enableBackgroundPointer(application.Window) {}
