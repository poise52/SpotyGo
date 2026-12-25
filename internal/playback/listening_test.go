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

const engineLag = 100 * time.Millisecond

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
	stepPhone
	stepPickPhone
	stepNearEnd
	stepFinish
	stepCount
)

var stepNames = [stepCount]string{"next", "prev", "enqueue", "dequeue", "clear", "shuffle", "repeat", "pick", "phone", "pick-phone", "near-end", "finish"}

func (s step) String() string { return stepNames[s] }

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

func planned(queue []domain.Track) []string {
	return uris(slices.DeleteFunc(slices.Clone(queue), func(track domain.Track) bool {
		return track.QueueSource == domain.QueueSourceAutoplay
	}))
}

func (l *listener) settle() {
	time.Sleep(4 * l.engine.lag)
	synctest.Wait()
}

func (l *listener) take(t *testing.T, action step) {
	l.done = append(l.done, action)
	before := l.player.State()
	wasPlaying := before.Status == domain.StatusPlaying

	switch action {
	case stepNext:
		l.check(l.player.Next(t.Context()))
		l.settle()
		l.expectAdvance(before)
	case stepFinish:
		if !wasPlaying {
			return
		}
		starts := l.engine.startCount()
		time.Sleep(time.Duration(before.DurationMs-before.PositionAt(time.Now().UnixMilli())) * time.Millisecond)
		synctest.Wait()
		if l.engine.startCount() == starts {
			l.expectSameQueue(before, l.player.State())
			l.engine.finishTrack()
		}
		l.settle()
		l.expectAdvance(before)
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
		l.expectListOrder()
	case stepPick:
		l.pick(t, before)
	case stepPhone:
		uri := fmt.Sprintf("spotify:track:p%d", l.queued)
		l.queued++
		l.engine.enqueue(uri)
		after := userTracks(l.player.State())
		if kept := slices.DeleteFunc(slices.Clone(after), func(queued string) bool { return queued == uri }); len(after) != len(kept)+1 || !slices.Equal(kept, userTracks(before)) {
			l.fail("the phone queued %s, but the queue is %v, was %v", uri, after, userTracks(before))
		}
	case stepPickPhone:
		for _, track := range slices.Backward(before.Queue) {
			if track.QueueSource == domain.QueueSourceUser && track.QueueID == "" {
				l.play(t, before, track)
				break
			}
		}
	case stepNearEnd:
		if !wasPlaying {
			return
		}
		left := time.Duration(before.DurationMs-before.PositionAt(time.Now().UnixMilli())) * time.Millisecond
		if left <= 8*l.engine.lag {
			return
		}
		time.Sleep(max(0, left-handoffLead+time.Second))
		synctest.Wait()
		l.settle()
		l.expectSameQueue(before, l.player.State())
	}
	l.settle()
	l.expectSoundState(before)
}

func (l *listener) dequeue(before domain.PlayerState) {
	position := slices.IndexFunc(before.Queue, func(track domain.Track) bool { return track.QueueID != "" })
	if position < 0 {
		return
	}
	victim := before.Queue[position]
	l.player.Dequeue(victim.QueueID)
	want := planned(before.Queue)
	if victim.URI != before.Track.URI {
		want = slices.Delete(want, position, position+1)
	}
	if after := planned(l.player.State().Queue); !slices.Equal(after, want) {
		l.fail("removing %s left %v, want %v", victim.URI, after, want)
	}
}

func (l *listener) pick(t *testing.T, before domain.PlayerState) {
	position := slices.IndexFunc(before.Queue, func(track domain.Track) bool { return track.QueueID != "" }) + 1
	if position == 0 || position >= len(before.Queue) {
		return
	}
	l.play(t, before, before.Queue[position])
}

func (l *listener) play(t *testing.T, before domain.PlayerState, picked domain.Track) {
	l.check(l.player.PlayQueued(t.Context(), picked))
	l.settle()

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
	rest := planned(before.Queue[1:])
	if got := planned(after.Queue); len(got) < len(rest) || !slices.Equal(got[:len(rest)], rest) {
		l.fail("after %s the queue is %v, want %v", promised.URI, got, rest)
	}
}

func (l *listener) expectSameQueue(before, after domain.PlayerState) {
	if got, want := planned(after.Queue), planned(before.Queue); !slices.Equal(got, want) {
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
		l.expectListOrder()
		return
	}
	l.player.mu.Lock()
	lastHeard := ""
	if l.player.list != nil && l.player.outsideList {
		lastHeard = l.player.list.current().URI
	}
	l.player.mu.Unlock()
	for _, uri := range planned(before.Queue) {
		if uri != after.Track.URI && uri != lastHeard && !slices.Contains(uris(after.Queue), uri) {
			l.fail("shuffle dropped %s from the queue: %v", uri, uris(after.Queue))
		}
	}
}

func (l *listener) expectListOrder() {
	l.player.mu.Lock()
	defer l.player.mu.Unlock()
	list, view := l.player.list, l.player.view
	if list == nil || list.shuffled {
		return
	}
	current := list.order[list.cursor]
	want := uris(list.items[current+1:])
	if view.Repeat == domain.RepeatContext {
		want = append(want, uris(list.items[:current+1])...)
	}
	got := uris(slices.DeleteFunc(slices.Clone(view.Queue), func(track domain.Track) bool {
		return track.QueueSource != domain.QueueSourceContext
	}))
	if !slices.Equal(got, want) {
		l.fail("after %s the list continues with %v, want %v", list.current().URI, got, want)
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

func listen(t *testing.T, lag time.Duration, steps []step, hurry int) string {
	t.Helper()
	failure := ""
	synctest.Test(t, func(t *testing.T) {
		engine := &fakeEngine{active: true, lag: lag, recommends: true, state: domain.PlayerState{DeviceName: "SpotyGo", Repeat: domain.RepeatOff}}
		player := NewPlayer(slog.New(slog.NewTextHandler(io.Discard, nil)), engine, &fakeCatalog{}, discardBus{}, &memorySessions{})
		defer player.Close()
		engine.update(false, func() {})

		l := &listener{player: player, engine: engine}
		l.check(player.PlayTracks(t.Context(), makeTracks(4), "spotify:track:t1", "spotify:artist:a"))
		l.settle()
		for _, action := range steps {
			l.take(t, action)
			if l.failure != "" {
				break
			}
		}
		if l.failure == "" && hurry > 0 {
			l.hurry(t, hurry)
		}
		failure = l.failure
	})
	return failure
}

func (l *listener) hurry(t *testing.T, presses int) {
	before := l.player.State()
	if before.Repeat == domain.RepeatContext && len(planned(before.Queue)) < presses {
		return
	}
	promised := append(planned(before.Queue), slices.Repeat([]string{autoplayPrefix}, presses)...)[presses-1]
	for range presses {
		l.check(l.player.Next(t.Context()))
	}
	l.settle()
	if got := l.player.State().Track.URI; !strings.HasPrefix(got, promised) {
		l.fail("%d quick presses of next led to %s, want %s", presses, got, promised)
	}
}

func forEveryListening(t *testing.T, depth int, check func(steps []step) string) {
	t.Helper()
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
				if failure := check(steps); failure != "" {
					t.Fatal(failure)
				}
			}
		})
	}
}

func TestQueuePromiseHoldsForEveryShortListening(t *testing.T) {
	depth := 4
	if testing.Short() {
		depth = 3
	}
	for _, lag := range []time.Duration{0, engineLag} {
		t.Run("answers after "+lag.String(), func(t *testing.T) {
			forEveryListening(t, depth, func(steps []step) string { return listen(t, lag, steps, 0) })
		})
	}
}

func TestQuickPressesSkipExactlyThatManyTracks(t *testing.T) {
	for _, presses := range []int{2, 3} {
		t.Run(fmt.Sprint(presses), func(t *testing.T) {
			forEveryListening(t, 3, func(steps []step) string { return listen(t, engineLag, steps, presses) })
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
		{stepNext, stepPhone, stepNearEnd, stepPhone, stepEnqueue, stepPick},
		{stepPhone, stepRepeat, stepNearEnd, stepPhone, stepEnqueue, stepShuffle, stepDequeue, stepDequeue},
		{stepShuffle, stepNearEnd, stepShuffle, stepNext, stepNext, stepRepeat, stepNearEnd, stepRepeat, stepFinish},
		{
			stepRepeat, stepDequeue, stepDequeue, stepEnqueue, stepRepeat, stepEnqueue, stepRepeat, stepFinish,
			stepNearEnd, stepDequeue, stepDequeue, stepEnqueue, stepEnqueue, stepPick,
		},
		append([]step{stepNext, stepNext, stepNext, stepEnqueue}, slices.Repeat([]step{stepNearEnd}, 30)...),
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
		for _, lag := range []time.Duration{0, engineLag} {
			if failure := listen(t, lag, steps, 0); failure != "" {
				t.Fatal(failure)
			}
		}
	})
}
