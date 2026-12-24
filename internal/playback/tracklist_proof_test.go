package playback

import (
	"fmt"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

const provenListSize = 5

func permutations(size int) [][]int {
	if size == 0 {
		return [][]int{{}}
	}
	var all [][]int
	for _, shorter := range permutations(size - 1) {
		for position := range size {
			all = append(all, slices.Insert(slices.Clone(shorter), position, size-1))
		}
	}
	return all
}

func forEveryTrackList(t *testing.T, check func(t *testing.T, build func() *trackList)) {
	t.Helper()
	states := 0
	for size := 1; size <= provenListSize; size++ {
		for _, order := range permutations(size) {
			for cursor := range size {
				for _, wrap := range []bool{false, true} {
					for _, shuffled := range []bool{false, true} {
						if !shuffled && !slices.IsSorted(order) {
							continue
						}
						build := func() *trackList {
							list, err := newTrackList("spotify:artist:a", makeTracks(size), "", false, wrap, sequence())
							must(t, err)
							list.order, list.cursor, list.shuffled = slices.Clone(order), cursor, shuffled
							return list
						}
						states++
						check(t, build)
						if t.Failed() {
							t.Fatalf("counterexample: %s", describeList(build()))
						}
					}
				}
			}
		}
	}
	t.Logf("checked %d states", states)
}

func describeList(l *trackList) string {
	return fmt.Sprintf("order=%v cursor=%d shuffled=%t wrap=%t", l.order, l.cursor, l.shuffled, l.wrap)
}

func playOrder(l *trackList) []string {
	tracks := make([]string, len(l.order))
	for i, index := range l.order {
		tracks[i] = l.items[index].URI
	}
	return tracks
}

func expectSoundList(t *testing.T, after string, l *trackList) {
	t.Helper()
	sorted := slices.Sorted(slices.Values(l.order))
	for i, index := range sorted {
		if i != index {
			t.Errorf("after %s the order is not a permutation: %v", after, l.order)
			return
		}
	}
	ids := make(map[string]struct{}, len(l.items))
	for _, track := range l.items {
		ids[track.QueueID] = struct{}{}
		if _, known := l.known[track.URI]; !known {
			t.Errorf("after %s %s is not known", after, track.URI)
		}
	}
	switch {
	case len(l.order) != len(l.items) || len(ids) != len(l.items):
		t.Errorf("after %s %d tracks have %d places and %d ids", after, len(l.items), len(l.order), len(ids))
	case l.cursor < 0 || l.cursor >= len(l.order):
		t.Errorf("after %s the cursor left the list: %s", after, describeList(l))
	case !l.shuffled && !slices.IsSorted(l.order):
		t.Errorf("after %s the plain order is mixed: %v", after, l.order)
	}
}

func TestProofUpcomingFollowsTheOrder(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		list := build()
		want := playOrder(list)[list.cursor+1:]
		if list.wrap {
			want = append(slices.Clone(want), playOrder(list)[:list.cursor+1]...)
		}
		for limit := range provenListSize + 2 {
			if got := uris(list.upcoming(limit)); !slices.Equal(got, want[:min(limit, len(want))]) {
				t.Errorf("upcoming(%d) = %v, want %v", limit, got, want)
			}
		}
		next, ok := list.next()
		if ok != (len(want) > 0) || ok && next.URI != want[0] {
			t.Errorf("next = %s %t, want the head of %v", next.URI, ok, want)
		}
		expectSoundList(t, "reading", list)
	})
}

func TestProofMovesStayInsideTheList(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		list := build()
		order, cursor := playOrder(list), list.cursor
		if previous, ok := list.previous(); ok != (cursor > 0) || ok && previous.URI != order[cursor-1] {
			t.Errorf("before %s comes %s %t in %v", order[cursor], previous.URI, ok, order)
		}
		list.stepBack()
		switch {
		case cursor > 0 && list.cursor != cursor-1,
			cursor == 0 && list.wrap && list.cursor != len(order)-1,
			cursor == 0 && !list.wrap && list.cursor != 0:
			t.Errorf("a step back from %d led to %d", cursor, list.cursor)
		}
		expectSoundList(t, "stepping back", list)
		for _, track := range list.items {
			if !list.moveTo(track.QueueID) || list.current().URI != track.URI {
				t.Errorf("moving to %s landed on %s", track.URI, list.current().URI)
			}
			if !list.moveToURI(track.URI) || list.current().URI != track.URI {
				t.Errorf("moving to the address of %s landed on %s", track.URI, list.current().URI)
			}
		}
		before := list.cursor
		if list.moveTo("missing") || list.moveToURI("spotify:track:missing") || list.cursor != before {
			t.Error("an unknown track moved the cursor")
		}
		expectSoundList(t, "moving", list)
	})
}

func TestProofShuffleLosesNothing(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		for _, enabled := range []bool{true, false} {
			list := build()
			current, everything := list.current().URI, slices.Sorted(slices.Values(playOrder(list)))
			list.setShuffled(enabled)
			expectSoundList(t, "shuffling", list)
			if list.current().URI != current || list.shuffled != enabled {
				t.Errorf("shuffle=%t replaced %s with %s", enabled, current, list.current().URI)
			}
			if got := slices.Sorted(slices.Values(playOrder(list))); !slices.Equal(got, everything) {
				t.Errorf("shuffle=%t changed the tracks: %v", enabled, got)
			}
			if enabled && list.cursor != 0 {
				t.Errorf("shuffle hid %d tracks behind the current one", list.cursor)
			}
		}
	})
}

func TestProofRemovalTouchesOneTrack(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		for _, victim := range build().items {
			list := build()
			current := list.current().URI
			want := slices.DeleteFunc(playOrder(list), func(uri string) bool {
				return uri == victim.URI && uri != current
			})
			if removed := list.remove(victim.QueueID); removed != (victim.URI != current) {
				t.Errorf("removing %s reported %t while %s plays", victim.URI, removed, current)
			}
			expectSoundList(t, "removing", list)
			if got := playOrder(list); !slices.Equal(got, want) || list.current().URI != current {
				t.Errorf("removing %s left %v at %s, want %v at %s", victim.URI, got, list.current().URI, want, current)
			}
		}
	})
}

func TestProofPromisedTrackSurvivesShuffle(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		promised, ok := build().next()
		if !ok {
			return
		}
		list := build()
		current, everything := list.current().URI, slices.Sorted(slices.Values(playOrder(list)))
		list.setShuffled(true)
		list.playNext(promised.QueueID)
		expectSoundList(t, "pinning", list)
		if list.current().URI != current {
			t.Errorf("pinning replaced %s with %s", current, list.current().URI)
		}
		if got := slices.Sorted(slices.Values(playOrder(list))); !slices.Equal(got, everything) {
			t.Errorf("pinning changed the tracks: %v", got)
		}
		if next, _ := list.next(); len(list.items) > 1 && promised.URI != current && next.URI != promised.URI {
			t.Errorf("%s was promised, but %s is next", promised.URI, next.URI)
		}
	})
}

func TestProofAppendedTracksComeLater(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		list := build()
		before, played := playOrder(list), playOrder(list)[:list.cursor+1]
		added := append(makeTracks(len(list.items)+2), domain.Track{URI: "spotify:local:file"})
		ids := len(list.items)
		list.append(added, func() string { ids++; return fmt.Sprint(ids) })

		expectSoundList(t, "appending", list)
		after := playOrder(list)
		if len(after) != len(before)+2 {
			t.Errorf("appended %d tracks instead of 2", len(after)-len(before))
		}
		if !slices.Equal(after[:len(played)], played) {
			t.Errorf("new tracks changed what was already played: %v, was %v", after, played)
		}
		kept := slices.DeleteFunc(slices.Clone(after), func(uri string) bool { return !slices.Contains(before, uri) })
		if !slices.Equal(kept, before) {
			t.Errorf("new tracks reordered the old ones: %v, was %v", kept, before)
		}
	})
}

func TestProofSessionKeepsTheList(t *testing.T) {
	forEveryTrackList(t, func(t *testing.T, build func() *trackList) {
		list := build()
		restored, ok := restoreTrackList(*list.snapshot(), sequence())
		if !ok {
			t.Error("a sound list was refused")
			return
		}
		expectSoundList(t, "restoring", restored)
		if describeList(restored) != describeList(list) || !slices.Equal(playOrder(restored), playOrder(list)) {
			t.Errorf("restored %s", describeList(restored))
		}
	})
}

func FuzzRestoredListIsSoundOrRefused(f *testing.F) {
	f.Add([]byte{0, 1, 2}, 1, 3)
	f.Add([]byte{0, 0, 2}, 1, 3)
	f.Add([]byte{}, 0, 0)
	f.Add([]byte{0, 1}, -1, 2)
	f.Fuzz(func(t *testing.T, rawOrder []byte, cursor, size int) {
		if size < 0 || size > 64 || len(rawOrder) > 64 {
			return
		}
		order := make([]int, len(rawOrder))
		for i, value := range rawOrder {
			order[i] = int(int8(value))
		}
		saved := domain.SessionList{Tracks: makeTracks(size), Order: order, Cursor: cursor, Shuffled: true}
		if list, ok := restoreTrackList(saved, sequence()); ok {
			expectSoundList(t, "restoring", list)
			_ = list.current()
			_ = list.upcoming(upcomingLimit)
		}
	})
}
