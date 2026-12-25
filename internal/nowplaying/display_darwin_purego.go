//go:build darwin && purego

package nowplaying

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"spotygo/internal/domain"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	mediaPlayerFramework = "/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer"
	commandHandlerClass  = "SpotyGoRemoteCommandHandler"
	commandSucceeded     = 0

	centerPlaying = 1
	centerPaused  = 2
	centerStopped = 3
)

type cgSize struct{ Width, Height float64 }

type infoKeys struct {
	title, artist, album, artwork, duration, position, rate objc.ID
}

type mediaCenter struct {
	center   objc.ID
	keys     infoKeys
	eligible bool
}

func newDisplay() display { return &mediaCenter{} }

func (m *mediaCenter) attach(commands commands) error {
	framework, err := purego.Dlopen(mediaPlayerFramework, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("open media player framework: %w", err)
	}
	for name, key := range map[string]*objc.ID{
		"MPMediaItemPropertyTitle":                    &m.keys.title,
		"MPMediaItemPropertyArtist":                   &m.keys.artist,
		"MPMediaItemPropertyAlbumTitle":               &m.keys.album,
		"MPMediaItemPropertyArtwork":                  &m.keys.artwork,
		"MPMediaItemPropertyPlaybackDuration":         &m.keys.duration,
		"MPNowPlayingInfoPropertyElapsedPlaybackTime": &m.keys.position,
		"MPNowPlayingInfoPropertyPlaybackRate":        &m.keys.rate,
	} {
		symbol, err := purego.Dlsym(framework, name)
		if err != nil {
			return fmt.Errorf("find %s: %w", name, err)
		}
		*key = **(**objc.ID)(unsafe.Pointer(&symbol))
	}

	if err := listen(commands); err != nil {
		return err
	}
	m.center = class("MPNowPlayingInfoCenter").Send(selector("defaultCenter"))
	if m.center == 0 {
		return errors.New("now playing center is missing")
	}
	return nil
}

func listen(commands commands) error {
	actions := []struct {
		command, action string
		run             func(event objc.ID)
	}{
		{"playCommand", "play:", func(objc.ID) { commands.play() }},
		{"pauseCommand", "pause:", func(objc.ID) { commands.pause() }},
		{"togglePlayPauseCommand", "toggle:", func(objc.ID) { commands.toggle() }},
		{"nextTrackCommand", "next:", func(objc.ID) { commands.next() }},
		{"previousTrackCommand", "previous:", func(objc.ID) { commands.previous() }},
		{"changePlaybackPositionCommand", "seek:", func(event objc.ID) {
			seconds := objc.Send[float64](event, selector("positionTime"))
			commands.seek(time.Duration(seconds * float64(time.Second)))
		}},
	}

	methods := make([]objc.MethodDef, len(actions))
	for i, action := range actions {
		methods[i] = objc.MethodDef{
			Cmd: selector(action.action),
			Fn: func(_ objc.ID, _ objc.SEL, event objc.ID) int {
				action.run(event)
				return commandSucceeded
			},
		}
	}
	handlerClass, err := objc.RegisterClass(commandHandlerClass, objc.GetClass("NSObject"), nil, nil, methods)
	if err != nil {
		return fmt.Errorf("register command handler: %w", err)
	}

	handler := objc.ID(handlerClass).Send(selector("new"))
	center := class("MPRemoteCommandCenter").Send(selector("sharedCommandCenter"))
	for _, action := range actions {
		command := center.Send(selector(action.command))
		command.Send(selector("addTarget:action:"), handler, selector(action.action))
		command.Send(selector("setEnabled:"), true)
	}
	return nil
}

func (m *mediaCenter) wantsCover() bool { return true }

func (m *mediaCenter) show(item item, cover []byte) error {
	if item.status == domain.StatusStopped {
		m.center.Send(selector("setNowPlayingInfo:"), objc.ID(0))
		m.center.Send(selector("setPlaybackState:"), centerStopped)
		return nil
	}

	rate, state := 0.0, centerPaused
	if item.playing() {
		state = centerPlaying
	}
	if item.status == domain.StatusPlaying {
		rate = 1
	}

	info := class("NSMutableDictionary").Send(selector("dictionary"))
	set := func(key, value objc.ID) { info.Send(selector("setObject:forKey:"), value, key) }
	set(m.keys.title, text(item.title))
	set(m.keys.artist, text(item.artist))
	set(m.keys.album, text(item.album))
	set(m.keys.duration, number(item.duration.Seconds()))
	set(m.keys.position, number(item.positionAt(time.Now()).Seconds()))
	set(m.keys.rate, number(rate))
	if artwork := newArtwork(cover); artwork != 0 {
		set(m.keys.artwork, artwork)
		artwork.Send(selector("release"))
	}
	m.center.Send(selector("setNowPlayingInfo:"), info)
	if !m.eligible {
		m.center.Send(selector("setPlaybackState:"), centerPlaying)
		m.eligible = true
	}
	m.center.Send(selector("setPlaybackState:"), state)
	return nil
}

func newArtwork(cover []byte) objc.ID {
	image := decode(cover)
	if image == 0 {
		return 0
	}
	size := objc.Send[cgSize](image, selector("size"))
	provider := objc.NewBlock(func(objc.Block, float64, float64) objc.ID { return decode(cover) })
	defer provider.Release()
	return class("MPMediaItemArtwork").Send(selector("alloc")).
		Send(selector("initWithBoundsSize:requestHandler:"), size, provider)
}

func decode(cover []byte) objc.ID {
	if len(cover) == 0 {
		return 0
	}
	data := class("NSData").Send(selector("dataWithBytes:length:"), unsafe.Pointer(unsafe.SliceData(cover)), len(cover))
	return class("NSImage").Send(selector("alloc")).Send(selector("initWithData:"), data).Send(selector("autorelease"))
}

func text(value string) objc.ID {
	return class("NSString").Send(selector("stringWithUTF8String:"), value)
}

func number(value float64) objc.ID {
	return class("NSNumber").Send(selector("numberWithDouble:"), value)
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func selector(name string) objc.SEL { return objc.RegisterName(name) }
