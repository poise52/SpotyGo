package soloist

import (
	"math"
	"testing"
)

func engineDecibels(percent int) float64 {
	return 60 * math.Log10(float64(percent)/100)
}

func TestVolumeScaleIsAudibleFromTheFirstStep(t *testing.T) {
	scale := newVolumeScale()
	if got := scale.toEngine(0); got != 0 {
		t.Fatalf("mute became %d", got)
	}
	if got := scale.toEngine(100); got != 100 {
		t.Fatalf("full volume became %d", got)
	}
	previous := silentPercent
	for volume := 1; volume <= 100; volume++ {
		percent := scale.toEngine(volume)
		if percent <= silentPercent || percent < previous {
			t.Fatalf("volume %d became %d after %d", volume, percent, previous)
		}
		previous = percent
	}
	for volume, quietest := range map[int]float64{10: -36, 20: -27, 50: -13} {
		if got := engineDecibels(scale.toEngine(volume)); got < quietest {
			t.Errorf("volume %d plays at %.1f dB, want at least %.0f", volume, got, quietest)
		}
	}
}

func TestVolumeScaleKeepsTheChosenPosition(t *testing.T) {
	scale := newVolumeScale()
	for volume := range 101 {
		if got := scale.fromEngine(scale.toEngine(volume)); got != volume {
			t.Errorf("volume %d came back as %d", volume, got)
		}
		if got := newVolumeScale().fromEngine(scale.toEngine(volume)); got < volume-1 || got > volume+1 {
			t.Errorf("volume %d was restored as %d", volume, got)
		}
	}
}

func TestVolumeScaleReadsSilentPercents(t *testing.T) {
	scale := newVolumeScale()
	for percent := range silentPercent + 1 {
		if got := scale.fromEngine(percent); got != 0 {
			t.Errorf("silent %d%% is shown as %d", percent, got)
		}
	}
	if got := scale.fromEngine(silentPercent + 1); got != 1 {
		t.Errorf("the first audible percent is shown as %d", got)
	}
}
