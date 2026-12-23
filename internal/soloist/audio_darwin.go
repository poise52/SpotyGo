//go:build darwin

package soloist

import (
	"bytes"
	"context"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"spotygo/internal/domain"
)

const (
	coreAudioPath      = "/System/Library/Frameworks/CoreAudio.framework/CoreAudio"
	coreFoundationPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"

	audioSystemObject    = 1
	cfStringEncodingUTF8 = 0x08000100
	cfStringBufferSize   = 1024

	selectorDevices  = 0x64657623
	selectorStreams  = 0x73746d23
	selectorIsHidden = 0x6869646e
	selectorUID      = 0x75696420
	selectorName     = 0x6c6e616d
	scopeGlobal      = 0x676c6f62
	scopeOutput      = 0x6f757470
)

type audioPropertyAddress struct {
	selector uint32
	scope    uint32
	element  uint32
}

type coreAudio struct {
	dataSize  func(object uint32, address *audioPropertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size *uint32) int32
	data      func(object uint32, address *audioPropertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size *uint32, out unsafe.Pointer) int32
	getString func(ref uintptr, buffer *byte, size int, encoding uint32) bool
	release   func(ref uintptr)
}

var loadCoreAudio = sync.OnceValues(func() (*coreAudio, error) {
	audio, err := purego.Dlopen(coreAudioPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	foundation, err := purego.Dlopen(coreFoundationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	lib := &coreAudio{}
	purego.RegisterLibFunc(&lib.dataSize, audio, "AudioObjectGetPropertyDataSize")
	purego.RegisterLibFunc(&lib.data, audio, "AudioObjectGetPropertyData")
	purego.RegisterLibFunc(&lib.getString, foundation, "CFStringGetCString")
	purego.RegisterLibFunc(&lib.release, foundation, "CFRelease")
	return lib, nil
})

func listAudioDevices(context.Context) []domain.AudioDevice {
	devices := []domain.AudioDevice{}
	lib, err := loadCoreAudio()
	if err != nil {
		return devices
	}
	for _, id := range lib.deviceIDs() {
		if lib.isOutput(id) && !lib.isHidden(id) {
			devices = appendAudioDevice(devices, lib.text(id, selectorUID), lib.text(id, selectorName))
		}
	}
	return devices
}

func (c *coreAudio) deviceIDs() []uint32 {
	address := audioPropertyAddress{selector: selectorDevices, scope: scopeGlobal}
	var size uint32
	if c.dataSize(audioSystemObject, &address, 0, nil, &size) != 0 || size < 4 {
		return nil
	}
	ids := make([]uint32, size/4)
	if c.data(audioSystemObject, &address, 0, nil, &size, unsafe.Pointer(&ids[0])) != 0 {
		return nil
	}
	return ids[:min(int(size/4), len(ids))]
}

func (c *coreAudio) isOutput(id uint32) bool {
	address := audioPropertyAddress{selector: selectorStreams, scope: scopeOutput}
	var size uint32
	return c.dataSize(id, &address, 0, nil, &size) == 0 && size > 0
}

func (c *coreAudio) isHidden(id uint32) bool {
	address := audioPropertyAddress{selector: selectorIsHidden, scope: scopeGlobal}
	var hidden uint32
	size := uint32(unsafe.Sizeof(hidden))
	return c.data(id, &address, 0, nil, &size, unsafe.Pointer(&hidden)) == 0 && hidden != 0
}

func (c *coreAudio) text(id, selector uint32) string {
	address := audioPropertyAddress{selector: selector, scope: scopeGlobal}
	var ref uintptr
	size := uint32(unsafe.Sizeof(ref))
	if c.data(id, &address, 0, nil, &size, unsafe.Pointer(&ref)) != 0 || ref == 0 {
		return ""
	}
	defer c.release(ref)

	buffer := make([]byte, cfStringBufferSize)
	if !c.getString(ref, &buffer[0], len(buffer), cfStringEncodingUTF8) {
		return ""
	}
	text, _, _ := bytes.Cut(buffer, []byte{0})
	return string(text)
}
