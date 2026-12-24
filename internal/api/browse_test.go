package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"spotygo/internal/domain"
)

type fakeSpotify struct {
	mu       sync.Mutex
	answers  map[string]string
	requests []string
}

func (s *fakeSpotify) answer(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	request := strings.TrimSpace(r.Method + " " + strings.TrimPrefix(r.URL.RequestURI(), "/v1") + " " + string(body))

	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, request)
	for prefix, answer := range s.answers {
		if strings.HasPrefix(request, prefix) {
			return reply(http.StatusOK, answer, ""), nil
		}
	}
	return reply(http.StatusNotFound, `{"error":{"status":404,"message":"Not found"}}`, ""), nil
}

const (
	goodTrack    = `{"id":"a","uri":"spotify:track:a","name":"A","duration_ms":1000}`
	otherTrack   = `{"id":"b","uri":"spotify:track:b","name":"B"}`
	localTrack   = `{"uri":"spotify:local:x","name":"Local","is_local":true}`
	episodeTrack = `{"uri":"spotify:episode:e","name":"Episode"}`
)

func trackURIsOf(tracks []domain.Track) []string {
	uris := make([]string, len(tracks))
	for i, track := range tracks {
		uris[i] = track.URI
	}
	return uris
}

func TestEveryTrackSourceKeepsOnlyPlayableTracks(t *testing.T) {
	entries := func(key string, tracks ...string) string {
		wrapped := make([]string, len(tracks))
		for i, track := range tracks {
			wrapped[i] = fmt.Sprintf(`{%q:%s}`, key, track)
		}
		return `{"total":9,"items":[` + strings.Join(wrapped, ",") + `]}`
	}
	page := func(uri string) func(context.Context, *Client) ([]domain.Track, error) {
		return func(ctx context.Context, c *Client) ([]domain.Track, error) {
			page, err := c.GetContextTracks(ctx, uri, 0, 0)
			if err == nil && (page.Total != 9 || page.Limit != 50) {
				err = fmt.Errorf("unexpected page: total %d, limit %d", page.Total, page.Limit)
			}
			return page.Items, err
		}
	}
	album := `{"id":"x","uri":"spotify:album:x","name":"X","tracks":{"total":9,"items":[` + goodTrack + `,` + localTrack + `,` + otherTrack + `]}}`

	for name, source := range map[string]struct {
		route, answer string
		load          func(context.Context, *Client) ([]domain.Track, error)
	}{
		"liked":           {"GET /me/tracks", entries("track", goodTrack, `null`, localTrack, episodeTrack, otherTrack), page("spotify:collection:tracks")},
		"liked of a user": {"GET /me/tracks", entries("track", goodTrack, otherTrack), page("spotify:user:me:collection")},
		"playlist":        {"GET /playlists/p/items", entries("item", goodTrack, `null`, localTrack, episodeTrack, otherTrack), page("spotify:playlist:p")},
		"album":           {"GET /albums/x", album, page("spotify:album:x")},
		"recently played": {"GET /me/player/recently-played?limit=25", entries("track", goodTrack, localTrack, otherTrack, episodeTrack, goodTrack), func(ctx context.Context, c *Client) ([]domain.Track, error) { return c.GetRecentlyPlayed(ctx, 0) }},
		"top":             {"GET /me/top/tracks?time_range=short_term&limit=50", `{"items":[` + goodTrack + `,` + localTrack + `,` + episodeTrack + `,` + otherTrack + `]}`, func(ctx context.Context, c *Client) ([]domain.Track, error) { return c.GetTopTracks(ctx, 500) }},
		"tracks by number": {"GET /tracks?ids=a%2Cgone%2Cb", `{"tracks":[` + goodTrack + `,null,` + otherTrack + `]}`, func(ctx context.Context, c *Client) ([]domain.Track, error) {
			return c.GetTracks(ctx, []string{"a", "gone", "b"})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				spotify := &fakeSpotify{answers: map[string]string{source.route: source.answer}}
				tracks, err := source.load(t.Context(), newFakeClient(spotify.answer))
				if err != nil {
					t.Fatalf("%v after %v", err, spotify.requests)
				}
				if got := trackURIsOf(tracks); !slices.Equal(got, []string{"spotify:track:a", "spotify:track:b"}) {
					t.Fatalf("unexpected tracks: %v", got)
				}
			})
		})
	}
}

func TestAlbumTracksCarryTheirAlbum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		spotify := &fakeSpotify{answers: map[string]string{
			"GET /albums/x/tracks?offset=50&limit=50": `{"total":60,"items":[` + otherTrack + `]}`,
		}}
		client := newFakeClient(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/albums/x") {
				return reply(http.StatusOK, `{"id":"x","uri":"spotify:album:x","name":"X","release_date":"2024-05-01","tracks":{"total":60,"items":[`+goodTrack+`]}}`, ""), nil
			}
			return spotify.answer(r)
		})
		for offset, want := range map[int]string{0: "spotify:track:a", 50: "spotify:track:b"} {
			page, err := client.GetAlbumTracks(t.Context(), "spotify:album:x", offset, 50)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.Items[0].URI != want || page.Total != 60 || page.Offset != offset {
				t.Fatalf("unexpected page at %d: %+v", offset, page)
			}
			if album := page.Items[0].Album; album.Name != "X" || album.Year != 2024 {
				t.Fatalf("a track lost its album: %+v", album)
			}
		}
	})
}

func TestUnknownContextsHaveNoTracks(t *testing.T) {
	spotify := &fakeSpotify{}
	client := newFakeClient(spotify.answer)
	page, err := client.GetContextTracks(t.Context(), "spotify:station:wave", -4, 900)
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.Offset != 0 || page.Limit != 50 {
		t.Fatalf("got %+v, %v", page, err)
	}
	if tracks, err := client.GetTracks(t.Context(), nil); err != nil || tracks == nil {
		t.Fatalf("got %v, %v", tracks, err)
	}
	for name, load := range map[string]func() error{
		"context":  func() error { _, err := client.GetContextTracks(t.Context(), "  ", 0, 0); return err },
		"playlist": func() error { _, err := client.GetPlaylistTracks(t.Context(), "", 0, 0); return err },
		"album":    func() error { _, err := client.GetAlbumTracks(t.Context(), "", 0, 0); return err },
		"artist":   func() error { _, err := client.GetArtistTracks(t.Context(), "", 0, 0); return err },
		"play":     func() error { return client.StartPlayback(t.Context(), domain.PlaybackRequest{}) },
	} {
		if err := load(); !errors.Is(err, domain.ErrInvalidURI) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
	if len(spotify.requests) != 0 {
		t.Fatalf("requests were spent on nothing: %v", spotify.requests)
	}
}

func TestPlaylistsShowWhoCanEdit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		spotify := &fakeSpotify{answers: map[string]string{"GET /me/playlists?offset=0&limit=50": `{"items":[
			{"id":"own","name":"Own","owner":{"id":"me"},"items":{"total":3}},
			{"id":"foreign","name":"Foreign","owner":{"id":"other","display_name":"Other"},"tracks":{"total":4}}]}`}}
		client := newFakeClient(spotify.answer)
		playlists, err := client.GetPlaylists(t.Context(), -1, 1000)
		if err != nil || len(playlists) != 2 {
			t.Fatalf("got %+v, %v", playlists, err)
		}
		if own, foreign := playlists[0], playlists[1]; !own.CanEdit || own.TrackCount != 3 || foreign.CanEdit || foreign.TrackCount != 4 || foreign.Owner != "Other" {
			t.Fatalf("unexpected playlists: %+v", playlists)
		}

		if err := client.ForgetLibrary(); err != nil {
			t.Fatal(err)
		}
		if _, known := loadCopy[[]domain.Playlist](client, "playlists-0"); known {
			t.Fatal("the library of a signed out user was kept")
		}
	})
}

func TestDevicesAreListedAndSwitched(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		spotify := &fakeSpotify{answers: map[string]string{
			"GET /me/player/devices": `{"devices":[{"id":"phone","name":"Phone","type":"Smartphone","is_active":true,"volume_percent":70},{"id":"tv","name":"TV","type":"TV","volume_percent":null}]}`,
			"PUT /me/player":         ``,
		}}
		client := newFakeClient(spotify.answer)
		devices, err := client.GetConnectDevices(t.Context())
		if err != nil || len(devices) != 2 || devices[0].Type != "smartphone" || devices[0].Volume != 70 || devices[1].Volume != 0 {
			t.Fatalf("got %+v, %v", devices, err)
		}
		if err := client.TransferPlayback(t.Context(), " tv "); err != nil {
			t.Fatal(err)
		}
		if last := spotify.requests[len(spotify.requests)-1]; last != `PUT /me/player {"device_ids":["tv"],"play":false}` {
			t.Fatalf("unexpected request: %s", last)
		}
		if err := client.TransferPlayback(t.Context(), " "); err == nil {
			t.Fatal("playback was sent nowhere")
		}
	})
}

func FuzzPathsOfOneEndpointShareTheQuota(f *testing.F) {
	f.Add("/playlists/37i9dQZF1DXcBWIGoYBM5M/items?offset=0")
	f.Add("/albums/4aawyAB9vmqN3uQ7FjRGTy")
	f.Add("/me/tracks?ids=1,2")
	f.Fuzz(func(t *testing.T, endpoint string) {
		path := throttlePath(endpoint)
		if strings.Contains(path, "?") {
			t.Fatalf("%q keeps its query: %q", endpoint, path)
		}
		if withQuery := throttlePath(path + "?limit=1"); withQuery != throttlePath(path) {
			t.Fatalf("the query of %q splits the quota: %q", endpoint, withQuery)
		}
	})
}
