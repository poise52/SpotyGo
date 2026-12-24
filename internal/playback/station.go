package playback

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const (
	waveSeedLimit   = 50
	stationLead     = 300 * time.Millisecond
	stationDeadline = 15 * time.Second
)

type seedSource func(ctx context.Context) ([]domain.Track, error)

type station struct {
	uri    string
	load   seedSource
	origin *domain.Track
	seeds  []domain.Track
	used   map[string]struct{}
}

func newStation(uri string, load seedSource) *station {
	return &station{uri: uri, load: load, used: make(map[string]struct{})}
}

func newRadio(uri string, load seedSource, origin domain.Track) *station {
	radio := newStation(uri, load)
	radio.origin = &origin
	radio.seeds = []domain.Track{origin}
	return radio
}

func (s *station) nextSeed(ctx context.Context) (domain.Track, error) {
	if seed, ok := s.takeSeed(); ok {
		return seed, nil
	}
	seeds, err := s.load(ctx)
	if err != nil {
		return domain.Track{}, err
	}
	s.seeds = seeds
	if seed, ok := s.takeSeed(); ok {
		return seed, nil
	}
	clear(s.used)
	s.seeds = seeds
	if seed, ok := s.takeSeed(); ok {
		return seed, nil
	}
	return domain.Track{}, domain.ErrTrackUnavailable
}

func (s *station) takeSeed() (domain.Track, bool) {
	for len(s.seeds) > 0 {
		seed := s.seeds[0]
		s.seeds = s.seeds[1:]
		if _, used := s.used[seed.URI]; used || !strings.HasPrefix(seed.URI, trackURIPrefix) {
			continue
		}
		s.used[seed.URI] = struct{}{}
		return seed, true
	}
	return domain.Track{}, false
}

func (p *Player) PlayWave(ctx context.Context) error {
	p.operations.Lock()
	defer p.operations.Unlock()
	return p.advanceStation(ctx, newStation(domain.WaveURI, p.waveSeeds))
}

func (p *Player) PlayRadio(ctx context.Context, seed domain.Track) error {
	if !strings.HasPrefix(seed.URI, trackURIPrefix) {
		return domain.ErrInvalidURI
	}
	p.operations.Lock()
	defer p.operations.Unlock()

	uri := domain.TrackStationPrefix + strings.TrimPrefix(seed.URI, trackURIPrefix)
	return p.advanceStation(ctx, newRadio(uri, p.similarSeeds(seed), seed))
}

func (p *Player) advanceStation(ctx context.Context, current *station) error {
	seed, err := current.nextSeed(ctx)
	if err != nil {
		return err
	}
	if remote := p.remoteDevice(); remote != "" {
		return p.catalog.StartPlayback(ctx, domain.PlaybackRequest{TrackURIs: []string{seed.URI}, DeviceID: remote})
	}
	err = p.playNative(ctx, func() error {
		if p.State().IsJam {
			if err := p.leaveJamContext(ctx, seed.Album.URI); err != nil {
				return err
			}
		}
		if p.State().Repeat != domain.RepeatOff {
			if err := p.engine.SetRepeat(ctx, domain.RepeatOff); err != nil {
				return err
			}
		}
		return p.engine.Play(ctx, seed.URI, "")
	})
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enterStationLocked(current)
	return nil
}

func (p *Player) enterStationLocked(current *station) {
	p.station = current
	p.sourceStarted = time.Now()
	p.publishLocked()
	p.armHandoffLocked()
}

func (p *Player) stationExhaustedLocked() bool {
	return p.station != nil && p.list == nil && p.handoff == nil && !p.raw.IsJam &&
		len(p.queue) == 0 && len(p.raw.Queue) == 0
}

func (p *Player) canContinueStationLocked() bool {
	return p.active && p.launch == nil && p.stationExhaustedLocked() && p.raw.DurationMs > 0 &&
		p.raw.Status == domain.StatusPlaying && p.raw.Repeat != domain.RepeatTrack
}

func (p *Player) continueStation() {
	p.operations.Lock()
	defer p.operations.Unlock()

	p.mu.Lock()
	if p.ctx.Err() != nil || !p.canContinueStationLocked() {
		p.mu.Unlock()
		return
	}
	if p.remainingLocked() > stationLead+time.Second {
		p.armHandoffLocked()
		p.mu.Unlock()
		return
	}
	current := p.station
	p.mu.Unlock()

	ctx, cancel := context.WithTimeout(p.ctx, stationDeadline)
	defer cancel()
	if err := p.advanceStation(ctx, current); err != nil {
		p.log.Warn("continue station failed", "station", current.uri, "error", err)
	}
}

func (p *Player) waveSeeds(ctx context.Context) ([]domain.Track, error) {
	top, topErr := p.catalog.GetTopTracks(ctx, waveSeedLimit)
	recent, recentErr := p.catalog.GetRecentlyPlayed(ctx, waveSeedLimit)
	seeds := append(top, recent...)
	if len(seeds) == 0 {
		liked, likedErr := p.catalog.GetContextTracks(ctx, likedTracksURI, 0, waveSeedLimit)
		if likedErr != nil {
			return nil, errors.Join(topErr, recentErr, likedErr)
		}
		seeds = liked.Items
	}
	rand.Shuffle(len(seeds), func(i, j int) { seeds[i], seeds[j] = seeds[j], seeds[i] })
	return seeds, nil
}

func (p *Player) similarSeeds(seed domain.Track) seedSource {
	return func(ctx context.Context) ([]domain.Track, error) {
		if len(seed.Artists) == 0 {
			return p.waveSeeds(ctx)
		}
		page, err := p.catalog.GetArtistTracks(ctx, seed.Artists[0].URI, 0, waveSeedLimit)
		if err != nil {
			return nil, err
		}
		return page.Items, nil
	}
}
