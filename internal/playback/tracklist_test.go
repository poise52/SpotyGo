package playback

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"spotygo/internal/domain"
)

func makeTracks(count int) []domain.Track {
	tracks := make([]domain.Track, count)
	for i := range tracks {
		tracks[i] = domain.Track{
			ID:   fmt.Sprintf("t%d", i),
			URI:  fmt.Sprintf("spotify:track:t%d", i),
			Name: fmt.Sprintf("Track %d", i),
		}
	}
	return tracks
}

func sequence() func() string {
	next := 0
	return func() string {
		next++
		return strconv.Itoa(next)
	}
}

func uris(tracks []domain.Track) []string {
	out := make([]string, len(tracks))
	for i, track := range tracks {
		out[i] = track.URI
	}
	return out
}

func TestTrackListShuffleKeepsCurrentAndRestoresOrder(t *testing.T) {
	list, err := newTrackList("", makeTracks(40), "spotify:track:t7", false, false, sequence())
	if err != nil {
		t.Fatal(err)
	}

	list.setShuffled(true)
	if list.current().URI != "spotify:track:t7" {
		t.Fatalf("shuffle changed the current track: %s", list.current().URI)
	}
	shuffled := uris(list.upcoming(100))
	if len(shuffled) != 39 || slices.Contains(shuffled, "spotify:track:t7") {
		t.Fatalf("shuffle must cover every other track once, got %d", len(shuffled))
	}

	list.setShuffled(false)
	if next, _ := list.next(); list.current().URI != "spotify:track:t7" || next.URI != "spotify:track:t8" {
		t.Fatalf("original order is lost: current=%s next=%s", list.current().URI, next.URI)
	}
}

func TestTrackListWrapAndBounds(t *testing.T) {
	list, err := newTrackList("", makeTracks(3), "spotify:track:t2", false, false, sequence())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := list.next(); ok {
		t.Fatal("last track must not have a successor without repeat")
	}
	list.wrap = true
	if next, ok := list.next(); !ok || next.URI != "spotify:track:t0" {
		t.Fatalf("repeat must wrap to the first track, got %+v", next)
	}
	if !list.back() || !list.back() || list.back() {
		t.Fatal("back must stop at the first track")
	}
}

func TestTrackListRemoveKeepsOrder(t *testing.T) {
	list, err := newTrackList("", makeTracks(5), "spotify:track:t2", false, false, sequence())
	if err != nil {
		t.Fatal(err)
	}
	if !list.remove(list.items[0].QueueID) || !list.remove(list.items[2].QueueID) {
		t.Fatal("expected removals to succeed")
	}
	if list.remove(list.current().QueueID) {
		t.Fatal("current track must not be removable")
	}
	if got := uris(list.upcoming(10)); list.current().URI != "spotify:track:t2" || !slices.Equal(got, []string{"spotify:track:t4"}) {
		t.Fatalf("unexpected list after removal: current=%s upcoming=%v", list.current().URI, got)
	}
}

func TestTrackListAppendSkipsDuplicatesAndLocalFiles(t *testing.T) {
	tracks := append(makeTracks(2), domain.Track{URI: "spotify:local:x"})
	list, err := newTrackList("", tracks, "", false, false, sequence())
	if err != nil {
		t.Fatal(err)
	}
	list.setShuffled(true)
	list.append(makeTracks(4), sequence())
	if len(list.items) != 4 || len(list.order) != 4 {
		t.Fatalf("unexpected sizes: items=%d order=%d", len(list.items), len(list.order))
	}
}

func TestTrackListRejectsUnknownStart(t *testing.T) {
	for _, tc := range []struct {
		tracks []domain.Track
		start  string
	}{{nil, ""}, {makeTracks(2), "spotify:track:missing"}} {
		if _, err := newTrackList("", tc.tracks, tc.start, false, false, sequence()); !errors.Is(err, domain.ErrInvalidURI) {
			t.Fatalf("expected invalid uri, got %v", err)
		}
	}
}
