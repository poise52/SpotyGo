package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type libraryStub struct {
	mu        sync.Mutex
	requested []string
	limit     int
}

func (s *libraryStub) answer(r *http.Request) (*http.Response, error) {
	time.Sleep(50 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	uris := strings.Split(r.URL.Query().Get("uris"), ",")
	if s.limit > 0 && len(s.requested)+len(uris) > s.limit {
		return reply(http.StatusTooManyRequests, `{"error":{"reason":"QUOTA_EXCEEDED"}}`, "3600"), nil
	}
	s.requested = append(s.requested, uris...)
	flags := make([]bool, len(uris))
	for i := range flags {
		flags[i] = true
	}
	body, err := json.Marshal(flags)
	return reply(http.StatusOK, string(body), ""), err
}

func trackURIs(count int) []string {
	uris := make([]string, count)
	for i := range uris {
		uris[i] = fmt.Sprintf("spotify:track:t%d", i)
	}
	return uris
}

func TestLikedStatesAreAskedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &libraryStub{}
		c := newFakeClient(stub.answer)
		uris := trackURIs(20)

		var group sync.WaitGroup
		for range 3 {
			group.Go(func() {
				if states, err := c.GetLikedStates(t.Context(), uris); err != nil || len(states) != 20 {
					t.Errorf("got %d states, %v", len(states), err)
				}
			})
		}
		group.Wait()
		if len(stub.requested) != 20 {
			t.Fatalf("asked for %d tracks, want each of the 20 once", len(stub.requested))
		}

		time.Sleep(likedStateMaxAge)
		if _, err := c.GetLikedStates(t.Context(), uris[:1]); err != nil {
			t.Fatal(err)
		}
		if len(stub.requested) != 21 {
			t.Fatal("an outdated state was not checked again")
		}
	})
}

func TestLikedStatesSurviveQuota(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &libraryStub{limit: 20}
		c := newFakeClient(stub.answer)

		states, err := c.GetLikedStates(t.Context(), trackURIs(30))
		if err != nil || len(states) != 20 {
			t.Fatalf("want the 20 states received before the quota, got %d, %v", len(states), err)
		}
		if _, err := c.GetLikedStates(t.Context(), trackURIs(30)[20:]); !isHTTPStatus(err, http.StatusTooManyRequests) {
			t.Fatalf("want the quota error when nothing is known, got %v", err)
		}
	})
}
