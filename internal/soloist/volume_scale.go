package soloist

import (
	"math"
	"sync"

	"spotygo/internal/domain"
)

const (
	silentPercent  = 10
	loudnessTaper  = 0.75
	audiblePercent = 100 - silentPercent
)

type volumeScale struct {
	mu     sync.Mutex
	chosen map[int]int
}

func newVolumeScale() *volumeScale {
	return &volumeScale{chosen: make(map[int]int)}
}

func (s *volumeScale) toEngine(volume int) int {
	volume = domain.ClampVolume(volume)
	if volume == 0 {
		return 0
	}
	percent := silentPercent + int(math.Round(audiblePercent*math.Pow(float64(volume)/100, loudnessTaper)))
	s.mu.Lock()
	s.chosen[percent] = volume
	s.mu.Unlock()
	return percent
}

func (s *volumeScale) fromEngine(percent int) int {
	if percent <= silentPercent {
		return 0
	}
	s.mu.Lock()
	volume, ok := s.chosen[percent]
	s.mu.Unlock()
	if ok {
		return volume
	}
	share := float64(domain.ClampVolume(percent)-silentPercent) / audiblePercent
	return max(1, int(math.Round(100*math.Pow(share, 1/loudnessTaper))))
}
