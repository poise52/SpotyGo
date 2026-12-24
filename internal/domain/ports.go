package domain

import "context"

type EventBus interface {
	Emit(eventName string, payload any)
}

type AuthProvider interface {
	RestoreSession(ctx context.Context) (AuthStatus, error)
	LoginPKCE(ctx context.Context, clientID string) (AuthStatus, error)
	Logout(ctx context.Context) error
	AuthStatus() AuthStatus
	AccessToken(ctx context.Context) (string, error)
	RefreshAccessToken(ctx context.Context, rejected string) (string, error)
}

type PlayerEngine interface {
	Play(ctx context.Context, uri string, contextURI string) error
	Resume(ctx context.Context) error
	Pause(ctx context.Context) error
	TogglePlay(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMs int64) error
	SetVolume(ctx context.Context, volume int) error
	SetShuffle(ctx context.Context, enabled bool) error
	SetRepeat(ctx context.Context, mode RepeatMode) error
	AddToQueue(ctx context.Context, trackURI string) error
	RefreshQueue(ctx context.Context) error
	Activate(ctx context.Context) error
	Deactivate(ctx context.Context) error
	Observe(observer func(EngineUpdate))

	State() PlayerState
	Close() error
}

type VolumeStore interface {
	Load() (int, error)
	Save(percent int) error
}

type SettingsStore interface {
	Load() (AppSettings, error)
	Save(settings AppSettings) error
}

type LibraryProvider interface {
	GetPlaylists(ctx context.Context, offset, limit int) ([]Playlist, error)
	GetPlaylist(ctx context.Context, playlistURI string) (Playlist, error)
	GetFeaturedPlaylists(ctx context.Context) ([]Playlist, error)
	GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (TrackPage, error)
	GetLikedTracks(ctx context.Context, offset, limit int) (TrackPage, error)
	GetLibraryAlbums(ctx context.Context, offset, limit int) ([]Album, error)
	GetLibraryArtists(ctx context.Context, offset, limit int) ([]Artist, error)
	GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) (TrackPage, error)
	GetArtist(ctx context.Context, artistURI string) (Artist, error)
	GetArtistAlbums(ctx context.Context, artistURI string, limit int) ([]Album, error)
	GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (TrackPage, error)
	GetRecentlyPlayed(ctx context.Context, limit int) ([]Track, error)
	GetTracks(ctx context.Context, trackIDs []string) ([]Track, error)
	GetContextTracks(ctx context.Context, contextURI string, offset, limit int) (TrackPage, error)
	GetTopTracks(ctx context.Context, limit int) ([]Track, error)
	GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error)
	SetLiked(ctx context.Context, uri string, liked bool) error
	AddTrackToPlaylist(ctx context.Context, playlistURI, trackURI string) error
	RemoveTrackFromPlaylist(ctx context.Context, playlistURI, trackURI string) error
	GetConnectDevices(ctx context.Context) ([]ConnectDevice, error)
	TransferPlayback(ctx context.Context, deviceID string) error
	StartPlayback(ctx context.Context, request PlaybackRequest) error
	QueueTrack(ctx context.Context, trackURI string) error
	SkipNext(ctx context.Context) error
	SkipPrev(ctx context.Context) error
	SetVolume(ctx context.Context, volume int) error
	SetShuffle(ctx context.Context, enabled bool) error
	SetRepeat(ctx context.Context, mode RepeatMode) error
	GetJamInfo(ctx context.Context) (JamInfo, error)
	SetJamControl(ctx context.Context, allow bool) error
	EndOrLeaveJam(ctx context.Context) error
	Search(ctx context.Context, query string, limit int) (SearchResult, error)
	SearchPlaylists(ctx context.Context, query string, limit int) ([]Playlist, error)
}
