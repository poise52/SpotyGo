package playback

import (
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
)

type step byte

const (
	stepNext step = iota
	stepPrev
	stepEnqueue
	stepDequeue
	stepClear
	stepShuffle
	stepRepeat
	stepPick
	stepNearEnd
	stepFinish
	stepCount
)

var stepNames = [stepCount]string{"next", "prev", "enqueue", "dequeue", "clear", "shuffle", "repeat", "pick", "near-end", "finish"}

func (s step) String() string { return stepNames[s] }

func (f *fakeEngine) finishTrack() {
	f.mu.Lock()
	if len(f.state.Queue) == 0 {
		f.mu.Unlock()
		f.update(false, func() { f.state.Status = domain.StatusPaused })
		return
	}
	head := f.state.Queue[0]
	f.state.Queue = slices.Clone(f.state.Queue[1:])
	f.mu.Unlock()
	f.start(head.URI)
}

type listener struct {
	player  *Player
	engine  *fakeEngine
	done    []step
	queued  int
	failure string
}

func (l *listener) fail(format string, args ...any) {
	if l.failure == "" {
		l.failure = fmt.Sprintf("%v: ", l.done) + fmt.Sprintf(format, args...)
	}
}

func (l *listener) check(err error) {
	if err != nil {
		l.fail("unexpected error: %v", err)
	}
}

func userTracks(state domain.PlayerState) []string {
	var queued []string
	for _, track := range state.Queue {
		if track.QueueSource == domain.QueueSourceUser {
			queued = append(queued, track.URI)
		}
	}
	return queued
}

func (l *listener) take(t *testing.T, action step) {
	l.done = append(l.done, action)
	before := l.player.State()
	wasPlaying := before.Status == domain.StatusPlaying

	switch action {
	case stepNext:
		l.check(l.player.Next(t.Context()))
		synctest.Wait()
		l.expectAdvance(before)
	case stepFinish:
		if !wasPlaying {
			return
		}
		time.Sleep(time.Duration(before.DurationMs-before.PositionAt(time.Now().UnixMilli())) * time.Millisecond)
		synctest.Wait()
		promised := l.player.State()
		l.engine.finishTrack()
		synctest.Wait()
		l.expectSameQueue(before, promised)
		l.expectAdvance(promised)
	case stepPrev:
		l.check(l.player.Prev(t.Context()))
	case stepEnqueue:
		uri := fmt.Sprintf("spotify:track:q%d", l.queued)
		l.queued++
		l.check(l.player.Enqueue(t.Context(), domain.Track{URI: uri, Name: uri}))
		if got, want := userTracks(l.player.State()), append(userTracks(before), uri); !slices.Equal(got, want) {
			l.fail("queued tracks are %v, want %v", got, want)
		}
	case stepDequeue:
		l.dequeue(before)
	case stepClear:
		l.player.ClearQueue()
		for _, track := range l.player.State().Queue {
			if track.QueueSource == domain.QueueSourceUser && track.QueueID != "" {
				l.fail("%s survived clearing", track.URI)
			}
		}
	case stepShuffle:
		l.check(l.player.SetShuffle(t.Context(), !before.Shuffle))
		l.expectSameTracks(before)
	case stepRepeat:
		mode := domain.RepeatContext
		if before.Repeat == domain.RepeatContext {
			mode = domain.RepeatOff
		}
		l.check(l.player.SetRepeat(t.Context(), mode))
	case stepPick:
		l.pick(t, before)
	case stepNearEnd:
		if !wasPlaying {
			return
		}
		left := time.Duration(before.DurationMs-before.PositionAt(time.Now().UnixMilli())) * time.Millisecond
		time.Sleep(max(0, left-handoffLead+time.Second))
		synctest.Wait()
		l.expectSameQueue(before, l.player.State())
	}
	synctest.Wait()
	l.expectSoundState(before)
}

func (l *listener) dequeue(before domain.PlayerState) {
	position := slices.IndexFunc(before.Queue, func(track domain.Track) bool { return track.QueueID != "" })
	if position < 0 {
		return
	}
	victim := before.Queue[position]
	l.player.Dequeue(victim.QueueID)
	want := uris(before.Queue)
	if victim.URI != before.Track.URI {
		want = slices.Delete(want, position, position+1)
	}
	if after := uris(l.player.State().Queue); !slices.Equal(after, want) {
		l.fail("removing %s left %v, want %v", victim.URI, after, want)
	}
}

func (l *listener) pick(t *testing.T, before domain.PlayerState) {
	position := slices.IndexFunc(before.Queue, func(track domain.Track) bool { return track.QueueID != "" }) + 1
	if position == 0 || position >= len(before.Queue) {
		return
	}
	picked := before.Queue[position]
	l.check(l.player.PlayQueued(t.Context(), picked))
	synctest.Wait()

	after := l.player.State()
	if after.Track.URI != picked.URI {
		l.fail("picked %s, but %s plays", picked.URI, after.Track.URI)
	}
	want := userTracks(before)
	if picked.QueueSource == domain.QueueSourceUser {
		want = slices.DeleteFunc(want, func(uri string) bool { return uri == picked.URI })
	}
	if got := userTracks(after); !slices.Equal(got, want) {
		l.fail("picking %s left the user queue %v, want %v", picked.URI, got, want)
	}
}

func (l *listener) expectAdvance(before domain.PlayerState) {
	after := l.player.State()
	if len(before.Queue) == 0 {
		if after.Track.URI != before.Track.URI {
			l.fail("%s started from an empty queue", after.Track.URI)
		}
		return
	}
	promised := before.Queue[0]
	if after.Track.URI != promised.URI {
		l.fail("the queue promised %s, but %s plays", promised.URI, after.Track.URI)
		return
	}
	rest := uris(before.Queue[1:])
	if got := uris(after.Queue); len(got) < len(rest) || !slices.Equal(got[:len(rest)], rest) {
		l.fail("after %s the queue is %v, want %v", promised.URI, got, rest)
	}
}

func (l *listener) expectSameQueue(before, after domain.PlayerState) {
	if got, want := uris(after.Queue), uris(before.Queue); !slices.Equal(got, want) {
		l.fail("the queue changed by itself: %v, was %v", got, want)
	}
}

func (l *listener) expectSameTracks(before domain.PlayerState) {
	after := l.player.State()
	if after.Track.URI != before.Track.URI {
		l.fail("shuffle replaced %s with %s", before.Track.URI, after.Track.URI)
	}
	if got, want := userTracks(after), userTracks(before); !slices.Equal(got, want) {
		l.fail("shuffle changed the user queue: %v, was %v", got, want)
	}
	if !after.Shuffle {
		return
	}
	l.player.mu.Lock()
	lastHeard := ""
	if l.player.list != nil && l.player.outsideList {
		lastHeard = l.player.list.current().URI
	}
	l.player.mu.Unlock()
	for _, track := range before.Queue {
		if track.URI != after.Track.URI && track.URI != lastHeard && !slices.Contains(uris(after.Queue), track.URI) {
			l.fail("shuffle dropped %s from the queue: %v", track.URI, uris(after.Queue))
		}
	}
}

func (l *listener) expectSoundState(before domain.PlayerState) {
	state := l.player.State()
	if state.Track == nil {
		l.fail("nothing is loaded")
		return
	}
	if state.Revision < before.Revision {
		l.fail("revision went back from %d to %d", before.Revision, state.Revision)
	}
	seen := make(map[string]struct{}, len(state.Queue))
	for _, track := range state.Queue {
		if _, twice := seen[track.URI]; twice {
			l.fail("%s is queued twice: %v", track.URI, uris(state.Queue))
		}
		seen[track.URI] = struct{}{}
	}
	l.player.mu.Lock()
	ownList := l.player.list != nil
	l.player.mu.Unlock()
	for _, call := range l.engine.took() {
		if ownList && strings.HasPrefix(call, "repeat context") {
			l.fail("list repeat leaked to the engine")
		}
	}
}

func listen(t *testing.T, steps []step) string {
	t.Helper()
	failure := ""
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{active: true, state: domain.PlayerState{DeviceName: "SpotyGo", Repeat: domain.RepeatOff}}
		player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, &fakeCatalog{}, discardBus{}, &memorySessions{})
		defer player.Close()
		engine.update(false, func() {})

		l := &listener{player: player, engine: engine}
		l.check(player.PlayTracks(t.Context(), makeTracks(4), "spotify:track:t1", "spotify:artist:a"))
		synctest.Wait()
		for _, action := range steps {
			l.take(t, action)
			if l.failure != "" {
				break
			}
		}
		failure = l.failure
	})
	return failure
}

func TestQueuePromiseHoldsForEveryShortListening(t *testing.T) {
	depth := 5
	if testing.Short() {
		depth = 4
	}
	for first := range stepCount {
		t.Run(first.String(), func(t *testing.T) {
			t.Parallel()
			steps := make([]step, depth)
			steps[0] = first
			total := 1
			for range depth - 1 {
				total *= int(stepCount)
			}
			for number := range total {
				rest := number
				for position := 1; position < depth; position++ {
					steps[position] = step(rest % int(stepCount))
					rest /= int(stepCount)
				}
				if failure := listen(t, steps); failure != "" {
					t.Fatal(failure)
				}
			}
		})
	}
}

func FuzzQueuePromiseHoldsForLongListening(f *testing.F) {
	for _, steps := range [][]step{
		{stepNearEnd, stepShuffle, stepFinish, stepFinish},
		{stepEnqueue, stepEnqueue, stepNearEnd, stepClear, stepFinish, stepPrev},
		{stepRepeat, stepNext, stepNext, stepNearEnd, stepRepeat, stepFinish},
		{stepRepeat, stepEnqueue, stepFinish, stepNearEnd, stepDequeue, stepDequeue, stepDequeue},
		{stepFinish, stepFinish, stepEnqueue, stepFinish, stepNearEnd, stepShuffle, stepShuffle, stepDequeue, stepShuffle},
		{stepRepeat, stepDequeue, stepDequeue, stepEnqueue, stepFinish, stepDequeue, stepDequeue},
		{
			stepRepeat, stepDequeue, stepDequeue, stepEnqueue, stepRepeat, stepEnqueue, stepRepeat, stepFinish,
			stepNearEnd, stepDequeue, stepDequeue, stepEnqueue, stepEnqueue, stepPick,
		},
	} {
		raw := make([]byte, len(steps))
		for i, action := range steps {
			raw[i] = byte(action)
		}
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		steps := make([]step, 0, min(len(raw), 40))
		for _, value := range raw[:min(len(raw), 40)] {
			steps = append(steps, step(value%byte(stepCount)))
		}
		if failure := listen(t, steps); failure != "" {
			t.Fatal(failure)
		}
	})
}
