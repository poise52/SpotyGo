package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSearchEmptyQueryNoHTTP(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	res, err := c.Search(context.Background(), "   ", 10)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 || len(res.Tracks) != 0 || len(res.Albums) != 0 || len(res.Artists) != 0 {
		t.Fatalf("unexpected search result: calls=%d res=%+v", calls.Load(), res)
	}
}

func TestSearchClampsLimitAndFiltersLocalTracks(t *testing.T) {
	var gotLimit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLimit = r.URL.Query().Get("limit")
		_, _ = w.Write([]byte(`{
			"tracks": {"items": [
				{"id":"t1","uri":"spotify:track:t1","name":"Real","is_local":false},
				{"id":"t2","uri":"spotify:local:t2","name":"Local","is_local":true},
				{"id":"t3","uri":"spotify:episode:t3","name":"Pod","is_local":false}
			]},
			"albums": {"items": [{"id":"a1","uri":"spotify:album:a1","name":"Alb"}]},
			"artists": {"items": [{"id":"ar1","uri":"spotify:artist:ar1","name":"Art"}]},
			"playlists": {"items": [null, {"id":"p1","uri":"spotify:playlist:p1","name":"Mix"}]}
		}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "me")
	res, err := c.Search(context.Background(), "rock", 50)
	if err != nil {
		t.Fatal(err)
	}
	if gotLimit != "10" {
		t.Fatalf("expected limit clamped to 10, got %q", gotLimit)
	}
	if len(res.Tracks) != 1 || res.Tracks[0].ID != "t1" {
		t.Fatalf("unexpected filtered tracks: %+v", res.Tracks)
	}
	if len(res.Albums) != 1 || len(res.Artists) != 1 || len(res.Playlists) != 1 {
		t.Fatalf("unexpected albums/artists: %+v", res)
	}
}
