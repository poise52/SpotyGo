package api

import (
	"context"
	"errors"
	"net/url"
	"time"

	"spotygo/internal/domain"
	"spotygo/internal/storage"
)

const tokenExpiryMargin = 60

type tokenRefresh struct {
	session     uint64
	done        chan struct{}
	accessToken string
	err         error
}

type tokenStore interface {
	Load() (storage.OAuthToken, error)
	Save(token storage.OAuthToken) error
	Clear() error
}

func (a *AuthClient) Observe(observer func(domain.AuthStatus)) {
	a.mu.Lock()
	a.observer = observer
	a.mu.Unlock()
}

func (a *AuthClient) RestoreSession(ctx context.Context) (domain.AuthStatus, error) {
	saved, err := a.store.Load()
	if err != nil {
		return domain.AuthStatus{}, err
	}
	if !hasCredentials(saved) {
		return domain.AuthStatus{}, nil
	}

	a.mu.Lock()
	if a.session != 0 {
		a.mu.Unlock()
		return a.AuthStatus(), nil
	}
	a.session++
	session := a.session
	a.token = saved
	a.mu.Unlock()

	profile, err := a.fetchCurrentProfile(ctx)
	if errors.Is(err, domain.ErrNotAuthenticated) {
		return a.AuthStatus(), nil
	}

	if err == nil {
		if !a.applyProfile(session, profile) {
			return a.AuthStatus(), nil
		}
		return a.announce(), nil
	}
	a.retryProfile(err)
	return a.announce(), err
}

func (a *AuthClient) Logout(context.Context) error {
	a.mu.Lock()
	err := a.closeSessionLocked()
	a.mu.Unlock()
	a.announce()
	return err
}

func (a *AuthClient) AuthStatus() domain.AuthStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !hasCredentials(a.token) {
		return domain.AuthStatus{}
	}
	return domain.AuthStatus{
		Authenticated: true,
		Username:      a.token.UserID,
		DisplayName:   a.token.DisplayName,
	}
}

func (a *AuthClient) AccessToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	if a.unsaved {
		a.persistLocked()
	}
	current := a.token
	a.mu.Unlock()

	if isFresh(current) {
		return current.AccessToken, nil
	}
	return a.RefreshAccessToken(ctx, current.AccessToken)
}

func (a *AuthClient) RefreshAccessToken(ctx context.Context, rejected string) (string, error) {
	a.mu.Lock()
	if isFresh(a.token) && a.token.AccessToken != rejected {
		defer a.mu.Unlock()
		return a.token.AccessToken, nil
	}
	current := a.refresh
	if current == nil || current.session != a.session {
		current = &tokenRefresh{session: a.session, done: make(chan struct{})}
		a.refresh = current
		go a.completeRefresh(current, a.token)
	}
	a.mu.Unlock()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-current.done:
		return current.accessToken, current.err
	}
}

func (a *AuthClient) completeRefresh(current *tokenRefresh, known storage.OAuthToken) {
	defer close(current.done)
	current.accessToken, current.err = a.renewToken(current.session, known)
	if errors.Is(current.err, domain.ErrNotAuthenticated) {
		a.expireSession(current.session)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.refresh == current {
		a.refresh = nil
	}
}

func (a *AuthClient) renewToken(session uint64, known storage.OAuthToken) (string, error) {
	if known.RefreshToken == "" || known.ClientID == "" {
		return "", domain.ErrNotAuthenticated
	}
	tok, err := a.exchangeToken(context.Background(), url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {known.RefreshToken},
		"client_id":     {known.ClientID},
	})
	if err != nil {
		return "", err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != session {
		return "", domain.ErrNotAuthenticated
	}
	a.token.AccessToken = tok.AccessToken
	if tok.RefreshToken != "" {
		a.token.RefreshToken = tok.RefreshToken
	}
	a.token.ExpiresAt = time.Now().Unix() + tok.ExpiresIn
	a.persistLocked()
	return a.token.AccessToken, nil
}

func (a *AuthClient) openSession(token storage.OAuthToken) domain.AuthStatus {
	a.mu.Lock()
	a.stopRetryLocked()
	a.session++
	a.token = token
	a.persistLocked()
	a.mu.Unlock()
	return a.announce()
}

func (a *AuthClient) expireSession(session uint64) {
	a.mu.Lock()
	if a.session != session || !hasCredentials(a.token) {
		a.mu.Unlock()
		return
	}
	if err := a.closeSessionLocked(); err != nil {
		a.log.Warn("clear expired oauth session failed", "error", err)
	}
	a.mu.Unlock()
	a.announce()
}

func (a *AuthClient) closeSessionLocked() error {
	a.stopRetryLocked()
	a.session++
	a.token = storage.OAuthToken{}
	a.unsaved = false
	return a.store.Clear()
}

func (a *AuthClient) persistLocked() {
	err := a.store.Save(a.token)
	if err != nil && !a.unsaved {
		a.log.Warn("save oauth token failed, will retry", "error", err)
	}
	a.unsaved = err != nil
}

func (a *AuthClient) announce() domain.AuthStatus {
	status := a.AuthStatus()
	a.mu.Lock()
	observer := a.observer
	a.mu.Unlock()
	if observer != nil {
		observer(status)
	}
	if a.bus != nil {
		a.bus.Emit(domain.EventAuthChanged, status)
	}
	return status
}

func hasCredentials(token storage.OAuthToken) bool {
	return token.AccessToken != "" || token.RefreshToken != ""
}

func isFresh(token storage.OAuthToken) bool {
	return token.AccessToken != "" && time.Now().Unix() < token.ExpiresAt-tokenExpiryMargin
}
