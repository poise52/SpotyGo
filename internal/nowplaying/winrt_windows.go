//go:build windows

package nowplaying

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	methodQueryInterface = 0
	methodRelease        = 2
	methodInvoke         = 3

	singleThreadedApartment = 0

	resultOK          = 0
	resultFalse       = 1
	resultNoInterface = 0x80004002
	resultChangedMode = 0x80010106
)

var (
	combase = windows.NewLazySystemDLL("combase.dll")
	shcore  = windows.NewLazySystemDLL("shcore.dll")
	shlwapi = windows.NewLazySystemDLL("shlwapi.dll")

	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance     = combase.NewProc("RoActivateInstance")
	procCreateString           = combase.NewProc("WindowsCreateString")
	procDeleteString           = combase.NewProc("WindowsDeleteString")
	procCreateMemoryStream     = shlwapi.NewProc("SHCreateMemStream")
	procWrapStream             = shcore.NewProc("CreateRandomAccessStreamOverStream")

	idUnknown      = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	idAgileObject  = windows.GUID{Data1: 0x94ea2b94, Data2: 0xe9cc, Data3: 0x49e0, Data4: [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	idRandomStream = windows.GUID{Data1: 0x905a0fe1, Data2: 0xbc53, Data3: 0x11df, Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda}}
)

func initializeRuntime() error {
	result, _, _ := procRoInitialize.Call(singleThreadedApartment)
	if result == resultFalse || uint32(result) == resultChangedMode {
		return nil
	}
	return checkResult(result)
}

func checkResult(result uintptr) error {
	if int32(result) < 0 {
		return syscall.Errno(uint32(result))
	}
	return nil
}

type comObject struct{ methods *[64]uintptr }

//go:uintptrescapes
func (o *comObject) call(method uintptr, args ...uintptr) error {
	result, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return checkResult(result)
}

func (o *comObject) object(method uintptr) (*comObject, error) {
	var found *comObject
	err := o.call(method, uintptr(unsafe.Pointer(&found)))
	return found, err
}

func (o *comObject) query(id *windows.GUID) (*comObject, error) {
	var found *comObject
	err := o.call(methodQueryInterface, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&found)))
	return found, err
}

func (o *comObject) setText(method uintptr, value string) error {
	text, err := newRuntimeString(value)
	if err != nil {
		return err
	}
	defer deleteRuntimeString(text)
	return o.call(method, text)
}

func (o *comObject) release() {
	if o != nil {
		_, _, _ = syscall.SyscallN(o.methods[methodRelease], uintptr(unsafe.Pointer(o)))
	}
}

func newRuntimeString(value string) (uintptr, error) {
	units, err := windows.UTF16FromString(value)
	if err != nil {
		return 0, err
	}
	var text uintptr
	result, _, _ := procCreateString.Call(
		uintptr(unsafe.Pointer(unsafe.SliceData(units))),
		uintptr(len(units)-1),
		uintptr(unsafe.Pointer(&text)),
	)
	return text, checkResult(result)
}

func deleteRuntimeString(text uintptr) {
	_, _, _ = procDeleteString.Call(text)
}

func activationFactory(class string, id *windows.GUID) (*comObject, error) {
	name, err := newRuntimeString(class)
	if err != nil {
		return nil, err
	}
	defer deleteRuntimeString(name)
	var factory *comObject
	result, _, _ := procRoGetActivationFactory.Call(name, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&factory)))
	if err := checkResult(result); err != nil {
		return nil, fmt.Errorf("get factory of %s: %w", class, err)
	}
	return factory, nil
}

func activate(class string, id *windows.GUID) (*comObject, error) {
	name, err := newRuntimeString(class)
	if err != nil {
		return nil, err
	}
	defer deleteRuntimeString(name)
	var instance *comObject
	result, _, _ := procRoActivateInstance.Call(name, uintptr(unsafe.Pointer(&instance)))
	if err := checkResult(result); err != nil {
		return nil, fmt.Errorf("activate %s: %w", class, err)
	}
	defer instance.release()
	return instance.query(id)
}

func newRandomAccessStream(content []byte) (*comObject, error) {
	address, _, err := procCreateMemoryStream.Call(uintptr(unsafe.Pointer(unsafe.SliceData(content))), uintptr(len(content)))
	if address == 0 {
		return nil, fmt.Errorf("create memory stream: %w", err)
	}
	memory := *(**comObject)(unsafe.Pointer(&address))
	defer memory.release()

	var stream *comObject
	result, _, _ := procWrapStream.Call(address, 0, uintptr(unsafe.Pointer(&idRandomStream)), uintptr(unsafe.Pointer(&stream)))
	return stream, checkResult(result)
}

type eventHandler struct {
	methods *[methodInvoke + 1]uintptr
	id      windows.GUID
	run     func(event *comObject)
}

var eventHandlerMethods = [methodInvoke + 1]uintptr{
	windows.NewCallback(func(handler *eventHandler, id *windows.GUID, found **eventHandler) uintptr {
		if *id != idUnknown && *id != idAgileObject && *id != handler.id {
			*found = nil
			return resultNoInterface
		}
		*found = handler
		return resultOK
	}),
	windows.NewCallback(func(*eventHandler) uintptr { return 1 }),
	windows.NewCallback(func(*eventHandler) uintptr { return 1 }),
	windows.NewCallback(func(handler *eventHandler, _, event *comObject) uintptr {
		handler.run(event)
		return resultOK
	}),
}

func newEventHandler(id windows.GUID, run func(event *comObject)) *eventHandler {
	return &eventHandler{methods: &eventHandlerMethods, id: id, run: run}
}
