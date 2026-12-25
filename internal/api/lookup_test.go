package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
)

func artistTransport(requests *atomic.Int32) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		time.Sleep(100 * time.Millisecond)
		path := strings.TrimPrefix(r.URL.Path, "/v1")
		switch {
		case path == "/artists/art":
			return reply(http.StatusOK, `{"id":"art","uri":"spotify:artist:art","name":"Artist"}`, ""), nil
		case path == "/artists/art/albums":
			albums := make([]string, 6)
			for i := range albums {
				albums[i] = fmt.Sprintf(`{"id":"al%d","uri":"spotify:album:al%d","name":"Album %d"}`, i, i, i)
			}
			return reply(http.StatusOK, `{"items":[`+strings.Join(albums, ",")+`]}`, ""), nil
		case path == "/search":
			return reply(http.StatusOK, `{"tracks":{"items":[
				{"id":"hit","uri":"spotify:track:hit","name":"Hit","artists":[{"id":"art"}]},
				{"id":"cover","uri":"spotify:track:cover","name":"Cover","artists":[{"id":"other"}]}]}}`, ""), nil
		}
		id := strings.Split(path, "/")[2]
		return reply(http.StatusOK, fmt.Sprintf(`{"total":1,"items":[{"id":"%s","uri":"spotify:track:%s","name":"Song of %s"}]}`, id, id, id), ""), nil
	}
}

func TestArtistPageAsksForEverythingOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		c := newFakeClient(artistTransport(&requests))
		open := func() domain.TrackPage {
			var wg sync.WaitGroup
			var page domain.TrackPage
			var failures [3]error
			wg.Go(func() { page, failures[0] = c.GetArtistTracks(t.Context(), "spotify:artist:art", 0, 50) })
			wg.Go(func() { _, failures[1] = c.GetArtist(t.Context(), "spotify:artist:art") })
			wg.Go(func() { _, failures[2] = c.GetArtistAlbums(t.Context(), "spotify:artist:art", 10) })
			wg.Wait()
			if err := errors.Join(failures[:]...); err != nil {
				t.Fatal(err)
			}
			return page
		}

		page := open()
		if got := requests.Load(); got != 7 {
			t.Fatalf("opening an artist cost %d requests, want 7", got)
		}
		want := "[spotify:track:hit spotify:track:al0 spotify:track:al1 spotify:track:al2 spotify:track:al3 spotify:track:cover]"
		if got := fmt.Sprint(pageURIs(page)); got != want || page.Total != 6 {
			t.Fatalf("artist tracks %s of %d, want %s", got, page.Total, want)
		}
		open()
		if got := requests.Load(); got != 7 {
			t.Fatalf("returning to the artist cost %d more requests", got-7)
		}
		time.Sleep(lookupMaxAge)
		open()
		if got := requests.Load(); got != 14 {
			t.Fatalf("an old copy was kept: %d requests", got)
		}
	})
}

func pageURIs(page domain.TrackPage) []string {
	uris := make([]string, len(page.Items))
	for i, track := range page.Items {
		uris[i] = track.URI
	}
	return uris
}

func TestArtistFailureIsNotAnEmptyArtist(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		healthy, refused := artistTransport(&requests), true
		c := newFakeClient(func(r *http.Request) (*http.Response, error) {
			if refused && !strings.HasSuffix(r.URL.Path, "/artists/art") {
				return reply(http.StatusForbidden, `{"error":{"status":403,"message":"Forbidden"}}`, ""), nil
			}
			return healthy(r)
		})
		if page, err := c.GetArtistTracks(t.Context(), "spotify:artist:art", 0, 50); !isHTTPStatus(err, http.StatusForbidden) {
			t.Fatalf("a refused artist looks like one with %d tracks: %v", page.Total, err)
		}
		refused = false
		if page, err := c.GetArtistTracks(t.Context(), "spotify:artist:art", 0, 50); err != nil || page.Total != 6 {
			t.Fatalf("the refusal was remembered: %d tracks, %v", page.Total, err)
		}
	})
}

func TestNextAlbumPageCostsOneRequest(t *testing.T) {
	var requests atomic.Int32
	c := newFakeClient(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		track := `{"id":"a","uri":"spotify:track:a","name":"A"}`
		if strings.HasSuffix(r.URL.Path, "/tracks") {
			return reply(http.StatusOK, `{"total":60,"items":[`+track+`]}`, ""), nil
		}
		return reply(http.StatusOK, `{"id":"al","uri":"spotify:album:al","name":"Album","tracks":{"total":60,"items":[`+track+`]}}`, ""), nil
	})
	for i, offset := range []int{0, 50} {
		page, err := c.GetAlbumTracks(t.Context(), "spotify:album:al", offset, 50)
		if err != nil || page.Total != 60 || page.Items[0].Album.Name != "Album" {
			t.Fatalf("page at %d: %+v, %v", offset, page, err)
		}
		if got := requests.Load(); int(got) != i+1 {
			t.Fatalf("%d requests for %d pages", got, i+1)
		}
	}
}

func TestLookupsStaySmall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		known, loads := newLookups(), 0
		load := func() (any, error) { loads++; return loads, nil }
		for i := range 3 * lookupLimit {
			<-known.claim(fmt.Sprint(i), load).done
			time.Sleep(time.Second)
		}
		if len(known.items) > lookupLimit {
			t.Fatalf("%d answers are kept", len(known.items))
		}
		before := loads
		<-known.claim(fmt.Sprint(3*lookupLimit-1), load).done
		<-known.claim("0", load).done
		if loads != before+1 {
			t.Fatalf("the newest answer must stay and the oldest must go: %d loads", loads-before)
		}
	})
}
