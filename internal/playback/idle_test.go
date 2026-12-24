package playback

import (
	"context"
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func goIdle(engine *fakeEngine) {
	engine.update(false, func() { engine.state.Status = domain.StatusPaused })
	engine.update(false, func() { engine.active = false })
}

func TestListSurvivesIdleDevice(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	tracks := makeTracks(4)
	must(t, player.PlayTracks(context.Background(), tracks, tracks[1].URI, "spotify:collection"))
	want := queueURIs(player)

	goIdle(engine)
	if got := queueURIs(player); !slices.Equal(got, want) {
		t.Fatalf("idle device lost the list: %v, want %v", got, want)
	}

	engine.update(false, func() { engine.active = true })
	engine.update(false, func() { engine.state.Status = domain.StatusPlaying })
	engine.took()
	nearEnd(engine)
	eventually(t, "the next track of the list", func() bool {
		return slices.Contains(engine.took(), "queue "+tracks[2].URI)
	})
}

func TestStationSurvivesIdleDevice(t *testing.T) {
	player, engine, _ := newTestPlayer(t, true)
	must(t, player.PlayRadio(context.Background(), domain.Track{ID: "seed", URI: "spotify:track:seed", Name: "Seed"}))
	want := player.State().ContextURI

	goIdle(engine)
	if got := player.State().ContextURI; want == "" || got != want {
		t.Fatalf("idle device lost the station: %q, want %q", got, want)
	}
}

func TestListYieldsToAnotherDevice(t *testing.T) {
	cases := map[string]func(t *testing.T, player *Player, engine *fakeEngine){
		"taken over while playing": func(_ *testing.T, _ *Player, engine *fakeEngine) {
			engine.update(false, func() { engine.active = false })
		},
		"another track after idling": func(_ *testing.T, _ *Player, engine *fakeEngine) {
			goIdle(engine)
			engine.start("spotify:track:phone")
		},
		"transferred on pause": func(t *testing.T, player *Player, engine *fakeEngine) {
			engine.update(false, func() { engine.state.Status = domain.StatusPaused })
			must(t, player.Transfer(context.Background(), "phone"))
			engine.update(false, func() { engine.active = false })
		},
	}
	for name, leave := range cases {
		t.Run(name, func(t *testing.T) {
			player, engine, _ := newTestPlayer(t, true)
			must(t, player.PlayTracks(context.Background(), makeTracks(4), "", "spotify:collection"))
			leave(t, player, engine)
			if state := player.State(); len(state.Queue) != 0 || state.ContextURI == "spotify:collection" {
				t.Fatalf("stale list kept: context %q, queue %v", state.ContextURI, queueURIs(player))
			}
		})
	}
}
