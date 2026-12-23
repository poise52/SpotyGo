package playback

import (
	"testing"

	"spotygo/internal/domain"
)

func TestMissingNamesAreLoadedOnce(t *testing.T) {
	player, engine, catalog := newTestPlayer(t, true)
	push := func() {
		engine.update(false, func() {
			engine.state.Queue = []domain.Track{{ID: "n1", URI: "spotify:track:n1", QueueSource: domain.QueueSourceContext}}
		})
	}
	push()
	eventually(t, "metadata", func() bool { return player.State().Queue[0].Name == "Named n1" })
	push()
	catalog.mu.Lock()
	defer catalog.mu.Unlock()
	if catalog.metadata != 1 || player.State().Queue[0].QueueSource != domain.QueueSourceContext {
		t.Fatalf("unexpected metadata requests: %d", catalog.metadata)
	}
}

func TestPausedJamContextOfInactiveDeviceIsHidden(t *testing.T) {
	player, engine, _ := newTestPlayer(t, false)
	engine.update(false, func() { engine.state.IsJam = true; engine.state.Status = domain.StatusPaused })
	if player.State().IsJam {
		t.Fatal("remembered jam context must not look like a live jam")
	}
	engine.update(false, func() { engine.state.Status = domain.StatusPlaying })
	if !player.State().IsJam {
		t.Fatal("jam playing elsewhere must be visible")
	}
}
