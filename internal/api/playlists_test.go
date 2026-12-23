package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"spotygo/internal/domain"
)

const (
	editorialID = "37i9dQZF1DXcBWIGoYBM5M"
	sharedID    = "0123456789abcdefghijkl"
)

func newPlaylistClient(t *testing.T, previews *atomic.Int32) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oembed":
			previews.Add(1)
			if r.Header.Get("Authorization") != "" {
				t.Error("access token leaked to the preview endpoint")
			}
			if !strings.Contains(r.URL.Query().Get("url"), editorialID) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, `{"title":"Fresh title","thumbnail_url":"https://img/cover"}`)
		case r.URL.Path == "/playlists/"+sharedID:
			_, _ = io.WriteString(w, `{"id":"`+sharedID+`","uri":"spotify:playlist:`+sharedID+`","name":"Shared","owner":{"id":"friend"},"items":{"total":7}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	client := newTestClient(srv.URL, "me")
	client.previewURL = srv.URL + "/oembed"
	return client
}

func TestGetPlaylistFallsBackToPreviewForEditorial(t *testing.T) {
	var previews atomic.Int32
	client := newPlaylistClient(t, &previews)

	shared, err := client.GetPlaylist(context.Background(), "spotify:playlist:"+sharedID)
	if err != nil || shared.Name != "Shared" || shared.TrackCount != 7 || shared.CanEdit || previews.Load() != 0 {
		t.Fatalf("unexpected shared playlist %+v, err %v", shared, err)
	}

	editorial, err := client.GetPlaylist(context.Background(), "spotify:playlist:"+editorialID)
	if err != nil || editorial.Name != "Fresh title" || editorial.URI != "spotify:playlist:"+editorialID || editorial.ImageURL == "" {
		t.Fatalf("unexpected editorial playlist %+v, err %v", editorial, err)
	}

	if _, err := client.GetPlaylist(context.Background(), "spotify:playlist:../me"); !errors.Is(err, domain.ErrInvalidURI) {
		t.Fatalf("expected ErrInvalidURI, got %v", err)
	}
}

func TestGetFeaturedPlaylistsKeepsNamesAndCachesPreviews(t *testing.T) {
	var previews atomic.Int32
	client := newPlaylistClient(t, &previews)

	list, err := client.GetFeaturedPlaylists(context.Background())
	if err != nil || len(list) != len(featuredPlaylists) {
		t.Fatalf("unexpected list %+v, err %v", list, err)
	}
	if list[0].Name != "Fresh title" || list[1].Name != featuredPlaylists[1].Name || list[1].URI == "" {
		t.Fatalf("unexpected names %+v", list[:2])
	}

	previews.Store(0)
	if _, err := client.GetFeaturedPlaylists(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := int(previews.Load()); got != len(featuredPlaylists)-1 {
		t.Fatalf("expected cached preview to be reused, got %d requests", got)
	}
}
