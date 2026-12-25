package playback

import (
	"math/rand/v2"
	"slices"
	"strings"

	"spotygo/internal/domain"
)

const trackURIPrefix = "spotify:track:"

type trackList struct {
	source   string
	items    []domain.Track
	order    []int
	cursor   int
	shuffled bool
	wrap     bool
	trimmed  bool
	known    map[string]struct{}

	nextOffset int
}

func newTrackList(source string, tracks []domain.Track, startURI string, shuffled, wrap bool, nextID func() string) (*trackList, error) {
	list := &trackList{source: source, wrap: wrap, known: make(map[string]struct{}, len(tracks))}
	list.append(tracks, nextID)
	if len(list.items) == 0 {
		return nil, domain.ErrInvalidURI
	}

	switch {
	case startURI != "":
		start := slices.IndexFunc(list.items, func(track domain.Track) bool { return track.URI == startURI })
		if start < 0 {
			return nil, domain.ErrInvalidURI
		}
		list.cursor = start
	case shuffled:
		list.cursor = rand.IntN(len(list.items))
	}
	if shuffled {
		list.setShuffled(true)
	}
	return list, nil
}

func restoreTrackList(saved domain.SessionList, nextID func() string) (*trackList, bool) {
	order := slices.Sorted(slices.Values(saved.Order))
	complete := len(order) == len(saved.Tracks) && saved.Cursor >= 0 && saved.Cursor < len(order)
	for i, index := range order {
		complete = complete && i == index
	}
	if !complete {
		return nil, false
	}

	list := &trackList{
		source:     saved.Source,
		items:      saved.Tracks,
		order:      saved.Order,
		cursor:     saved.Cursor,
		shuffled:   saved.Shuffled,
		wrap:       saved.Wrap,
		known:      make(map[string]struct{}, len(saved.Tracks)),
		nextOffset: saved.NextOffset,
	}
	for i := range list.items {
		list.items[i].QueueID = nextID()
		list.items[i].QueueSource = domain.QueueSourceContext
		list.known[list.items[i].URI] = struct{}{}
	}
	return list, true
}

func (l *trackList) snapshot() *domain.SessionList {
	return &domain.SessionList{
		Source:     l.source,
		Tracks:     slices.Clone(l.items),
		Order:      slices.Clone(l.order),
		Cursor:     l.cursor,
		NextOffset: l.nextOffset,
		Shuffled:   l.shuffled,
		Wrap:       l.wrap,
	}
}

func (l *trackList) continues(tracks []domain.Track) bool {
	if l.trimmed || len(tracks) > len(l.items) {
		return false
	}
	return slices.EqualFunc(tracks, l.items[:len(tracks)], func(a, b domain.Track) bool { return a.URI == b.URI })
}

func (l *trackList) current() domain.Track {
	return l.items[l.order[l.cursor]]
}

func (l *trackList) next() (domain.Track, bool) {
	upcoming := l.upcoming(1)
	if len(upcoming) == 0 {
		return domain.Track{}, false
	}
	return upcoming[0], true
}

func (l *trackList) previous() (domain.Track, bool) {
	if l.cursor == 0 {
		return domain.Track{}, false
	}
	return l.items[l.order[l.cursor-1]], true
}

func (l *trackList) stepBack() {
	switch {
	case l.cursor > 0:
		l.cursor--
	case l.wrap:
		l.cursor = len(l.order) - 1
	}
}

func (l *trackList) moveTo(queueID string) bool {
	return l.moveWhere(func(track domain.Track) bool { return track.QueueID == queueID })
}

func (l *trackList) moveToURI(uri string) bool {
	return l.moveWhere(func(track domain.Track) bool { return track.URI == uri })
}

func (l *trackList) moveWhere(matches func(domain.Track) bool) bool {
	position := slices.IndexFunc(l.order, func(index int) bool { return matches(l.items[index]) })
	if position < 0 {
		return false
	}
	l.cursor = position
	return true
}

func (l *trackList) upcoming(limit int) []domain.Track {
	return l.following(l.cursor, limit)
}

func (l *trackList) following(position, limit int) []domain.Track {
	count := len(l.order) - position - 1
	if l.wrap {
		count = len(l.order)
	}
	tracks := make([]domain.Track, min(limit, count))
	for i := range tracks {
		tracks[i] = l.items[l.order[(position+1+i)%len(l.order)]]
	}
	return tracks
}

func (l *trackList) positionOf(queueID string) int {
	return slices.IndexFunc(l.order, func(index int) bool { return l.items[index].QueueID == queueID })
}

func (l *trackList) playNext(queueID string) {
	position := l.positionOf(queueID)
	if position <= l.cursor {
		return
	}
	index := l.order[position]
	l.order = slices.Insert(slices.Delete(l.order, position, position+1), l.cursor+1, index)
}

func (l *trackList) setShuffled(enabled bool) {
	currentIndex := l.order[l.cursor]
	l.shuffled = enabled
	slices.Sort(l.order)
	if !enabled {
		l.cursor = slices.Index(l.order, currentIndex)
		return
	}

	position := slices.Index(l.order, currentIndex)
	l.order[0], l.order[position] = l.order[position], l.order[0]
	rest := l.order[1:]
	rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	l.cursor = 0
}

func (l *trackList) append(tracks []domain.Track, nextID func() string) {
	for _, track := range tracks {
		if !strings.HasPrefix(track.URI, trackURIPrefix) {
			continue
		}
		if _, exists := l.known[track.URI]; exists {
			continue
		}
		l.known[track.URI] = struct{}{}
		track.QueueID = nextID()
		track.QueueSource = domain.QueueSourceContext
		l.items = append(l.items, track)

		position := len(l.order)
		if l.shuffled {
			position = l.cursor + 1 + rand.IntN(len(l.order)-l.cursor)
		}
		l.order = slices.Insert(l.order, position, len(l.items)-1)
	}
}

func (l *trackList) remove(queueID string) bool {
	position := l.positionOf(queueID)
	if position < 0 || position == l.cursor {
		return false
	}

	l.trimmed = true
	removed := l.order[position]
	l.items = slices.Delete(l.items, removed, removed+1)
	l.order = slices.Delete(l.order, position, position+1)
	for i, index := range l.order {
		if index > removed {
			l.order[i]--
		}
	}
	if position < l.cursor {
		l.cursor--
	}
	return true
}
