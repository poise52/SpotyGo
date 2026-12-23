package soloist

import (
	"testing"

	"spotygo/internal/domain"
)

func TestMapStatus(t *testing.T) {
	cases := []struct {
		in   string
		want domain.PlaybackStatus
	}{
		{"playing", domain.StatusPlaying},
		{"paused", domain.StatusPaused},
		{"buffering", domain.StatusLoading},
		{"idle", domain.StatusStopped},
		{"unknown", domain.StatusStopped},
		{"", domain.StatusStopped},
	}
	for _, tc := range cases {
		if got := mapStatus(tc.in); got != tc.want {
			t.Fatalf("mapStatus(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMapRepeat(t *testing.T) {
	cases := []struct {
		in   string
		want domain.RepeatMode
	}{
		{"context", domain.RepeatContext},
		{"track", domain.RepeatTrack},
		{"off", domain.RepeatOff},
		{"", domain.RepeatOff},
	}
	for _, tc := range cases {
		if got := mapRepeat(tc.in); got != tc.want {
			t.Fatalf("mapRepeat(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMapItemToTrack(t *testing.T) {
	if got := mapItemToTrack(wsItem{}); got != nil {
		t.Fatalf("expected nil for empty URI, got %+v", got)
	}

	parent := &wsEntityRef{}
	parent.Entity.URI = "spotify:album:alb1"
	parent.Entity.Decorations.Identity = &wsIdentity{Name: "Album One"}

	creator := wsEntityRef{}
	creator.Entity.URI = "spotify:artist:art1"
	creator.Entity.Decorations.Identity = &wsIdentity{Name: "Artist One"}

	item := wsItem{
		URI: "spotify:track:trk1",
		Decorations: wsDecorations{
			Identity: &wsIdentity{Name: "Song One"},
			VisualIdentity: &wsVisualIdentity{
				Cover: []wsCover{
					{Size: "large", URL: "https://img/large"},
					{Size: "small", URL: "https://img/small"},
					{Size: "default", URL: "https://img/default"},
				},
			},
			Parent:   parent,
			Creators: []wsEntityRef{creator},
			Playback: &wsPlaybackMeta{
				DurationMs:     185000,
				ContentRatings: []string{"explicit"},
			},
		},
	}

	got := mapItemToTrack(item)
	if got == nil {
		t.Fatal("expected non-nil track")
	}
	if got.ID != "trk1" || got.Name != "Song One" || got.DurationMs != 185000 || !got.Explicit {
		t.Fatalf("unexpected track fields: %+v", got)
	}
	if got.Album.ImageURL != "https://img/default" || got.Album.Name != "Album One" || got.Album.ID != "alb1" {
		t.Fatalf("unexpected album fields: %+v", got.Album)
	}
	if len(got.Artists) != 1 || got.Artists[0].Name != "Artist One" || got.Artists[0].ID != "art1" {
		t.Fatalf("unexpected artists: %+v", got.Artists)
	}
}

func TestPickCoverURLPreference(t *testing.T) {
	cases := []struct {
		covers []wsCover
		want   string
	}{
		{[]wsCover{{Size: "large", URL: "L"}, {Size: "small", URL: "S"}, {Size: "medium", URL: "M"}, {Size: "default", URL: "D"}}, "D"},
		{[]wsCover{{Size: "large", URL: "L"}, {Size: "small", URL: "S"}, {Size: "medium", URL: "M"}}, "M"},
		{[]wsCover{{Size: "large", URL: "L"}, {Size: "small", URL: "S"}}, "S"},
		{[]wsCover{{Size: "large", URL: "L"}}, "L"},
		{[]wsCover{{Size: "xlarge", URL: "XL"}}, "XL"},
		{nil, ""},
	}
	for _, tc := range cases {
		var vis *wsVisualIdentity
		if tc.covers != nil {
			vis = &wsVisualIdentity{Cover: tc.covers}
		}
		if got := pickCoverURL(vis); got != tc.want {
			t.Fatalf("pickCoverURL(%+v) = %q, want %q", tc.covers, got, tc.want)
		}
	}
}

func TestMapQueueEntriesPreservesSourceWithoutMutatingFallback(t *testing.T) {
	fallback := map[string]domain.Track{
		"spotify:track:cached": {
			ID:          "cached",
			URI:         "spotify:track:cached",
			Name:        "Cached Title",
			QueueSource: "context",
		},
	}

	entries := []wsQueueEntry{
		{
			UID:    "1",
			Source: "queue",
			Item:   wsItem{URI: "spotify:track:cached"},
		},
		{
			UID:    "2",
			Source: "context",
			Item: wsItem{
				URI:         "spotify:track:fresh",
				Decorations: wsDecorations{Identity: &wsIdentity{Name: "Fresh Title"}},
			},
		},
		{
			UID:    "3",
			Source: "queue",
			Item:   wsItem{},
		},
	}

	got := mapQueueEntries(entries, fallback)
	if len(got) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(got))
	}
	if got[0].Name != "Cached Title" || got[0].QueueSource != "queue" {
		t.Fatalf("unexpected fallback entry: %+v", got[0])
	}
	if fallback["spotify:track:cached"].QueueSource != "context" {
		t.Fatalf("fallback map entry was mutated: %+v", fallback["spotify:track:cached"])
	}
	if got[1].Name != "Fresh Title" || got[1].QueueSource != "context" {
		t.Fatalf("unexpected fresh entry: %+v", got[1])
	}
}

func TestExtractID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"spotify:track:abc123", "abc123"},
		{"spotify:user:alice:collection", "collection"},
		{"rawid", "rawid"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := extractID(tc.in); got != tc.want {
			t.Fatalf("extractID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
