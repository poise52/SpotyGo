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

	retryDelay time.Duration
	retryAt    time.Time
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

func (s *station) stalled() bool { return s.retryDelay > 0 }

func (s *station) recovered() { s.retryDelay, s.retryAt = 0, time.Time{} }

func (s *station) postpone() {
	s.retryDelay = min(max(retryMin, 2*s.retryDelay), retryMax)
	s.retryAt = time.Now().Add(s.retryDelay)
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
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return p.advanceStation(ctx, newStation(domain.WaveURI, p.waveSeeds))
}

func (p *Player) PlayRadio(ctx context.Context, seed domain.Track) error {
	if !strings.HasPrefix(seed.URI, trackURIPrefix) {
		return domain.ErrInvalidURI
	}
	ctx, end, err := p.begin(ctx)
	if err != nil {
		return err
	}
	defer end()

	uri := domain.TrackStationPrefix + strings.TrimPrefix(seed.URI, trackURIPrefix)
	return p.advanceStation(ctx, newRadio(uri, p.similarSeeds(seed), seed))
}

func (p *Player) advanceStation(ctx context.Context, current *station) error {
	seed, err := current.nextSeed(ctx)
	if err != nil {
		return err
	}
	if handled, err := p.playRemotely(ctx, domain.PlaybackRequest{TrackURIs: []string{seed.URI}}); handled {
		return err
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
	current.recovered()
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
	if !p.active || p.launch != nil || !p.stationExhaustedLocked() || p.raw.Repeat == domain.RepeatTrack {
		return false
	}
	return p.station.stalled() || p.raw.DurationMs > 0 && p.raw.Status == domain.StatusPlaying
}

func (p *Player) noticeStationSoundLocked() {
	if p.station != nil && p.raw.Status == domain.StatusPlaying && p.remainingLocked() > stationLead+time.Second {
		p.station.recovered()
	}
}

func (p *Player) untilStationTurnLocked() time.Duration {
	wait := time.Until(p.station.retryAt)
	if p.raw.Status != domain.StatusPlaying {
		return wait
	}
	return max(wait, p.remainingLocked()-stationLead)
}

func (p *Player) continueStation() {
	ctx, end, err := p.begin(p.ctx)
	if err != nil {
		return
	}
	defer end()

	p.mu.Lock()
	if !p.canContinueStationLocked() {
		p.mu.Unlock()
		return
	}
	if p.untilStationTurnLocked() > time.Second {
		p.armHandoffLocked()
		p.mu.Unlock()
		return
	}
	current := p.station
	p.mu.Unlock()

	turnCtx, cancel := context.WithTimeout(ctx, stationDeadline)
	defer cancel()
	err = p.advanceStation(turnCtx, current)
	if err == nil || ctx.Err() != nil || errors.Is(err, domain.ErrNotAuthenticated) {
		return
	}
	p.log.Warn("continue station failed, will retry", "station", current.uri, "error", err)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.station == current {
		current.postpone()
		p.armHandoffLocked()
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
