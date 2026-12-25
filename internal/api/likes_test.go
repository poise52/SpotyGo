package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"spotygo/internal/domain"
	"spotygo/internal/storage"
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

func (s *likedStub) unlike(uri string) {
	s.mu.Lock()
	s.liked = slices.DeleteFunc(slices.Clone(s.liked), func(known string) bool { return known == uri })
	s.mu.Unlock()
}

func TestUnlikeWhileTheListLoadsKeepsItTrue(t *testing.T) {
	for name, unlike := range map[string]func(*testing.T, *Client, *likedStub){
		"here": func(t *testing.T, c *Client, _ *likedStub) {
			if err := c.SetLiked(t.Context(), "spotify:track:t3", false); err != nil {
				t.Error(err)
			}
		},
		"on another device": func(_ *testing.T, _ *Client, stub *likedStub) { stub.unlike("spotify:track:t3") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stub := &likedStub{liked: trackURIs(220)}
				c := newFakeClient(func(r *http.Request) (*http.Response, error) {
					if r.Method == http.MethodDelete {
						stub.unlike(r.URL.Query().Get("uris"))
					}
					return stub.answer(r)
				})
				time.AfterFunc(110*time.Millisecond, func() { unlike(t, c, stub) })
				rest := map[string]bool{"spotify:track:t99": true, "spotify:track:t100": true, "spotify:track:t101": true, "spotify:track:t219": true}
				expectLiked(t, c, rest)

				time.Sleep(2 * likedStateMaxAge)
				rest["spotify:track:t3"] = false
				expectLiked(t, c, rest)
				restarted := newFakeClient(stub.answer)
				restarted.store = c.store
				expectLiked(t, restarted, rest)
			})
		})
	}
}

func TestLatePageDoesNotReturnTheLike(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &likedStub{liked: trackURIs(3)}
		c := newFakeClient(func(r *http.Request) (*http.Response, error) {
			answer, err := stub.answer(r)
			if r.Method == http.MethodGet {
				time.Sleep(time.Second)
			}
			return answer, err
		})
		go func() { _, _ = c.GetLikedTracks(t.Context(), 0, 50) }()
		time.Sleep(100 * time.Millisecond)
		if err := c.SetLiked(t.Context(), "spotify:track:t1", false); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		known, _ := c.recallLiked([]string{"spotify:track:t0", "spotify:track:t1"})
		if !known["spotify:track:t0"] || known["spotify:track:t1"] {
			t.Fatalf("a page asked before the unlike overruled it: %v", known)
		}
	})
}

func TestLikesOfThePreviousUserAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := &likedStub{liked: trackURIs(1)}
		auth := NewAuthClient(slog.New(slog.DiscardHandler), &memoryStore{}, nil)
		c := NewClient(slog.New(slog.DiscardHandler), auth, newMemoryLibrary())
		c.httpClient = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") == "Bearer second" {
				return (&likedStub{}).answer(r)
			}
			answer, err := slow.answer(r)
			time.Sleep(5 * time.Second)
			return answer, err
		})}
		auth.Observe(func(domain.AuthStatus) { c.ResetSession() })
		signIn := func(user string) {
			auth.openSession(storage.OAuthToken{ClientID: "cid", AccessToken: user, UserID: user, ExpiresAt: time.Now().Add(time.Hour).Unix()})
		}

		signIn("first")
		go func() { _, _ = c.GetLikedTracks(t.Context(), 0, 50) }()
		go func() { _, _ = c.GetLikedStates(t.Context(), []string{"spotify:track:t0"}) }()
		time.Sleep(time.Second)
		if err := auth.Logout(t.Context()); err != nil {
			t.Fatal(err)
		}
		signIn("second")
		time.Sleep(10 * time.Second)
		expectLiked(t, c, map[string]bool{"spotify:track:t0": false})
	})
}
