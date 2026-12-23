package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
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
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("spotify api %s %s returned %d: %s", e.Method, e.Path, e.Status, e.Message)
	}
	return fmt.Sprintf("spotify api %s %s returned %d", e.Method, e.Path, e.Status)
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
	} `json:"error"`
}

type Client struct {
	auth       domain.AuthProvider
	httpClient *http.Client
	baseURL    string
	previewURL string
	previews   sync.Map

	mu        sync.RWMutex
	imageSize string

	likedMu     sync.RWMutex
	likedCache  map[string]bool
	likedWarmed bool
}

var _ domain.LibraryProvider = (*Client)(nil)

func NewClient(auth domain.AuthProvider) *Client {
	return &Client{
		auth:       auth,
		httpClient: &http.Client{Timeout: 12 * time.Second},
		baseURL:    spotifyWebAPIBase,
		previewURL: spotifyOEmbedURL,
		imageSize:  "medium",
		likedCache: make(map[string]bool),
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
	clear(c.likedCache)
	c.likedWarmed = false
	c.likedMu.Unlock()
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

	throttled, refreshed := false, false
	for {
		token, err := c.auth.AccessToken(ctx)
		if err != nil {
			return err
		}

		var reader io.Reader
		if bodyBytes != nil {
			reader = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("spotify api %s %s: %w", method, pathAndQuery, err)
		}

		if resp.StatusCode == http.StatusTooManyRequests && !throttled {
			throttled = true
			retryAfter, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			_ = resp.Body.Close()
			if retryAfter <= 0 || retryAfter > 2 {
				retryAfter = 1
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(retryAfter) * time.Second):
				continue
			}
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return readErr
		}

		if resp.StatusCode == http.StatusUnauthorized {
			if refreshed {
				return domain.ErrNotAuthenticated
			}
			refreshed = true
			if _, err := c.auth.RefreshAccessToken(ctx, token); err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			var parsed spotifyErrorEnvelope
			_ = json.Unmarshal(data, &parsed)
			return &apiError{
				Status:  resp.StatusCode,
				Method:  method,
				Path:    pathAndQuery,
				Message: strings.TrimSpace(parsed.Error.Message),
			}
		}

		if out == nil || len(data) == 0 || resp.StatusCode == http.StatusNoContent {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode spotify api %s: %w", pathAndQuery, err)
		}
		return nil
	}
}
