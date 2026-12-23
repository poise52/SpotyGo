package domain

import (
	"context"
)

type EventBus interface {
	Emit(eventName string, payload any)
}

type CredentialStore interface {
	Load() (*Credentials, error)
	Save(creds *Credentials) error
	Clear() error
}

type PlayerEngine interface {
	RestoreSession(ctx context.Context) (AuthStatus, error)
	LoginOAuth(ctx context.Context) (AuthStatus, error)
	StartZeroconf(ctx context.Context) error
	Logout(ctx context.Context) error
	AuthStatus() AuthStatus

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
	AddToQueue(ctx context.Context, trackingURI string) error

	State() PlayerState
	Close() error
}

type SettingsStore interface {
	Load() (AppSettings, error)
	Save(settings AppSettings) error
}

type LibraryProvider interface {
	GetPlaylists(ctx context.Context, offset, limit int) ([]Playlist, error)
	GetPlaylistTracks(ctx context.Context, playlistID string, offset, limit int) (TrackPage, error)
	GetLikedTracks(ctx context.Context, offset, limit int) (TrackPage, error)
	GetLibraryAlbums(ctx context.Context, offset, limit int) ([]Album, error)
	GetLibraryArtists(ctx context.Context, offset, limit int) ([]Artist, error)
	GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) (TrackPage, error)
	GetArtistTracks(ctx context.Context, artistURI string, offset, limit int) (TrackPage, error)
	GetContextTracks(ctx context.Context, contextURI string, offset, limit int) (TrackPage, error)
	GetTrackRadio(ctx context.Context, trackURI string, offset, limit int) (TrackPage, error)
	GetLikedStates(ctx context.Context, uris []string) (map[string]bool, error)
	SetLiked(ctx context.Context, uri string, liked bool) error
	AddTrackToPlaylist(ctx context.Context, playlistURI, trackURI string) error
	RemoveTrackFromPlaylist(ctx context.Context, playlistURI, trackURI string) error
	GetConnectDevices(ctx context.Context) ([]ConnectDevice, error)
	TransferPlayback(ctx context.Context, deviceID string) error
	GetJamInfo(ctx context.Context) (JamInfo, error)
	SetJamControl(ctx context.Context, allow bool) error
	EndOrLeaveJam(ctx context.Context) error
	Search(ctx context.Context, query string, limit int) (SearchResult, error)
}
