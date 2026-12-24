//go:build windows

package nowplaying

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"testing"
	"time"

	"spotygo/internal/domain"
)

func TestTransportControlsAcceptTrack(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	display := newDisplay()
	if err := display.attach(commands{}); err != nil {
		t.Fatal(err)
	}
	track := item{
		title: "Песня 🎧", artist: "A, B", album: "Album", status: domain.StatusPlaying,
		duration: 3 * time.Minute, position: time.Minute, takenAt: time.Now(),
	}
	for _, shown := range []struct {
		item  item
		cover []byte
	}{{track, nil}, {track, cover.Bytes()}, {item{status: domain.StatusStopped}, nil}} {
		if err := display.show(shown.item, shown.cover); err != nil {
			t.Fatalf("show %+v: %v", shown.item, err)
		}
	}
}
