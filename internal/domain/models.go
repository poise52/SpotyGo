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
	ID         string   `json:"id"`
	URI        string   `json:"uri"`
	Name       string   `json:"name"`
	Artists    []Artist `json:"artists"`
	Album      Album    `json:"album"`
	DurationMs int64    `json:"durationMs"`
	Explicit   bool     `json:"explicit"`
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
	Tracks  []Track  `json:"tracks"`
	Albums  []Album  `json:"albums"`
	Artists []Artist `json:"artists"`
}

type PlayerState struct {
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
	DeviceName  string         `json:"deviceName"`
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
	InitialVolume       int    `json:"initialVolume"`
	SoloistPath         string `json:"soloistPath"`
	ImageSize           string `json:"imageSize"`
	AudioBackend        string `json:"audioBackend"`
	Language            string `json:"language"`
}

type SoloistInfo struct {
	Found         bool     `json:"found"`
	Path          string   `json:"path"`
	Version       string   `json:"version"`
	ExpiresInDays int      `json:"expiresInDays"`
	AudioDevices  []string `json:"audioDevices"`
}

func DefaultAppSettings() AppSettings {
	return AppSettings{
		VolumeNormalization: "auto",
		InitialVolume:       50,
		ImageSize:           "medium",
		AudioBackend:        "soloist",
		Language:            "auto",
	}
}

type AuthStatus struct {
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
	DisplayName   string `json:"displayName,omitempty"`
	IsPremium     bool   `json:"isPremium"`
}

type Credentials struct {
	Username string `json:"username"`
	AuthData []byte `json:"authData"`
}

type DeviceAuthInfo struct {
	URL       string `json:"url"`
	Code      string `json:"code"`
	ExpiresAt string `json:"expiresAt"`
}
