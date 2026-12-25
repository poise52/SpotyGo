//go:build linux

package nowplaying

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	playerBusName  = "org.mpris.MediaPlayer2.spotygo"
	playerIdentity = "SpotyGo"

	playerPath  dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	trackPrefix dbus.ObjectPath = "/org/mpris/MediaPlayer2/Track/"
	noTrack     dbus.ObjectPath = "/org/mpris/MediaPlayer2/TrackList/NoTrack"

	applicationInterface = "org.mpris.MediaPlayer2"
	playerInterface      = "org.mpris.MediaPlayer2.Player"
	propertiesInterface  = "org.freedesktop.DBus.Properties"

	errorNotSupported    = "org.freedesktop.DBus.Error.NotSupported"
	errorReadOnly        = "org.freedesktop.DBus.Error.PropertyReadOnly"
	errorUnknownProperty = "org.freedesktop.DBus.Error.UnknownProperty"
	errorUnknownPart     = "org.freedesktop.DBus.Error.UnknownInterface"
)

type messageBus interface {
	ExportMethodTable(methods map[string]any, path dbus.ObjectPath, name string) error
	Emit(path dbus.ObjectPath, name string, values ...any) error
}

type mediaPlayer struct {
	connect func() (messageBus, error)
	bus     messageBus

	mu      sync.Mutex
	current item
}

func (m *mediaPlayer) attach(commands commands) error {
	bus, err := m.connect()
	if err != nil {
		return err
	}
	m.bus = bus
	for name, methods := range map[string]map[string]any{
		applicationInterface: {
			"Raise": func() *dbus.Error { return nil },
			"Quit":  func() *dbus.Error { return nil },
		},
		playerInterface: m.playerMethods(commands),
		propertiesInterface: {
			"Get":    m.property,
			"GetAll": m.properties,
			"Set": func(_, name string, _ dbus.Variant) *dbus.Error {
				return dbus.NewError(errorReadOnly, []any{name + " is read-only"})
			},
		},
	} {
		if err := bus.ExportMethodTable(methods, playerPath, name); err != nil {
			return fmt.Errorf("export %s: %w", name, err)
		}
	}
	return nil
}

func (m *mediaPlayer) playerMethods(commands commands) map[string]any {
	press := func(command func()) func() *dbus.Error {
		return func() *dbus.Error {
			command()
			return nil
		}
	}
	return map[string]any{
		"Play":      press(commands.play),
		"Pause":     press(commands.pause),
		"PlayPause": press(commands.toggle),
		"Stop":      press(commands.pause),
		"Next":      press(commands.next),
		"Previous":  press(commands.previous),
		"Seek": func(offset int64) *dbus.Error {
			current := m.item()
			position := current.positionAt(time.Now()) + time.Duration(offset)*time.Microsecond
			if position > current.duration {
				commands.next()
				return nil
			}
			commands.seek(max(position, 0))
			return nil
		},
		"SetPosition": func(track dbus.ObjectPath, microseconds int64) *dbus.Error {
			current := m.item()
			position := time.Duration(microseconds) * time.Microsecond
			if track == trackPath(current) && position >= 0 && position <= current.duration {
				commands.seek(position)
			}
			return nil
		},
		"OpenUri": func(string) *dbus.Error {
			return dbus.NewError(errorNotSupported, []any{"opening links is not supported"})
		},
	}
}

func (m *mediaPlayer) wantsCover() bool { return false }

func (m *mediaPlayer) show(item item, _ []byte) error {
	m.mu.Lock()
	jumped := item.jumpedFrom(m.current)
	m.current = item
	m.mu.Unlock()

	changed := playerProperties(item)
	delete(changed, "Position")
	err := m.bus.Emit(playerPath, propertiesInterface+".PropertiesChanged", playerInterface, changed, []string{})
	if !jumped {
		return err
	}
	return errors.Join(err, m.bus.Emit(playerPath, playerInterface+".Seeked", item.positionAt(time.Now()).Microseconds()))
}

func (m *mediaPlayer) item() item {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}

func (m *mediaPlayer) property(part, name string) (dbus.Variant, *dbus.Error) {
	properties, err := m.properties(part)
	if err != nil {
		return dbus.Variant{}, err
	}
	value, found := properties[name]
	if !found {
		return dbus.Variant{}, dbus.NewError(errorUnknownProperty, []any{name})
	}
	return value, nil
}

func (m *mediaPlayer) properties(part string) (map[string]dbus.Variant, *dbus.Error) {
	switch part {
	case applicationInterface:
		return map[string]dbus.Variant{
			"Identity":            dbus.MakeVariant(playerIdentity),
			"CanQuit":             dbus.MakeVariant(false),
			"CanRaise":            dbus.MakeVariant(false),
			"HasTrackList":        dbus.MakeVariant(false),
			"SupportedUriSchemes": dbus.MakeVariant([]string{}),
			"SupportedMimeTypes":  dbus.MakeVariant([]string{}),
		}, nil
	case playerInterface:
		return playerProperties(m.item()), nil
	default:
		return nil, dbus.NewError(errorUnknownPart, []any{part})
	}
}

func playerProperties(item item) map[string]dbus.Variant {
	status := "Paused"
	switch {
	case item.playing():
		status = "Playing"
	case item.title == "":
		status = "Stopped"
	}
	loaded := dbus.MakeVariant(item.title != "")
	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(status),
		"Metadata":       dbus.MakeVariant(metadata(item)),
		"Position":       dbus.MakeVariant(item.positionAt(time.Now()).Microseconds()),
		"Rate":           dbus.MakeVariant(1.0),
		"MinimumRate":    dbus.MakeVariant(1.0),
		"MaximumRate":    dbus.MakeVariant(1.0),
		"CanPlay":        loaded,
		"CanPause":       loaded,
		"CanSeek":        loaded,
		"CanGoNext":      loaded,
		"CanGoPrevious":  loaded,
		"CanControl":     dbus.MakeVariant(true),
	}
}

func metadata(item item) map[string]dbus.Variant {
	values := map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(trackPath(item))}
	if item.title == "" {
		return values
	}
	values["mpris:length"] = dbus.MakeVariant(item.duration.Microseconds())
	values["xesam:title"] = dbus.MakeVariant(item.title)
	values["xesam:artist"] = dbus.MakeVariant([]string{item.artist})
	values["xesam:album"] = dbus.MakeVariant(item.album)
	if item.coverURL != "" {
		values["mpris:artUrl"] = dbus.MakeVariant(item.coverURL)
	}
	return values
}

func trackPath(item item) dbus.ObjectPath {
	if path := trackPrefix + dbus.ObjectPath(item.id); item.id != "" && path.IsValid() {
		return path
	}
	return noTrack
}
