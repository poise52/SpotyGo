//go:build linux

package nowplaying

import (
	"testing"
	"time"

	"spotygo/internal/domain"

	"github.com/godbus/dbus/v5"
)

type fakeBus struct {
	methods map[string]map[string]any
	signals map[string][]any
}

func (f *fakeBus) ExportMethodTable(methods map[string]any, _ dbus.ObjectPath, name string) error {
	f.methods[name] = methods
	return nil
}

func (f *fakeBus) Emit(_ dbus.ObjectPath, name string, values ...any) error {
	f.signals[name] = values
	return nil
}

func attachPlayer(t *testing.T) (*mediaPlayer, *fakeBus, chan string) {
	t.Helper()
	bus := &fakeBus{methods: make(map[string]map[string]any), signals: make(map[string][]any)}
	player := &mediaPlayer{connect: func() (messageBus, error) { return bus, nil }}
	pressed := make(chan string, 8)
	press := func(name string) func() { return func() { pressed <- name } }
	if err := player.attach(commands{
		play:     press("play"),
		pause:    press("pause"),
		toggle:   press("toggle"),
		next:     press("next"),
		previous: press("previous"),
		seek:     func(position time.Duration) { pressed <- "seek " + position.String() },
	}); err != nil {
		t.Fatal(err)
	}
	return player, bus, pressed
}

func pausedItem() item {
	return item{
		id: "track1", title: "one", artist: "A, B", album: "Album", coverURL: "https://cover",
		status: domain.StatusPaused, duration: 200 * time.Second, position: 30 * time.Second, takenAt: time.Now(),
	}
}

func TestMediaPlayerRunsCommands(t *testing.T) {
	player, bus, pressed := attachPlayer(t)
	if err := player.show(pausedItem(), nil); err != nil {
		t.Fatal(err)
	}
	methods := bus.methods[playerInterface]
	press := func(name string) { methods[name].(func() *dbus.Error)() }
	seek := methods["Seek"].(func(int64) *dbus.Error)
	setPosition := methods["SetPosition"].(func(dbus.ObjectPath, int64) *dbus.Error)

	for _, test := range []struct {
		press func()
		want  string
	}{
		{func() { press("Play") }, "play"},
		{func() { press("Pause") }, "pause"},
		{func() { press("PlayPause") }, "toggle"},
		{func() { press("Stop") }, "pause"},
		{func() { press("Next") }, "next"},
		{func() { press("Previous") }, "previous"},
		{func() { seek(10_000_000) }, "seek 40s"},
		{func() { seek(-60_000_000) }, "seek 0s"},
		{func() { seek(500_000_000) }, "next"},
		{func() { setPosition(trackPrefix+"track1", 90_000_000) }, "seek 1m30s"},
	} {
		test.press()
		if got := receive(t, pressed); got != test.want {
			t.Fatalf("got %q, want %q", got, test.want)
		}
	}

	setPosition(trackPrefix+"other", 90_000_000)
	setPosition(trackPrefix+"track1", 900_000_000)
	expectSilence(t, pressed)
}

func TestMediaPlayerDescribesTrack(t *testing.T) {
	player, bus, _ := attachPlayer(t)
	if err := player.show(pausedItem(), nil); err != nil {
		t.Fatal(err)
	}
	get := bus.methods[propertiesInterface]["Get"].(func(string, string) (dbus.Variant, *dbus.Error))
	value := func(name string) any {
		t.Helper()
		found, err := get(playerInterface, name)
		if err != nil {
			t.Fatal(err)
		}
		return found.Value()
	}

	if got := value("PlaybackStatus"); got != "Paused" {
		t.Fatalf("unexpected status %v", got)
	}
	if got := value("Position"); got != int64(30_000_000) {
		t.Fatalf("unexpected position %v", got)
	}
	track := value("Metadata").(map[string]dbus.Variant)
	if track["xesam:title"].Value() != "one" || track["mpris:length"].Value() != int64(200_000_000) ||
		track["mpris:trackid"].Value() != trackPrefix+"track1" || track["mpris:artUrl"].Value() != "https://cover" {
		t.Fatalf("unexpected metadata %v", track)
	}
	if _, err := get(playerInterface, "Unknown"); err == nil {
		t.Fatal("unknown property was found")
	}

	changed := bus.signals[propertiesInterface+".PropertiesChanged"][1].(map[string]dbus.Variant)
	if _, found := changed["Position"]; found || changed["PlaybackStatus"].Value() != "Paused" {
		t.Fatalf("unexpected change %v", changed)
	}
	if got := bus.signals[playerInterface+".Seeked"][0]; got != int64(30_000_000) {
		t.Fatalf("unexpected seek signal %v", got)
	}

	if err := player.show(item{status: domain.StatusStopped}, nil); err != nil {
		t.Fatal(err)
	}
	if value("PlaybackStatus") != "Stopped" || value("CanPlay") != false {
		t.Fatal("stopped player still offers a track")
	}
}

func TestMediaPlayerAnnouncesOnlyJumps(t *testing.T) {
	player, bus, _ := attachPlayer(t)
	show := func(shown item) bool {
		t.Helper()
		delete(bus.signals, playerInterface+".Seeked")
		if err := player.show(shown, nil); err != nil {
			t.Fatal(err)
		}
		_, jumped := bus.signals[playerInterface+".Seeked"]
		return jumped
	}

	current := pausedItem()
	if !show(current) {
		t.Fatal("a new track was not announced")
	}
	current.status = domain.StatusPlaying
	if show(current) {
		t.Fatal("resuming looks like a jump")
	}
	current.position = 90 * time.Second
	if !show(current) {
		t.Fatal("a jump was not announced")
	}
}
