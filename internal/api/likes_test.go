package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type likedStub struct {
	mu       sync.Mutex
	liked    []string
	hidden   int
	refuse   bool
	pages    int
	contains int
}

func (s *likedStub) answer(r *http.Request) (*http.Response, error) {
	time.Sleep(50 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refuse {
		return reply(http.StatusTooManyRequests, `{"error":{"reason":"QUOTA_EXCEEDED"}}`, "3600"), nil
	}

	query := r.URL.Query()
	var body any
	switch {
	case r.Method != http.MethodGet:
		return reply(http.StatusOK, "", ""), nil
	case strings.HasSuffix(r.URL.Path, "/contains"):
		uris := strings.Split(query.Get("uris"), ",")
		s.contains += len(uris)
		flags := make([]bool, len(uris))
		for i, uri := range uris {
			flags[i] = slices.Contains(s.liked, uri)
		}
		body = flags
	default:
		s.pages++
		offset, _ := strconv.Atoi(query.Get("offset"))
		items := []any{}
		for i := offset; i < min(offset+likedPageSize, len(s.liked)+s.hidden); i++ {
			if i < len(s.liked) {
				items = append(items, map[string]any{"track": map[string]any{"uri": s.liked[i]}})
			} else {
				items = append(items, map[string]any{"track": nil})
			}
		}
		body = map[string]any{"items": items, "total": len(s.liked) + s.hidden}
	}
	data, err := json.Marshal(body)
	return reply(http.StatusOK, string(data), ""), err
}

func (s *likedStub) spent() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pages, contains := s.pages, s.contains
	s.pages, s.contains = 0, 0
	return pages, contains
}

func trackURIs(count int) []string {
	uris := make([]string, count)
	for i := range uris {
		uris[i] = fmt.Sprintf("spotify:track:t%d", i)
	}
	return uris
}

func expectLiked(t *testing.T, c *Client, want map[string]bool) {
	t.Helper()
	uris := make([]string, 0, len(want))
	for uri := range want {
		uris = append(uris, uri)
	}
	got, err := c.GetLikedStates(t.Context(), uris)
	if err != nil {
		t.Fatal(err)
	}
	for uri, liked := range want {
		if state, known := got[uri]; !known || state != liked {
			t.Errorf("%s: got %v (known %v), want %v", uri, state, known, liked)
		}
	}
}

func TestLikedTracksAreLoadedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{liked: trackURIs(120), hidden: 3}
		c := newFakeClient(stub.answer)

		var group sync.WaitGroup
		for range 3 {
			group.Go(func() {
				expectLiked(t, c, map[string]bool{"spotify:track:t0": true, "spotify:track:t119": true, "spotify:track:x": false})
			})
		}
		group.Wait()
		if pages, contains := stub.spent(); pages != 3 || contains != 0 {
			t.Fatalf("spent %d pages and %d checks, want 3 pages", pages, contains)
		}

		restarted := newFakeClient(stub.answer)
		restarted.store = c.store
		expectLiked(t, restarted, map[string]bool{"spotify:track:t119": true, "spotify:track:x": false})
		if pages, contains := stub.spent(); pages != 1 || contains != 0 {
			t.Fatalf("spent %d pages and %d checks after a restart, want a single page", pages, contains)
		}
	})
}

func TestLikedTracksFollowOtherDevices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{liked: trackURIs(120)}
		c := newFakeClient(stub.answer)
		expectLiked(t, c, map[string]bool{"spotify:track:new": false, "spotify:track:t100": true})
		stub.spent()

		stub.liked = append([]string{"spotify:track:new"}, stub.liked...)
		time.Sleep(likedStateMaxAge)
		expectLiked(t, c, map[string]bool{"spotify:track:new": true, "spotify:track:t100": true})
		if pages, _ := stub.spent(); pages != 1 {
			t.Fatalf("an added track cost %d pages, want one", pages)
		}

		stub.liked = slices.DeleteFunc(stub.liked, func(uri string) bool { return uri == "spotify:track:t100" })
		time.Sleep(likedStateMaxAge)
		expectLiked(t, c, map[string]bool{"spotify:track:new": true, "spotify:track:t100": false})
	})
}

func TestOwnLikesAreRememberedWithoutRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{liked: trackURIs(60)}
		c := newFakeClient(stub.answer)
		expectLiked(t, c, map[string]bool{"spotify:track:mine": false})
		if err := c.SetLiked(t.Context(), "spotify:track:mine", true); err != nil {
			t.Fatal(err)
		}
		if err := c.SetLiked(t.Context(), "spotify:track:t5", false); err != nil {
			t.Fatal(err)
		}
		stub.refuse = true
		expectLiked(t, c, map[string]bool{"spotify:track:mine": true, "spotify:track:t5": false})
		time.Sleep(likedStateMaxAge)
		expectLiked(t, c, map[string]bool{"spotify:track:mine": true, "spotify:track:t5": false, "spotify:track:t6": true})
	})
}

func TestLikesWithoutSavedListReportQuota(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{refuse: true}
		c := newFakeClient(stub.answer)
		if _, err := c.GetLikedStates(t.Context(), trackURIs(2)); !isHTTPStatus(err, http.StatusTooManyRequests) {
			t.Fatalf("got %v, want the quota error", err)
		}
	})
}

func TestHugeLibraryIsCheckedTrackByTrack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{liked: trackURIs(likedIndexLimit + 1)}
		c := newFakeClient(stub.answer)
		for range 2 {
			expectLiked(t, c, map[string]bool{"spotify:track:t2500": true, "spotify:track:x": false})
		}
		if pages, contains := stub.spent(); pages != 1 || contains != 2 {
			t.Fatalf("spent %d pages and %d checks, want one of each track", pages, contains)
		}
	})
}
