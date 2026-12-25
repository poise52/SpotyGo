package playback

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"spotygo/internal/domain"
)

const (
	handoffLead       = 20 * time.Second
	handoffTimeout    = 1500 * time.Millisecond
	activationTimeout = 3 * time.Second
	commandTimeout    = 2 * time.Second
	contextGrace      = 2 * time.Second
	restartThreshold  = 3 * time.Second
	upcomingLimit     = 50
	historyLimit      = 30
	metadataBatch     = 50
	metadataWindow    = 100
	metadataRetry     = 30 * time.Second
	metadataCacheSize = 500
	replaceLead       = 300 * time.Millisecond
	retryMin          = 2 * time.Second
	retryMax          = time.Minute
)

type Catalog interface {
	GetTracks(ctx context.Context, trackIDs []string) ([]domain.Track, error)
	GetContextTracks(ctx context.Context, contextURI string, offset, limit int) (domain.TrackPage, error)
	GetTopTracks(ctx context.Context, limit int) ([]domain.Track, error)
	GetRecentlyPlayed(ctx context.Context, limit int) ([]domain.Track, error)
	GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (domain.TrackPage, error)
	GetConnectDevices(ctx context.Context) ([]domain.ConnectDevice, error)
	TransferPlayback(ctx context.Context, deviceID string) error
	StartPlayback(ctx context.Context, request domain.PlaybackRequest) error
	QueueTrack(ctx context.Context, trackURI string) error
	SkipNext(ctx context.Context) error
	SkipPrev(ctx context.Context) error
	SetVolume(ctx context.Context, volume int) error
	SetShuffle(ctx context.Context, enabled bool) error
	SetRepeat(ctx context.Context, mode domain.RepeatMode) error
}

type handoff struct {
	track    domain.Track
	place    int
	fromList bool
	recalled bool
}

type Player struct {
	log      *slog.Logger
	engine   domain.PlayerEngine
	catalog  Catalog
	bus      domain.EventBus
	sessions SessionStore
	ctx      context.Context
	cancel   context.CancelFunc

	operations   sync.Mutex
	closeOnce    sync.Once
	sessionDirty chan struct{}
	keeperDone   chan struct{}

	mu            sync.Mutex
	session       context.Context
	endSession    context.CancelFunc
	raw           domain.PlayerState
	view          domain.PlayerState
	active        bool
	queue         []domain.Track
	history       []domain.Track
	list          *trackList
	station       *station
	sourceStarted time.Time
	stopExtend    context.CancelFunc
	outsideList   bool
	handoff       *handoff
	stranded      *handoff
	starts        uint64
	handoffTimer  *time.Timer
	launch        *launch
	deviceID      string
	remoteID      string
	interrupted   *interruption
	saved         *domain.PlaybackSession
	sessionMark   sessionMark
	metadata      map[string]domain.Track
	entrySeq      uint64
	revision      uint64
	changed       chan struct{}
}

func NewPlayer(log *slog.Logger, engine domain.PlayerEngine, catalog Catalog, bus domain.EventBus, sessions SessionStore) *Player {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Player{
		log:          log,
		engine:       engine,
		catalog:      catalog,
		bus:          bus,
		sessions:     sessions,
		sessionDirty: make(chan struct{}, 1),
		keeperDone:   make(chan struct{}),
		ctx:          ctx,
		cancel:       cancel,
		raw:          engine.State(),
		metadata:     make(map[string]domain.Track),
		changed:      make(chan struct{}),
	}
	p.session, p.endSession = context.WithCancel(ctx)
	p.loadSession()
	p.view = p.composeLocked()
	engine.Observe(p.onEngineUpdate)
	go p.keepSession()
	return p
}

func (p *Player) Close() {
	p.closeOnce.Do(func() {
		p.cancel()
		<-p.keeperDone
		p.saveSession()

		p.mu.Lock()
		defer p.mu.Unlock()
		p.dropSourceLocked()
		p.endLaunchLocked()
		if p.handoffTimer != nil {
			p.handoffTimer.Stop()
		}
	})
}

func (p *Player) begin(ctx context.Context) (context.Context, func(), error) {
	p.mu.Lock()
	session := p.session
	p.mu.Unlock()

	p.operations.Lock()
	ctx, cancel := context.WithCancel(ctx)
	detach := context.AfterFunc(session, cancel)
	end := func() {
		detach()
		cancel()
		p.operations.Unlock()
	}
	if err := errors.Join(session.Err(), ctx.Err()); err != nil {
		end()
		return nil, nil, err
	}
	return ctx, end, nil
}

func (p *Player) State() domain.PlayerState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view
}

func (p *Player) onEngineUpdate(update domain.EngineUpdate) {
	p.mu.Lock()
	if p.discardsLocked(update) {
		p.mu.Unlock()
		return
	}
	previous := p.raw
	p.raw = update.State
	if update.Active && !p.active {
		p.remoteID = ""
	}
	if p.takenElsewhereLocked(previous, update) {
		p.dropSourceLocked()
	}
	lost := p.recoverLocked(previous, p.active, update)
	p.active = update.Active
	if p.raw.Track == nil {
		p.strandHandoffLocked(update.Connected)
	}
	if update.TrackStarted {
		p.trackStartedLocked(previous)
		p.endLaunchLocked()
	}
	if (p.list != nil || p.station != nil) && previous.ContextURI != p.raw.ContextURI &&
		isPlayableContext(p.raw.ContextURI) && time.Since(p.sourceStarted) > contextGrace {
		p.dropSourceLocked()
	}
	p.restoreSessionLocked(update)
	p.reclaimHandoffLocked()
	p.publishLocked()
	p.armHandoffLocked()
	missing := p.claimMissingMetadataLocked()
	p.mu.Unlock()

	if lost != nil {
		go p.resumeInterrupted(lost)
	}

	if len(missing) > 0 {
		go p.loadMetadata(missing)
	}
}

func (p *Player) takenElsewhereLocked(previous domain.PlayerState, update domain.EngineUpdate) bool {
	current := update.State
	if update.Active || current.Track == nil {
		return false
	}
	replaced := previous.Track != nil && previous.Track.URI != current.Track.URI
	sounding := current.Status == domain.StatusPlaying || current.Status == domain.StatusLoading
	return replaced || p.active && sounding
}

func (p *Player) trackStartedLocked(previous domain.PlayerState) {
	p.starts++
	if p.raw.Track == nil {
		return
	}
	if previous.Track != nil {
		p.stranded = nil
	}
	repeated := previous.Track != nil && previous.Track.URI == p.raw.Track.URI
	if previous.Track != nil && previous.Track.Name != "" && !repeated {
		p.history = slices.DeleteFunc(p.history, func(track domain.Track) bool { return track.URI == previous.Track.URI })
		p.history = slices.Insert(p.history, 0, *previous.Track)
		p.history = p.history[:min(len(p.history), historyLimit)]
	}
	if p.launch == nil {
		p.followStartLocked(previous.Queue, repeated)
	}
}

func (p *Player) followStartLocked(queued []domain.Track, repeated bool) {
	handed, started := p.handoff, p.raw.Track.URI
	p.outsideList = p.list != nil && started != p.list.current().URI
	if handed == nil {
		return
	}

	position := indexQueued(queued, handed.track.URI)
	switch {
	case started == handed.track.URI, position == 0 && !repeated:
		p.handoff = nil
		p.outsideList = p.list != nil && !handed.fromList
		if handed.fromList && p.list != nil {
			p.list.moveTo(handed.track.QueueID)
		}
	case position < 0 && !repeated:
		p.returnHandoffLocked()
	}
}

func (p *Player) publishLocked() {
	p.revision++
	p.view = p.composeLocked()
	close(p.changed)
	p.changed = make(chan struct{})
	p.bus.Emit(domain.EventPlayerState, p.view)
	p.touchSessionLocked()
}

func (p *Player) composeLocked() domain.PlayerState {
	view := p.raw
	view.Revision = p.revision
	view.Track = p.describeLocked(view.Track)
	previous := slices.Concat(p.history, view.Previous)
	view.Previous = previous[:min(len(previous), historyLimit)]

	native := make([]domain.Track, len(p.raw.Queue))
	for i := range p.raw.Queue {
		native[i] = *p.describeLocked(&p.raw.Queue[i])
	}
	if p.raw.IsJam {
		view.IsJam = p.active || view.Status == domain.StatusPlaying
		view.Queue = native[:min(len(native), upcomingLimit)]
		return view
	}

	upcoming, rest := p.splitNativeLocked(native)
	if !p.playsElsewhereLocked() {
		upcoming = append(upcoming, p.queue...)
	}

	if p.station != nil {
		view.ContextURI = p.station.uri
	}
	if p.list != nil {
		view.ContextURI = p.list.source
		view.Shuffle = p.list.shuffled
		if view.Repeat != domain.RepeatTrack {
			view.Repeat = domain.RepeatOff
			if p.list.wrap {
				view.Repeat = domain.RepeatContext
			}
		}
		if tracks := p.upcomingFromListLocked(); len(tracks) > 0 {
			rest = tracks
		}
	}
	view.Queue = append(upcoming, rest[:min(len(rest), upcomingLimit)]...)

	ownTrack := p.list != nil && view.Track != nil && view.Track.URI == p.list.current().URI
	view.CanShuffle = p.station == nil && (ownTrack || p.raw.CanShuffle)
	view.CanRepeat = view.Repeat != domain.RepeatOff || p.station == nil && (ownTrack || p.raw.CanRepeat)
	return view
}

func (p *Player) splitNativeLocked(native []domain.Track) (queued, rest []domain.Track) {
	spent, promised := slices.Clone(p.spentLocked()), domain.Track{}
	if p.handoff != nil && !p.handoff.recalled {
		promised = p.handoff.track
		promised.QueueID = ""
	}
	for _, track := range native {
		skipped := slices.Index(spent, track.URI)
		switch {
		case track.QueueSource != domain.QueueSourceUser:
			rest = append(rest, track)
		case skipped >= 0:
			spent = slices.Delete(spent, skipped, skipped+1)
		case track.URI == promised.URI:
			queued = append(queued, promised)
			promised = domain.Track{}
		default:
			queued = append(queued, track)
		}
	}
	if promised.URI != "" {
		queued = append(queued, promised)
	}
	return queued, rest
}

func (p *Player) spentLocked() []string {
	switch {
	case p.handoff != nil && p.handoff.recalled:
		return []string{p.handoff.track.URI}
	case p.launch != nil:
		return p.launch.spent
	}
	return nil
}

func (p *Player) upcomingFromListLocked() []domain.Track {
	if p.handoff == nil || !p.handoff.fromList || p.handoff.recalled {
		return p.list.upcoming(upcomingLimit)
	}
	handed := p.handoff.track.QueueID
	position := p.list.positionOf(handed)
	if position < 0 {
		position = p.list.cursor
	}
	tracks := p.list.following(position, upcomingLimit)
	return slices.DeleteFunc(tracks, func(track domain.Track) bool { return track.QueueID == handed })
}

func (p *Player) describeLocked(track *domain.Track) *domain.Track {
	if track == nil || track.Name != "" {
		return track
	}
	known, ok := p.metadata[track.URI]
	if !ok || known.Name == "" {
		return track
	}
	known.QueueSource = track.QueueSource
	return &known
}

func (p *Player) claimMissingMetadataLocked() []string {
	if len(p.metadata) > metadataCacheSize {
		clear(p.metadata)
	}
	var uris []string
	claim := func(track domain.Track) {
		if len(uris) >= metadataBatch || track.Name != "" || !strings.HasPrefix(track.URI, trackURIPrefix) {
			return
		}
		if _, requested := p.metadata[track.URI]; requested {
			return
		}
		p.metadata[track.URI] = domain.Track{}
		uris = append(uris, track.URI)
	}
	if p.raw.Track != nil {
		claim(*p.raw.Track)
	}
	for _, track := range p.raw.Queue[:min(len(p.raw.Queue), metadataWindow)] {
		claim(track)
	}
	return uris
}

func (p *Player) loadMetadata(uris []string) {
	for len(uris) > 0 {
		ids := make([]string, len(uris))
		for i, uri := range uris {
			ids[i] = strings.TrimPrefix(uri, trackURIPrefix)
		}
		tracks, err := p.catalog.GetTracks(p.ctx, ids)
		if err != nil {
			p.releaseMetadata(uris, err)
			return
		}

		p.mu.Lock()
		for _, track := range tracks {
			p.metadata[track.URI] = track
		}
		p.publishLocked()
		uris = p.claimMissingMetadataLocked()
		p.mu.Unlock()
	}
}

func (p *Player) releaseMetadata(uris []string, cause error) {
	if p.ctx.Err() != nil {
		return
	}
	p.log.Warn("load queue metadata failed", "error", cause)
	select {
	case <-p.ctx.Done():
	case <-time.After(metadataRetry):
		p.mu.Lock()
		for _, uri := range uris {
			delete(p.metadata, uri)
		}
		p.mu.Unlock()
	}
}

func (p *Player) nextID() string {
	p.entrySeq++
	return strconv.FormatUint(p.entrySeq, 10)
}

func (p *Player) dropSourceLocked() {
	if p.stopExtend != nil {
		p.stopExtend()
		p.stopExtend = nil
	}
	p.list = nil
	p.station = nil
	p.outsideList = false
	p.saved = nil
}

func (p *Player) waitFor(ctx context.Context, timeout time.Duration, ready func() bool) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		p.mu.Lock()
		done, changed := ready(), p.changed
		p.mu.Unlock()
		if done {
			return true
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return false
		}
	}
}

func isPlayableContext(uri string) bool {
	return supportsOffset(uri) || strings.HasPrefix(uri, "spotify:artist:")
}

func supportsOffset(uri string) bool {
	return strings.HasPrefix(uri, "spotify:playlist:") || strings.HasPrefix(uri, "spotify:album:")
}

func indexQueued(tracks []domain.Track, uri string) int {
	return slices.IndexFunc(tracks, func(track domain.Track) bool {
		return track.URI == uri && track.QueueSource == domain.QueueSourceUser
	})
}

func uris(tracks []domain.Track) []string {
	list := make([]string, len(tracks))
	for i, track := range tracks {
		list[i] = track.URI
	}
	return list
}

func countQueued(tracks []domain.Track) int {
	count := slices.IndexFunc(tracks, func(track domain.Track) bool { return track.QueueSource != domain.QueueSourceUser })
	if count < 0 {
		return len(tracks)
	}
	return count
}

func lastQueued(tracks []domain.Track, uri string) int {
	last := -1
	for i, track := range tracks {
		if track.URI == uri && track.QueueSource == domain.QueueSourceUser {
			last = i
		}
	}
	return last
}
