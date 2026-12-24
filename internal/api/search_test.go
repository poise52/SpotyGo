package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

func TestSearchPlaylistsJoinsPagesInOrder(t *testing.T) {
	page := func(ids ...string) string {
		items := make([]string, len(ids))
		for i, id := range ids {
			items[i] = fmt.Sprintf(`{"id":%q,"uri":"spotify:playlist:%s","name":%q}`, id, id, id)
		}
		return `{"playlists":{"items":[null,` + strings.Join(items, ",") + `]}}`
	}
	answers := map[string]string{"0": page("a", "b"), "10": page("b", "c"), "20": page("d")}
	for name, tc := range map[string]struct {
		limit   int
		broken  string
		want    []string
		failure bool
	}{
		"all pages":          {limit: 30, want: []string{"a", "b", "c", "d"}},
		"one page":           {limit: 10, want: []string{"a", "b"}},
		"no more than asked": {limit: 3, want: []string{"a", "b"}},
		"a page is missing":  {limit: 30, broken: "10", want: []string{"a", "b", "d"}},
		"nothing answered":   {limit: 30, broken: "0 10 20", failure: true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				offset := query.Get("offset")
				if query.Get("type") != "playlist" || query.Get("limit") != "10" || query.Get("q") != "deep focus" {
					t.Errorf("unexpected request %s", r.URL)
				}
				if slices.Contains(strings.Fields(tc.broken), offset) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_, _ = io.WriteString(w, answers[offset])
			}))
			defer srv.Close()

			found, err := newTestClient(srv.URL, "me").SearchPlaylists(t.Context(), " deep focus ", tc.limit)
			if (err != nil) != tc.failure {
				t.Fatalf("unexpected error: %v", err)
			}
			ids := make([]string, len(found))
			for i, playlist := range found {
				ids[i] = playlist.ID
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("got %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestSearchPlaylistsNeedsQuery(t *testing.T) {
	found, err := newTestClient("http://127.0.0.1:0", "me").SearchPlaylists(t.Context(), "  ", 10)
	if err != nil || found == nil || len(found) != 0 {
		t.Fatalf("got %v, %v", found, err)
	}
}
