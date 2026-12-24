package playback

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
)

func TestQueueStaysLocalUntilTrackEnds(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	ctx := context.Background()
	playAlbum(engine)

	tracks := makeTracks(3)
	for _, track := range tracks {
		must(t, player.Enqueue(ctx, track))
	}
	if calls := engine.took(); len(calls) != 0 {
		t.Fatalf("queue must stay in the app, got %v", calls)
	}

	queue := player.State().Queue
	want := []string{"spotify:track:t0", "spotify:track:t1", "spotify:track:t2", "spotify:track:c1", "spotify:track:c2"}
	if !slices.Equal(uris(queue), want) {
		t.Fatalf("unexpected order: %v", uris(queue))
	}

	player.Dequeue(queue[1].QueueID)
	nearEnd(engine)
	eventually(t, "handoff", func() bool { return len(player.State().Queue) > 0 && player.State().Queue[0].QueueID == "" })
	eventually(t, "queue command", func() bool { return slices.Contains(engine.took(), "queue spotify:track:t0") })

	want = []string{"spotify:track:t0", "spotify:track:t2", "spotify:track:c1", "spotify:track:c2"}
	if got := uris(player.State().Queue); !slices.Equal(got, want) {
		t.Fatalf("handed track must not be duplicated: %v", got)
	}

	must(t, engine.Next(ctx))
	if got := uris(player.State().Queue); !slices.Equal(got, want[1:]) {
		t.Fatalf("unexpected queue after advance: %v", got)
	}

	player.ClearQueue()
	if got := uris(player.State().Queue); !slices.Equal(got, want[2:]) {
		t.Fatalf("clear must keep the context: %v", got)
	}
	if player.State().ContextURI != "spotify:album:a" {
		t.Fatalf("context is lost: %s", player.State().ContextURI)
	}
}

func TestNextTrackIsHandedOverInTimeToDownload(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	must(t, player.PlayTracks(context.Background(), makeTracks(3), "", "spotify:artist:a"))
	engine.took()

	moveTo(engine, 175_000)
	time.Sleep(50 * time.Millisecond)
	if calls := engine.took(); len(calls) != 0 {
		t.Fatalf("handed over too early: %v", calls)
	}

	moveTo(engine, 181_000)
	eventually(t, "handoff", func() bool { return slices.Contains(engine.took(), "queue spotify:track:t1") })
}

func TestFailedHandoffReturnsTrackToQueue(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	playAlbum(engine)
	engine.queueErr = errors.New("offline")
	must(t, player.Enqueue(context.Background(), makeTracks(1)[0]))

	if err := player.Next(context.Background()); err == nil {
		t.Fatal("expected handoff error")
	}
	if queue := player.State().Queue; len(queue) != 3 || queue[0].QueueID == "" {
		t.Fatalf("track must return to the queue: %+v", queue)
	}
}

func TestRepeatedTrackIsNotFollowedByTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		player, engine, _ := newTestPlayer(t, true)
		must(t, player.PlayTracks(t.Context(), makeTracks(4), "spotify:track:t1", "spotify:artist:a"))
		must(t, player.SetRepeat(t.Context(), domain.RepeatTrack))
		engine.took()

		nearEnd(engine)
		time.Sleep(handoffLead)
		synctest.Wait()
		if calls := engine.took(); len(calls) != 0 {
			t.Fatalf("a repeated track was followed by %v", calls)
		}
		player.Close()
	})
}
