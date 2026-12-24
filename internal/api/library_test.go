package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"spotygo/internal/domain"
)

func TestGetPlaylistTracksReadsItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlists/p1/items":
			_, _ = w.Write([]byte(`{"total":2,"items":[
				{"item":{"id":"t1","uri":"spotify:track:t1","name":"ViaItem"}},
				{"track":true,"item":{"id":"t2","uri":"spotify:track:t2","name":"WithFlag"}}
			]}`))
		case "/playlists/p3/items":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"status":403,"message":"Forbidden"}}`))
		case "/playlists/p3/tracks":
			t.Fatal("must not fall back to /tracks on 403")
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	page, err := c.GetPlaylistTracks(context.Background(), "spotify:playlist:p1", 0, 50)
	if err != nil || len(page.Items) != 2 || page.Items[0].Name != "ViaItem" || page.Items[1].Name != "WithFlag" {
		t.Fatalf("unexpected p1 page: err=%v page=%+v", err, page)
	}

	_, err = c.GetPlaylistTracks(context.Background(), "p3", 0, 50)
	if !isHTTPStatus(err, http.StatusForbidden) {
		t.Fatalf("expected 403 error, got %v", err)
	}
}

func TestPlaylistMutationsItemsAnd404Fallback(t *testing.T) {
	var seen []string
	var deleteBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		raw, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/playlists/p1/items":
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete && r.URL.Path == "/playlists/p1/items":
			deleteBody = string(raw)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/playlists/p2/items":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/playlists/p2/tracks":
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete && r.URL.Path == "/playlists/p2/items":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete && r.URL.Path == "/playlists/p2/tracks":
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	if err := c.AddTrackToPlaylist(context.Background(), "spotify:playlist:p1", "spotify:track:t1"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTrackFromPlaylist(context.Background(), "spotify:playlist:p1", "spotify:track:t1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deleteBody, `"items"`) {
		t.Fatalf("expected items payload on DELETE /items, got %s", deleteBody)
	}
	if err := c.AddTrackToPlaylist(context.Background(), "p2", "spotify:track:t2"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTrackFromPlaylist(context.Background(), "p2", "spotify:track:t2"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 6 {
		t.Fatalf("expected 6 requests including 404 fallbacks, got %v", seen)
	}
}

func TestGetLikedStatesFallbackChain(t *testing.T) {
	var urisBatchCount int
	srvPrimary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me/library/contains" {
			uris := strings.Split(r.URL.Query().Get("uris"), ",")
			urisBatchCount++
			flags := make([]bool, len(uris))
			for i := range flags {
				flags[i] = i%2 == 0
			}
			_ = json.NewEncoder(w).Encode(flags)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srvPrimary.Close()

	c := newTestClient(srvPrimary.URL, "me")
	input := make([]string, 25)
	for i := range input {
		input[i] = fmt.Sprintf("spotify:track:t%d", i)
	}
	res, err := c.GetLikedStates(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if urisBatchCount != 2 || !res["spotify:track:t0"] || res["spotify:track:t1"] {
		t.Fatalf("unexpected primary liked states: batches=%d res=%v", urisBatchCount, res)
	}

	srvLegacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/me/library/contains":
			w.WriteHeader(http.StatusForbidden)
		case "/me/tracks/contains":
			_, _ = w.Write([]byte(`[true,false]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srvLegacy.Close()

	c2 := newTestClient(srvLegacy.URL, "me")
	res2, err := c2.GetLikedStates(context.Background(), []string{"spotify:track:a", "spotify:track:b"})
	if err != nil || !res2["spotify:track:a"] || res2["spotify:track:b"] {
		t.Fatalf("unexpected legacy fallback result: err=%v res=%v", err, res2)
	}

	srvCache := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/me/library/contains", "/me/tracks/contains":
			w.WriteHeader(http.StatusForbidden)
		case "/me/tracks":
			_, _ = w.Write([]byte(`{"total":1,"items":[{"track":{"id":"saved1","uri":"spotify:track:saved1","name":"Saved"}}]}`))
		}
	}))
	defer srvCache.Close()

	c3 := newTestClient(srvCache.URL, "me")
	res3, err := c3.GetLikedStates(context.Background(), []string{"spotify:track:saved1", "spotify:track:other"})
	if err != nil || !res3["spotify:track:saved1"] || res3["spotify:track:other"] {
		t.Fatalf("unexpected cache fallback result: err=%v res=%v", err, res3)
	}
}

func TestSetLikedQueryParamAndFallback(t *testing.T) {
	var bodyLen int
	var queryURI string
	var legacyCalled atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodyLen = len(raw)
		if r.URL.Path == "/me/library" && r.Method == http.MethodPut {
			queryURI = r.URL.Query().Get("uris")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/me/library" && r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/me/tracks" && r.Method == http.MethodDelete && r.URL.Query().Get("ids") == "t1" {
			legacyCalled.Store(true)
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	if err := c.SetLiked(context.Background(), "spotify:track:t1", true); err != nil {
		t.Fatal(err)
	}
	if bodyLen != 0 || queryURI != "spotify:track:t1" || !c.likedCache["spotify:track:t1"].liked {
		t.Fatalf("unexpected PUT /me/library: bodyLen=%d query=%q", bodyLen, queryURI)
	}

	if err := c.SetLiked(context.Background(), "spotify:track:t1", false); err != nil {
		t.Fatal(err)
	}
	if !legacyCalled.Load() || c.likedCache["spotify:track:t1"].liked {
		t.Fatalf("expected legacy fallback and cache clear")
	}
}

func TestArtistEndpointsAvoidTopTracks(t *testing.T) {
	var topTracksHit atomic.Bool
	var albumLimit string
	var searchLimit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "top-tracks") {
			topTracksHit.Store(true)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/artists/art1":
			_, _ = w.Write([]byte(`{"id":"art1","uri":"spotify:artist:art1","name":"Daft Punk"}`))
		case "/artists/art1/albums":
			albumLimit = r.URL.Query().Get("limit")
			_, _ = w.Write([]byte(`{"items":[
				{"id":"alb1","uri":"spotify:album:alb1","name":"Discovery","release_date":"2001-03-12"},
				{"id":"alb2","uri":"spotify:album:alb2","name":"discovery","release_date":"2001-01-01"}
			]}`))
		case "/search":
			searchLimit = r.URL.Query().Get("limit")
			_, _ = w.Write([]byte(`{"tracks":{"items":[
				{"id":"s1","uri":"spotify:track:s1","name":"One More Time","artists":[{"id":"art1","name":"Daft Punk"}]}
			]}}`))
		case "/albums/alb1/tracks":
			_, _ = w.Write([]byte(`{"items":[
				{"id":"s1","uri":"spotify:track:s1","name":"One More Time"},
				{"id":"a1","uri":"spotify:track:a1","name":"Aerodynamic"}
			]}`))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	albums, err := c.GetArtistAlbums(context.Background(), "spotify:artist:art1", 25)
	if err != nil {
		t.Fatal(err)
	}
	if albumLimit != "10" || len(albums) != 1 {
		t.Fatalf("expected limit=10 and deduped 1 album, got limit=%s albums=%+v", albumLimit, albums)
	}

	page, err := c.GetArtistTracks(context.Background(), "spotify:artist:art1", 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if topTracksHit.Load() {
		t.Fatal("must never call removed /top-tracks endpoint")
	}
	if searchLimit != "10" || len(page.Items) != 2 {
		t.Fatalf("expected search limit=10 and 2 deduped tracks, got limit=%s items=%+v", searchLimit, page.Items)
	}
}

func TestStartPlaybackAndPlayerControls(t *testing.T) {
	var playBodies []map[string]any
	var playQueries []string
	var lastMethods []string
	var firstPlay atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethods = append(lastMethods, r.Method+" "+r.URL.RequestURI())
		switch r.URL.Path {
		case "/me/player/play":
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			playBodies = append(playBodies, body)
			playQueries = append(playQueries, r.URL.RawQuery)
			if firstPlay.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/me/player/devices":
			_, _ = w.Write([]byte(`{"devices":[{"id":"dev1","name":"SpotyGo","type":"computer","is_active":false}]}`))
		case "/me/player/volume", "/me/player/shuffle", "/me/player/repeat", "/me/player/next", "/me/player/previous":
			w.WriteHeader(http.StatusNoContent)
		case "/me/player/queue":
			w.WriteHeader(http.StatusNoContent)
		case "/tracks":
			_, _ = w.Write([]byte(`{"tracks":[{"id":"q1","uri":"spotify:track:q1","name":"Song"},null]}`))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	ctx := context.Background()

	request := domain.PlaybackRequest{
		TrackURIs: []string{"spotify:track:t1", "spotify:track:t2"},
		OffsetURI: "spotify:track:t2",
		DeviceID:  "dev1",
	}
	if err := c.StartPlayback(ctx, request); !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Fatalf("expected device error, got %v", err)
	}
	if err := c.StartPlayback(ctx, request); err != nil {
		t.Fatal(err)
	}
	if len(playBodies) != 2 || playQueries[1] != "device_id=dev1" {
		t.Fatalf("unexpected play requests: queries=%v bodies=%v", playQueries, playBodies)
	}

	if err := c.StartPlayback(ctx, domain.PlaybackRequest{ContextURI: "spotify:playlist:pl1"}); err != nil {
		t.Fatal(err)
	}
	if playBodies[2]["context_uri"] != "spotify:playlist:pl1" || playQueries[2] != "" {
		t.Fatalf("unexpected context request: %+v", playBodies[2])
	}

	if err := c.SetVolume(ctx, 120); err != nil {
		t.Fatal(err)
	}
	if err := c.SetShuffle(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetRepeat(ctx, domain.RepeatTrack); err != nil {
		t.Fatal(err)
	}
	if err := c.SkipNext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.SkipPrev(ctx); err != nil {
		t.Fatal(err)
	}

	if err := c.QueueTrack(ctx, "spotify:track:q1"); err != nil {
		t.Fatal(err)
	}
	tracks, err := c.GetTracks(ctx, []string{"q1", "gone"})
	if err != nil || len(tracks) != 1 || tracks[0].Name != "Song" {
		t.Fatalf("unexpected tracks: err=%v tracks=%+v", err, tracks)
	}

	joined := strings.Join(lastMethods, "\n")
	for _, want := range []string{
		"PUT /me/player/volume?volume_percent=100",
		"PUT /me/player/shuffle?state=true",
		"PUT /me/player/repeat?state=track",
		"POST /me/player/next",
		"POST /me/player/previous",
		"POST /me/player/queue?uri=spotify%3Atrack%3Aq1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing call %q in %s", want, joined)
		}
	}
}

func TestGetLibraryArtistsFollowsCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") == "" {
			_, _ = w.Write([]byte(`{"artists":{"items":[{"id":"a1","uri":"spotify:artist:a1","name":"One"}],"cursors":{"after":"a1"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"artists":{"items":[{"id":"a2","uri":"spotify:artist:a2","name":"Two"}],"cursors":{"after":null}}}`))
	}))
	defer srv.Close()

	artists, err := newTestClient(srv.URL, "me").GetLibraryArtists(context.Background(), 0, 50)
	if err != nil || len(artists) != 2 || artists[1].Name != "Two" {
		t.Fatalf("unexpected artists: err=%v artists=%+v", err, artists)
	}
}
