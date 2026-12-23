package soloist

import (
	"strings"

	"spotygo/internal/domain"
)

type wsEnvelope struct {
	Type string `json:"type"`
}

type wsAuthState struct {
	LoggedIn   bool   `json:"logged_in"`
	IsActive   bool   `json:"is_active"`
	DeviceName string `json:"device_name"`
}

type wsDeviceChanged struct {
	IsActive   bool   `json:"is_active"`
	DeviceName string `json:"device_name"`
}

type wsPlaybackChanged struct {
	Status string `json:"status"`
}

type wsPosition struct {
	PositionMs  int64   `json:"position_ms"`
	TimestampMs int64   `json:"timestamp_ms"`
	Speed       float64 `json:"speed"`
}

type wsPositionSync struct {
	Position wsPosition `json:"position"`
}

type wsOptions struct {
	Shuffle bool              `json:"shuffle"`
	Repeat  string            `json:"repeat"`
	Modes   map[string]string `json:"modes"`
}

type wsOptionsChanged struct {
	Options wsOptions `json:"options"`
}

type wsVolumeChanged struct {
	Volume int `json:"volume"`
}

type wsTrackChanged struct {
	Item wsItem `json:"item"`
}

type wsQueueEntry struct {
	UID    string `json:"uid"`
	Source string `json:"source"`
	Item   wsItem `json:"item"`
}

type wsQueueChanged struct {
	Previous []wsQueueEntry `json:"previous"`
	Upcoming []wsQueueEntry `json:"upcoming"`
}

type wsContextChanged struct {
	Context wsContext `json:"context"`
}

type wsCommandResult struct {
	Command string `json:"command"`
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type wsPlaybackState struct {
	Status   string     `json:"status"`
	Item     wsItem     `json:"item"`
	Context  wsContext  `json:"context"`
	Position wsPosition `json:"position"`
	Volume   int        `json:"volume"`
	IsActive bool       `json:"is_active"`
	Options  wsOptions  `json:"options"`
}

type wsContext struct {
	URI string `json:"uri"`
}

type wsItem struct {
	URI         string        `json:"uri"`
	EntityType  string        `json:"entity_type"`
	Decorations wsDecorations `json:"decorations"`
}

type wsDecorations struct {
	Identity       *wsIdentity       `json:"identity"`
	VisualIdentity *wsVisualIdentity `json:"visual_identity"`
	Parent         *wsEntityRef      `json:"parent"`
	Creators       []wsEntityRef     `json:"creators"`
	Playback       *wsPlaybackMeta   `json:"playback"`
}

type wsIdentity struct {
	Name string `json:"name"`
}

type wsVisualIdentity struct {
	Cover []wsCover `json:"cover"`
}

type wsCover struct {
	URL  string `json:"url"`
	Size string `json:"size"`
}

type wsEntityRef struct {
	Entity struct {
		URI         string `json:"uri"`
		EntityType  string `json:"entity_type"`
		Decorations struct {
			Identity *wsIdentity `json:"identity"`
		} `json:"decorations"`
	} `json:"entity"`
}

type wsPlaybackMeta struct {
	DurationMs     int64    `json:"duration_ms"`
	ContentRatings []string `json:"content_ratings"`
}

func mapStatus(raw string) domain.PlaybackStatus {
	switch raw {
	case "playing":
		return domain.StatusPlaying
	case "paused":
		return domain.StatusPaused
	case "buffering":
		return domain.StatusLoading
	default:
		return domain.StatusStopped
	}
}

func mapRepeat(raw string) domain.RepeatMode {
	switch raw {
	case "context":
		return domain.RepeatContext
	case "track":
		return domain.RepeatTrack
	default:
		return domain.RepeatOff
	}
}

func mapItemToTrack(item wsItem) *domain.Track {
	if item.URI == "" {
		return nil
	}

	name := ""
	if item.Decorations.Identity != nil {
		name = item.Decorations.Identity.Name
	}

	var durationMs int64
	var explicit bool
	if item.Decorations.Playback != nil {
		durationMs = item.Decorations.Playback.DurationMs
		for _, rating := range item.Decorations.Playback.ContentRatings {
			if rating == "explicit" {
				explicit = true
				break
			}
		}
	}

	artists := make([]domain.Artist, 0, len(item.Decorations.Creators))
	for _, c := range item.Decorations.Creators {
		artistName := ""
		if c.Entity.Decorations.Identity != nil {
			artistName = c.Entity.Decorations.Identity.Name
		}
		artists = append(artists, domain.Artist{
			ID:   extractID(c.Entity.URI),
			URI:  c.Entity.URI,
			Name: artistName,
		})
	}

	album := domain.Album{
		ImageURL: pickCoverURL(item.Decorations.VisualIdentity),
	}
	if item.Decorations.Parent != nil {
		album.ID = extractID(item.Decorations.Parent.Entity.URI)
		album.URI = item.Decorations.Parent.Entity.URI
		if item.Decorations.Parent.Entity.Decorations.Identity != nil {
			album.Name = item.Decorations.Parent.Entity.Decorations.Identity.Name
		}
	}

	return &domain.Track{
		ID:         extractID(item.URI),
		URI:        item.URI,
		Name:       name,
		Artists:    artists,
		Album:      album,
		DurationMs: durationMs,
		Explicit:   explicit,
	}
}

func mapQueueEntries(entries []wsQueueEntry, fallback map[string]domain.Track) []domain.Track {
	out := make([]domain.Track, 0, len(entries))
	for _, entry := range entries {
		track := mapItemToTrack(entry.Item)
		if track == nil {
			continue
		}
		if track.Name == "" {
			if prev, ok := fallback[track.URI]; ok && prev.Name != "" {
				copied := prev
				track = &copied
			}
		}
		track.QueueSource = entry.Source
		out = append(out, *track)
	}
	return out
}

func pickCoverURL(vis *wsVisualIdentity) string {
	if vis == nil || len(vis.Cover) == 0 {
		return ""
	}
	for _, preferred := range []string{"default", "medium", "small", "large"} {
		for _, c := range vis.Cover {
			if c.Size == preferred && c.URL != "" {
				return c.URL
			}
		}
	}
	return vis.Cover[0].URL
}

func extractID(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}
