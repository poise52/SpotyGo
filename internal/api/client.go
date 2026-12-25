package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"spotygo/internal/domain"
)

const spotifyWebAPIBase = "https://api.spotify.com/v1"

type apiError struct {
	Status  int
	Method  string
	Path    string
	Message string
	Reason  string

	RetryAfter time.Duration
}

func (e *apiError) Error() string {
	text := fmt.Sprintf("spotify api %s %s returned %d", e.Method, e.Path, e.Status)
	for _, detail := range []string{e.Message, e.Reason} {
		if detail != "" {
			text += ": " + detail
		}
	}
	if e.RetryAfter > 0 {
		text += fmt.Sprintf(", retry after %s", e.RetryAfter.Round(time.Second))
	}
	return text
}

func isHTTPStatus(err error, codes ...int) bool {
	var target *apiError
	if !errors.As(err, &target) {
		return false
	}
	for _, code := range codes {
		if target.Status == code {
			return true
		}
	}
	return false
}

type spotifyErrorEnvelope struct {
	Error struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Reason  string `json:"reason"`
	} `json:"error"`
}

func newAPIError(method, pathAndQuery string, resp response) *apiError {
	var parsed spotifyErrorEnvelope
	_ = json.Unmarshal(resp.body, &parsed)
	failure := &apiError{
		Status:  resp.status,
		Method:  method,
		Path:    pathAndQuery,
		Message: strings.TrimSpace(parsed.Error.Message),
		Reason:  parsed.Error.Reason,
	}
	if resp.status == http.StatusTooManyRequests {
		failure.RetryAfter = parseRetryAfter(resp.header)
	}
	return failure
}

type Client struct {
	log        *slog.Logger
	store      libraryStore
	auth       domain.AuthProvider
	httpClient *http.Client
	throttle   *throttle
	baseURL    string
	previewURL string
	previews   sync.Map
	lookups    *lookups
	saveMu     sync.Mutex

	mu        sync.RWMutex
	imageSize string

	likedMu    sync.RWMutex
	likedClock uint64
	likedReset uint64
	likedCache map[string]likedState
	likedIndex *likedIndex
	likedCheck chan struct{}
}

var _ domain.LibraryProvider = (*Client)(nil)

func NewClient(log *slog.Logger, auth domain.AuthProvider, store libraryStore) *Client {
	return &Client{
		log:        log,
		store:      store,
		auth:       auth,
		httpClient: newHTTPClient(),
		throttle:   newThrottle(),
		lookups:    newLookups(),
		baseURL:    spotifyWebAPIBase,
		previewURL: spotifyOEmbedURL,
		imageSize:  "medium",
		likedCache: make(map[string]likedState),
		likedCheck: make(chan struct{}, 1),
	}
}

func (c *Client) SetImageSize(size string) {
	c.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(size)) {
	case "small", "medium", "large":
		c.imageSize = strings.ToLower(strings.TrimSpace(size))
	case "default":
		c.imageSize = "medium"
	case "xlarge":
		c.imageSize = "large"
	default:
		c.imageSize = "medium"
	}
	c.mu.Unlock()
}

func (c *Client) ResetSession() {
	c.likedMu.Lock()
	c.likedClock++
	c.likedReset = c.likedClock
	clear(c.likedCache)
	c.likedIndex = nil
	c.likedMu.Unlock()
	c.lookups.reset()
	c.throttle.reset()
}

func (c *Client) currentImageSize() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.imageSize
}

func (c *Client) doJSON(ctx context.Context, method, pathAndQuery string, reqBody any, out any) error {
	var bodyBytes []byte
	if reqBody != nil {
		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyBytes = encoded
	}

	endpoint := pathAndQuery
	if !strings.HasPrefix(endpoint, "https://") && !strings.HasPrefix(endpoint, "http://") {
		base := c.baseURL
		if base == "" {
			base = spotifyWebAPIBase
		}
		endpoint = base + endpoint
	}

	limitPath := throttlePath(pathAndQuery)
	attempts, refreshed := 0, false
	for {
		token, err := c.auth.AccessToken(ctx)
		if err != nil {
			return err
		}

		header := http.Header{"Authorization": {"Bearer " + token}, "Accept": {"application/json"}}
		if bodyBytes != nil {
			header.Set("Content-Type", "application/json")
		}
		release, err := c.throttle.enter(ctx, method, limitPath)
		if err != nil {
			return err
		}
		resp, err := c.send(ctx, method, endpoint, header, bodyBytes)
		release()
		if err != nil {
			return fmt.Errorf("spotify api %s %s: %w", method, pathAndQuery, err)
		}

		if resp.status == http.StatusTooManyRequests {
			attempts++
			limited := newAPIError(method, pathAndQuery, resp)
			quota := limited.Reason == quotaExceeded
			c.throttle.pause(limitPath, limited.RetryAfter, quota)
			c.log.Warn("spotify api throttled",
				"method", method, "path", limitPath, "quota", quota, "retryAfter", limited.RetryAfter, "attempt", attempts)
			if attempts >= throttleAttempts {
				return limited
			}
			continue
		}

		if resp.status == http.StatusUnauthorized {
			if refreshed {
				return domain.ErrNotAuthenticated
			}
			refreshed = true
			if _, err := c.auth.RefreshAccessToken(ctx, token); err != nil {
				return err
			}
			continue
		}
		if resp.status < 200 || resp.status >= 300 {
			return newAPIError(method, pathAndQuery, resp)
		}

		if out == nil || len(resp.body) == 0 || resp.status == http.StatusNoContent {
			return nil
		}
		if err := json.Unmarshal(resp.body, out); err != nil {
			return fmt.Errorf("decode spotify api %s: %w", pathAndQuery, err)
		}
		return nil
	}
}
