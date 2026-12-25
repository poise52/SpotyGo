package playback

import (
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func TestPickingATrackQueuedFromThePhonePlaysIt(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	playAlbum(engine)
	engine.enqueue("spotify:track:n1", "spotify:track:n2", "spotify:track:n3")

	must(t, player.PlayQueued(t.Context(), player.State().Queue[2]))
	if got := player.State().Track.URI; got != "spotify:track:n3" {
		t.Fatalf("picked the third track, but %s plays", got)
	}
	want := []string{"spotify:track:n1", "spotify:track:n2", "spotify:track:c1", "spotify:track:c2"}
	if got := queueURIs(player); !slices.Equal(got, want) {
		t.Fatalf("the tracks before the picked one are gone: %v, want %v", got, want)
	}
}

func TestPickingAnOwnTrackBehindThePhoneQueue(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	playAlbum(engine)
	engine.enqueue("spotify:track:n1")
	must(t, player.Enqueue(t.Context(), domain.Track{URI: "spotify:track:mine", Name: "Mine"}))

	must(t, player.PlayQueued(t.Context(), player.State().Queue[1]))
	if got := player.State().Track.URI; got != "spotify:track:mine" {
		t.Fatalf("picked the own track, but %s plays", got)
	}
	if got, want := queueURIs(player), []string{"spotify:track:n1", "spotify:track:c1", "spotify:track:c2"}; !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
}

func TestThePhoneQueueComesBeforeTheList(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(3)
	must(t, player.PlayTracks(t.Context(), tracks, "", "spotify:artist:a"))
	engine.enqueue("spotify:track:n1")

	for _, want := range []string{"spotify:track:n1", tracks[1].URI, tracks[2].URI} {
		must(t, player.Next(t.Context()))
		if got := player.State().Track.URI; got != want {
			t.Fatalf("next played %s, want %s", got, want)
		}
	}
}

func TestQueueStaysHiddenWhileThePhonePlays(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	playAlbum(engine)
	must(t, player.Enqueue(t.Context(), domain.Track{URI: "spotify:track:mine", Name: "Mine"}))
	must(t, player.Transfer(t.Context(), "phone"))
	engine.update(false, func() { engine.active = false })

	if got, want := queueURIs(player), []string{"spotify:track:c1", "spotify:track:c2"}; !slices.Equal(got, want) {
		t.Fatalf("the phone plays %v, but the queue shows %v", want, got)
	}
	must(t, player.Enqueue(t.Context(), domain.Track{URI: "spotify:track:late", Name: "Late"}))
	if !slices.Equal(catalog.queued, []string{"spotify:track:late"}) {
		t.Fatalf("a new track must go to the phone: %v", catalog.queued)
	}

	engine.update(false, func() { engine.active = true })
	if got := queueURIs(player); got[0] != "spotify:track:mine" {
		t.Fatalf("the queue did not come back: %v", got)
	}
}
