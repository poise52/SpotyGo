package app

import (
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const instanceID = "com.spotygo.app"

func singleInstance(focus func()) *application.SingleInstanceOptions {
	if runtime.GOOS == "linux" && os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil
	}
	shareFocusRight()
	return &application.SingleInstanceOptions{
		UniqueID:               instanceID,
		OnSecondInstanceLaunch: func(application.SecondInstanceData) { focus() },
	}
}
