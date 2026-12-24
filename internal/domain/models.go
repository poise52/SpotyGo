package domain

type PlaybackStatus string

const (
	StatusStopped PlaybackStatus = "stopped"
	StatusLoading PlaybackStatus = "loading"
	StatusPlaying PlaybackStatus = "playing"
	StatusPaused  PlaybackStatus = "paused"
)

type RepeatMode string

const (
	QueueSourceUser     = "queue"
	QueueSourceContext  = "context"
	QueueSourceAutoplay = "autoplay"
)

const (
	WaveURI            = "spotify:station:wave"
	TrackStationPrefix = "spotify:station:track:"
)

const (
	RepeatOff     RepeatMode = "off"
	RepeatContext RepeatMode = "context"
	RepeatTrack   RepeatMode = "track"
)

type Artist struct {
	ID       string `json:"id"`
	URI      string `json:"uri"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type Album struct {
	ID       string   `json:"id"`
	URI      string   `json:"uri"`
	Name     string   `json:"name"`
	ImageURL string   `json:"imageUrl,omitempty"`
	Artists  []Artist `json:"artists,omitempty"`
	Year     int      `json:"year,omitempty"`
}

type Track struct {
	ID          string   `json:"id"`
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	Artists     []Artist `json:"artists"`
	Album       Album    `json:"album"`
	DurationMs  int64    `json:"durationMs"`
	Explicit    bool     `json:"explicit"`
	QueueSource string   `json:"queueSource,omitempty"`
	QueueID     string   `json:"queueId,omitempty"`
}

type Playlist struct {
	ID          string `json:"id"`
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"imageUrl,omitempty"`
	Owner       string `json:"owner,omitempty"`
	TrackCount  int    `json:"trackCount"`
	CanEdit     bool   `json:"canEdit"`
}

type TrackPage struct {
	Items  []Track `json:"items"`
	Total  int     `json:"total"`
	Offset int     `json:"offset"`
	Limit  int     `json:"limit"`
}

type SearchResult struct {
	Tracks    []Track    `json:"tracks"`
	Albums    []Album    `json:"albums"`
	Artists   []Artist   `json:"artists"`
	Playlists []Playlist `json:"playlists"`
}

type PlayerState struct {
	Revision    uint64         `json:"revision"`
	Status      PlaybackStatus `json:"status"`
	Track       *Track         `json:"track,omitempty"`
	Queue       []Track        `json:"queue,omitempty"`
	Previous    []Track        `json:"previous,omitempty"`
	ContextURI  string         `json:"contextUri,omitempty"`
	IsJam       bool           `json:"isJam"`
	PositionMs  int64          `json:"positionMs"`
	DurationMs  int64          `json:"durationMs"`
	UpdatedAtMs int64          `json:"updatedAtMs"`
	Volume      int            `json:"volume"`
	Shuffle     bool           `json:"shuffle"`
	Repeat      RepeatMode     `json:"repeat"`
	CanShuffle  bool           `json:"canShuffle"`
	CanRepeat   bool           `json:"canRepeat"`
	DeviceName  string         `json:"deviceName"`
}

func (s PlayerState) PositionAt(nowMs int64) int64 {
	if s.Status != StatusPlaying || s.UpdatedAtMs == 0 {
		return s.PositionMs
	}
	position := s.PositionMs + max(0, nowMs-s.UpdatedAtMs)
	if s.DurationMs > 0 {
		return min(position, s.DurationMs)
	}
	return position
}

type EngineUpdate struct {
	State        PlayerState
	Active       bool
	Connected    bool
	TrackStarted bool
}

type PlaybackRequest struct {
	ContextURI string
	TrackURIs  []string
	OffsetURI  string
	DeviceID   string
}

type JamMember struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	ImageURL    string `json:"imageUrl,omitempty"`
	IsHost      bool   `json:"isHost"`
}

type JamInfo struct {
	Active       bool        `json:"active"`
	Supported    bool        `json:"supported"`
	SessionID    string      `json:"sessionId,omitempty"`
	JoinURL      string      `json:"joinUrl,omitempty"`
	HostName     string      `json:"hostName,omitempty"`
	Members      []JamMember `json:"members"`
	IsHost       bool        `json:"isHost"`
	AllowControl bool        `json:"allowControl"`
}

type ConnectDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	IsActive bool   `json:"isActive"`
	Volume   int    `json:"volume"`
}

type AppSettings struct {
	AudioDevice         string `json:"audioDevice"`
	ExclusiveAudio      bool   `json:"exclusiveAudio"`
	VolumeNormalization string `json:"volumeNormalization"`
	SoloistPath         string `json:"soloistPath"`
	ImageSize           string `json:"imageSize"`
	Language            string `json:"language"`
	SpotifyClientID     string `json:"spotifyClientId"`
	OAuthRedirectPort   int    `json:"oauthRedirectPort"`
}

type AudioDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SoloistStatus string

const (
	SoloistStarting   SoloistStatus = "starting"
	SoloistReady      SoloistStatus = "ready"
	SoloistNotLinked  SoloistStatus = "notLinked"
	SoloistNotFound   SoloistStatus = "notFound"
	SoloistKeyMissing SoloistStatus = "keyMissing"
	SoloistFailed     SoloistStatus = "failed"
)

type SoloistInfo struct {
	Status        SoloistStatus `json:"status"`
	DeviceName    string        `json:"deviceName"`
	Path          string        `json:"path"`
	Version       string        `json:"version"`
	ExpiresInDays int           `json:"expiresInDays"`
	AudioDevices  []AudioDevice `json:"audioDevices"`
}

const DefaultVolume = 50

func ClampVolume(percent int) int {
	return min(100, max(0, percent))
}

func DefaultAppSettings() AppSettings {
	return AppSettings{
		VolumeNormalization: "auto",
		ImageSize:           "medium",
		Language:            "auto",
		OAuthRedirectPort:   8888,
	}
}

type AuthStatus struct {
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
	DisplayName   string `json:"displayName,omitempty"`
}
