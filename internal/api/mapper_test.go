package api

import (
	"testing"
)

func TestMapWebPlaylist(t *testing.T) {
	p := spPlaylist{
		ID:            "pl1",
		URI:           "spotify:playlist:pl1",
		Name:          "Roadtrip",
		Owner:         spOwner{ID: "u1", DisplayName: "Alice"},
		Collaborative: false,
	}
	p.Items.Total = 42
	p.Tracks.Total = 10

	got := mapWebPlaylist(p, "u1", "medium")
	if got.TrackCount != 42 || !got.CanEdit || got.Owner != "Alice" {
		t.Fatalf("unexpected playlist: %+v", got)
	}

	p.Items.Total = 0
	got = mapWebPlaylist(p, "u2", "medium")
	if got.TrackCount != 10 || got.CanEdit {
		t.Fatalf("unexpected fallback playlist: %+v", got)
	}

	p.Collaborative = true
	got = mapWebPlaylist(p, "u2", "medium")
	if !got.CanEdit {
		t.Fatal("collaborative playlist must be editable")
	}
}

func TestMapWebTrackFallbackAlbum(t *testing.T) {
	fallback := mapWebAlbum(spAlbum{
		ID:          "alb1",
		URI:         "spotify:album:alb1",
		Name:        "Album",
		ReleaseDate: "2024-05-01",
		Images:      []spImage{{URL: "https://img/300", Width: 300, Height: 300}},
	}, "medium")

	got := mapWebTrack(spTrack{
		ID:         "t1",
		Name:       "Track",
		DurationMs: 120000,
		Artists:    []spArtist{{ID: "a1", Name: "Artist"}},
	}, &fallback, "medium")

	if got.URI != "spotify:track:t1" || got.Album.ID != "alb1" || got.Album.Year != 2024 || got.Album.ImageURL != "https://img/300" {
		t.Fatalf("unexpected mapped track: %+v", got)
	}
}

func TestMapWebDevicesVolumeClamping(t *testing.T) {
	low := -15
	high := 140
	normal := 65
	devs := mapWebDevices([]spDevice{
		{ID: "d1", Name: "Low", Type: "COMPUTER", VolumePercent: &low},
		{ID: "d2", Name: "High", Type: "Speaker", VolumePercent: &high},
		{ID: "d3", Name: "Nil", Type: "Phone"},
		{ID: "d4", Name: "Norm", Type: "COMPUTER", IsActive: true, VolumePercent: &normal},
	})
	if devs[0].Volume != 0 || devs[1].Volume != 100 || devs[2].Volume != 0 || devs[3].Volume != 65 || !devs[3].IsActive {
		t.Fatalf("unexpected devices: %+v", devs)
	}
	if devs[0].Type != "computer" {
		t.Fatalf("expected lowercased type, got %q", devs[0].Type)
	}
}

func TestPickSpotifyImage(t *testing.T) {
	images := []spImage{
		{URL: "https://img/640", Width: 640, Height: 640},
		{URL: "https://img/300", Width: 300, Height: 300},
		{URL: "https://img/64", Width: 64, Height: 64},
	}
	if got := pickSpotifyImage(images, "small"); got != "https://img/64" {
		t.Fatalf("small got %q", got)
	}
	if got := pickSpotifyImage(images, "medium"); got != "https://img/300" {
		t.Fatalf("medium got %q", got)
	}
	if got := pickSpotifyImage(images, "large"); got != "https://img/640" {
		t.Fatalf("large got %q", got)
	}
	if got := pickSpotifyImage(nil, "medium"); got != "" {
		t.Fatalf("nil got %q", got)
	}
}

func TestParseReleaseYearAndExtractID(t *testing.T) {
	if got := parseReleaseYear("2025-11-04"); got != 2025 {
		t.Fatalf("got %d", got)
	}
	if got := parseReleaseYear("bad"); got != 0 {
		t.Fatalf("got %d", got)
	}
	if got := extractID("spotify:playlist:xyz"); got != "xyz" {
		t.Fatalf("got %q", got)
	}
}
