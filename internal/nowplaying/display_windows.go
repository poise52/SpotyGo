//go:build windows

package nowplaying

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"spotygo/internal/domain"

	"golang.org/x/sys/windows"
)

const (
	controlsClass  = "Windows.Media.SystemMediaTransportControls"
	timelineClass  = "Windows.Media.SystemMediaTransportControlsTimelineProperties"
	referenceClass = "Windows.Storage.Streams.RandomAccessStreamReference"

	methodGetForWindow = 6

	methodSetStatus      = 7
	methodDisplayUpdater = 8
	methodSetEnabled     = 11
	methodEnablePlay     = 13
	methodEnablePause    = 17
	methodEnablePrevious = 25
	methodEnableNext     = 27
	methodOnPressed      = 32

	methodUpdateTimeline = 12
	methodOnSeek         = 13

	methodSetType      = 7
	methodSetThumbnail = 11
	methodMusic        = 12
	methodClear        = 16
	methodUpdate       = 17

	methodSetTitle  = 7
	methodSetArtist = 11
	methodSetAlbum  = 7

	methodSetEnd      = 9
	methodSetMaxSeek  = 13
	methodSetPosition = 15

	methodEventValue          = 6
	methodReferenceFromStream = 8

	enabled      = 1
	typeMusic    = 1
	timeSpanTick = 100 * time.Nanosecond

	statusClosed  = 0
	statusPlaying = 3
	statusPaused  = 4

	buttonPlay     = 0
	buttonPause    = 1
	buttonNext     = 6
	buttonPrevious = 7
)

var (
	procCreateWindow = windows.NewLazySystemDLL("user32.dll").NewProc("CreateWindowExW")

	idControlsInterop  = windows.GUID{Data1: 0xddb0472d, Data2: 0xc911, Data3: 0x4a1f, Data4: [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	idControls         = windows.GUID{Data1: 0x99fa3ff4, Data2: 0x1742, Data3: 0x42a6, Data4: [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	idSeekableControls = windows.GUID{Data1: 0xea98d2f6, Data2: 0x7f3c, Data3: 0x4af2, Data4: [8]byte{0xa5, 0x86, 0x72, 0x88, 0x98, 0x08, 0xef, 0xb1}}
	idAlbumProperties  = windows.GUID{Data1: 0x00368462, Data2: 0x97d3, Data3: 0x44b9, Data4: [8]byte{0xb0, 0x0f, 0x00, 0x8a, 0xfc, 0xef, 0xaf, 0x18}}
	idTimeline         = windows.GUID{Data1: 0x5125316a, Data2: 0xc3a2, Data3: 0x475b, Data4: [8]byte{0x85, 0x07, 0x93, 0x53, 0x4d, 0xc8, 0x8f, 0x15}}
	idReferenceFactory = windows.GUID{Data1: 0x857309dc, Data2: 0x3fbf, Data3: 0x4e7d, Data4: [8]byte{0x98, 0x6f, 0xef, 0x3b, 0x1a, 0x07, 0xa9, 0x64}}
	idPressedHandler   = windows.GUID{Data1: 0x0557e996, Data2: 0x7b23, Data3: 0x5bae, Data4: [8]byte{0xaa, 0x81, 0xea, 0x0d, 0x67, 0x11, 0x43, 0xa4}}
	idSeekHandler      = windows.GUID{Data1: 0x44e34f15, Data2: 0xbdc0, Data3: 0x50a7, Data4: [8]byte{0xac, 0xe4, 0x39, 0xe9, 0x1f, 0xb7, 0x53, 0xf1}}
)

type transportControls struct {
	controls, seekable, updater, music, album *comObject
	pressed, seeked                           *eventHandler
}

func newDisplay() display { return &transportControls{} }

func (t *transportControls) attach(commands commands) error {
	if err := initializeRuntime(); err != nil {
		return fmt.Errorf("initialize windows runtime: %w", err)
	}
	if err := t.open(); err != nil {
		return err
	}
	if err := t.listen(commands); err != nil {
		return fmt.Errorf("listen to media keys: %w", err)
	}
	for _, button := range []uintptr{methodEnablePlay, methodEnablePause, methodEnablePrevious, methodEnableNext} {
		if err := t.controls.call(button, enabled); err != nil {
			return fmt.Errorf("enable media key: %w", err)
		}
	}
	return nil
}

func (t *transportControls) open() error {
	window, err := newHiddenWindow()
	if err != nil {
		return err
	}
	interop, err := activationFactory(controlsClass, &idControlsInterop)
	if err != nil {
		return err
	}
	defer interop.release()
	if err := interop.call(
		methodGetForWindow,
		window,
		uintptr(unsafe.Pointer(&idControls)),
		uintptr(unsafe.Pointer(&t.controls)),
	); err != nil {
		return fmt.Errorf("get media controls: %w", err)
	}
	if t.seekable, err = t.controls.query(&idSeekableControls); err != nil {
		return fmt.Errorf("get seekable media controls: %w", err)
	}
	if t.updater, err = t.controls.object(methodDisplayUpdater); err != nil {
		return fmt.Errorf("get media display: %w", err)
	}
	if err := t.updater.call(methodSetType, typeMusic); err != nil {
		return fmt.Errorf("set media type: %w", err)
	}
	if t.music, err = t.updater.object(methodMusic); err != nil {
		return fmt.Errorf("get music properties: %w", err)
	}
	if t.album, err = t.music.query(&idAlbumProperties); err != nil {
		return fmt.Errorf("get album properties: %w", err)
	}
	return nil
}

func newHiddenWindow() (uintptr, error) {
	class, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		return 0, err
	}
	window, _, err := procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if window == 0 {
		return 0, fmt.Errorf("create media window: %w", err)
	}
	return window, nil
}

func (t *transportControls) listen(commands commands) error {
	t.pressed = newEventHandler(idPressedHandler, func(event *comObject) {
		var button int32
		if event.call(methodEventValue, uintptr(unsafe.Pointer(&button))) != nil {
			return
		}
		switch button {
		case buttonPlay:
			commands.play()
		case buttonPause:
			commands.pause()
		case buttonNext:
			commands.next()
		case buttonPrevious:
			commands.previous()
		}
	})
	t.seeked = newEventHandler(idSeekHandler, func(event *comObject) {
		var ticks int64
		if event.call(methodEventValue, uintptr(unsafe.Pointer(&ticks))) == nil {
			commands.seek(time.Duration(ticks) * timeSpanTick)
		}
	})
	var token int64
	return errors.Join(
		t.controls.call(methodOnPressed, uintptr(unsafe.Pointer(t.pressed)), uintptr(unsafe.Pointer(&token))),
		t.seekable.call(methodOnSeek, uintptr(unsafe.Pointer(t.seeked)), uintptr(unsafe.Pointer(&token))),
	)
}

func (t *transportControls) wantsCover() bool { return true }

func (t *transportControls) show(item item, cover []byte) error {
	if item.status == domain.StatusStopped {
		return errors.Join(
			t.updater.call(methodClear),
			t.updater.call(methodUpdate),
			t.controls.call(methodSetStatus, statusClosed),
			t.controls.call(methodSetEnabled, 0),
		)
	}
	status := uintptr(statusPaused)
	if item.playing() {
		status = statusPlaying
	}
	return errors.Join(
		t.controls.call(methodSetEnabled, enabled),
		t.updater.call(methodSetType, typeMusic),
		t.music.setText(methodSetTitle, item.title),
		t.music.setText(methodSetArtist, item.artist),
		t.album.setText(methodSetAlbum, item.album),
		t.showCover(cover),
		t.updater.call(methodUpdate),
		t.controls.call(methodSetStatus, status),
		t.showTimeline(item),
	)
}

func (t *transportControls) showCover(cover []byte) error {
	if len(cover) == 0 {
		return t.updater.call(methodSetThumbnail, 0)
	}
	stream, err := newRandomAccessStream(cover)
	if err != nil {
		return fmt.Errorf("wrap cover: %w", err)
	}
	defer stream.release()
	factory, err := activationFactory(referenceClass, &idReferenceFactory)
	if err != nil {
		return err
	}
	defer factory.release()
	var reference *comObject
	if err := factory.call(
		methodReferenceFromStream,
		uintptr(unsafe.Pointer(stream)),
		uintptr(unsafe.Pointer(&reference)),
	); err != nil {
		return fmt.Errorf("reference cover: %w", err)
	}
	defer reference.release()
	return t.updater.call(methodSetThumbnail, uintptr(unsafe.Pointer(reference)))
}

func (t *transportControls) showTimeline(item item) error {
	timeline, err := activate(timelineClass, &idTimeline)
	if err != nil {
		return err
	}
	defer timeline.release()
	duration := uintptr(item.duration / timeSpanTick)
	return errors.Join(
		timeline.call(methodSetEnd, duration),
		timeline.call(methodSetMaxSeek, duration),
		timeline.call(methodSetPosition, uintptr(item.positionAt(time.Now())/timeSpanTick)),
		t.seekable.call(methodUpdateTimeline, uintptr(unsafe.Pointer(timeline))),
	)
}
