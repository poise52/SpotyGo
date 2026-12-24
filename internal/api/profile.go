package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const profileRetryDelay = 5 * time.Minute

type meResponse struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

func (m meResponse) name() string {
	if name := strings.TrimSpace(m.DisplayName); name != "" {
		return name
	}
	return m.ID
}

func (a *AuthClient) fetchMe(ctx context.Context, token string) (*meResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.profileURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, domain.ErrNotAuthenticated
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, newAPIError(http.MethodGet, "/me", response{status: resp.StatusCode, header: resp.Header, body: body})
	}

	var profile meResponse
	if err := json.Unmarshal(body, &profile); err != nil {
		return nil, fmt.Errorf("decode profile: %w", err)
	}
	return &profile, nil
}

func (a *AuthClient) fetchCurrentProfile(ctx context.Context) (*meResponse, error) {
	token, err := a.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := a.fetchMe(ctx, token)
	if !errors.Is(err, domain.ErrNotAuthenticated) {
		return profile, err
	}
	if token, err = a.RefreshAccessToken(ctx, token); err != nil {
		return nil, err
	}
	return a.fetchMe(ctx, token)
}

func (a *AuthClient) applyProfile(session uint64, profile *meResponse) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != session {
		return false
	}
	a.token.UserID = profile.ID
	a.token.DisplayName = profile.name()
	a.persistLocked()
	return true
}

func (a *AuthClient) retryProfile(cause error) {
	ctx, stop := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.token.UserID != "" || !hasCredentials(a.token) {
		a.mu.Unlock()
		stop()
		return
	}
	a.stopRetryLocked()
	a.stopRetry = stop
	session := a.session
	a.mu.Unlock()

	go a.awaitProfile(ctx, session, cause)
}

func (a *AuthClient) stopRetryLocked() {
	if a.stopRetry != nil {
		a.stopRetry()
		a.stopRetry = nil
	}
}

func (a *AuthClient) awaitProfile(ctx context.Context, session uint64, cause error) {
	for {
		delay := a.retryDelay
		var refused *apiError
		if errors.As(cause, &refused) {
			delay = max(delay, refused.RetryAfter)
		}
		a.log.Warn("spotify profile is unavailable, will retry", "error", cause, "retry_in", delay)

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}

		profile, err := a.fetchCurrentProfile(ctx)
		if err == nil {
			if a.applyProfile(session, profile) {
				a.announce()
			}
			return
		}
		if ctx.Err() != nil || errors.Is(err, domain.ErrNotAuthenticated) {
			return
		}
		cause = err
	}
}

func isTemporary(err error) bool {
	var refused *apiError
	if errors.As(err, &refused) {
		return refused.Status == http.StatusTooManyRequests || refused.Status >= http.StatusInternalServerError
	}
	return !errors.Is(err, domain.ErrNotAuthenticated)
}
