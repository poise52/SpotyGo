package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"spotygo/internal/domain"
	"spotygo/internal/storage"
)

const (
	spotifyAuthorizeURL = "https://accounts.spotify.com/authorize"
	spotifyTokenURL     = "https://accounts.spotify.com/api/token"
	spotifyMeURL        = "https://api.spotify.com/v1/me"
	spotifyScopes       = "user-read-private user-library-read user-library-modify playlist-read-private playlist-read-collaborative playlist-modify-public playlist-modify-private user-read-playback-state user-modify-playback-state user-read-currently-playing user-follow-read user-read-recently-played user-top-read"
)

type AuthClient struct {
	log        *slog.Logger
	store      tokenStore
	bus        domain.EventBus
	httpClient *http.Client
	tokenURL   string
	profileURL string

	mu              sync.Mutex
	refreshMu       sync.Mutex
	token           storage.OAuthToken
	session         uint64
	unsaved         bool
	observer        func(domain.AuthStatus)
	openURL         func(string) error
	defaultClientID string
	redirectPort    int
}

var _ domain.AuthProvider = (*AuthClient)(nil)

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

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

type pkceCallback struct {
	code  string
	state string
	err   string
}

func NewAuthClient(log *slog.Logger, store tokenStore, bus domain.EventBus) *AuthClient {
	return &AuthClient{
		log:          log,
		tokenURL:     spotifyTokenURL,
		profileURL:   spotifyMeURL,
		store:        store,
		bus:          bus,
		httpClient:   &http.Client{Timeout: 12 * time.Second},
		redirectPort: 8888,
	}
}

func (a *AuthClient) SetURLOpener(fn func(string) error) {
	a.mu.Lock()
	a.openURL = fn
	a.mu.Unlock()
}

func (a *AuthClient) Configure(clientID string, redirectPort int) {
	a.mu.Lock()
	a.defaultClientID = strings.TrimSpace(clientID)
	if redirectPort > 0 && redirectPort <= 65535 {
		a.redirectPort = redirectPort
	} else {
		a.redirectPort = 8888
	}
	a.mu.Unlock()
}

func (a *AuthClient) LoginPKCE(ctx context.Context, clientID string) (domain.AuthStatus, error) {
	a.mu.Lock()
	cid := strings.TrimSpace(clientID)
	if cid == "" {
		cid = a.defaultClientID
	}
	if cid == "" {
		cid = strings.TrimSpace(os.Getenv("SPOTYGO_CLIENT_ID"))
	}
	port := a.redirectPort
	opener := a.openURL
	a.mu.Unlock()

	if cid == "" {
		return domain.AuthStatus{}, errors.New("spotify client id is required")
	}
	if opener == nil {
		return domain.AuthStatus{}, errors.New("browser opener is not configured")
	}
	if port <= 0 || port > 65535 {
		port = 8888
	}

	verifier, err := randomURLToken(64)
	if err != nil {
		return domain.AuthStatus{}, fmt.Errorf("generate pkce verifier: %w", err)
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	state, err := randomURLToken(16)
	if err != nil {
		return domain.AuthStatus{}, fmt.Errorf("generate oauth state: %w", err)
	}

	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	redirectURI := fmt.Sprintf("http://%s/callback", listenAddr)

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return domain.AuthStatus{}, fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	callbackCh := make(chan pkceCallback, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		cb := pkceCallback{
			code:  q.Get("code"),
			state: q.Get("state"),
			err:   q.Get("error"),
		}
		select {
		case callbackCh <- cb:
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if cb.err != "" {
			_, _ = fmt.Fprintf(w, "<!doctype html><html><body style=\"background:#121214;color:#f4f4f5;font-family:sans-serif;display:grid;place-items:center;height:100vh;margin:0\"><div><h2>SpotyGo</h2><p>Authorization failed: %s</p></div></body></html>", html.EscapeString(cb.err))
			return
		}
		_, _ = io.WriteString(w, "<!doctype html><html><body style=\"background:#121214;color:#f4f4f5;font-family:sans-serif;display:grid;place-items:center;height:100vh;margin:0\"><div style=\"text-align:center\"><h2 style=\"color:#1db954\">SpotyGo</h2><p>Signed in. You can close this tab.</p></div></body></html>")
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	params := url.Values{
		"client_id":             {cid},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
		"state":                 {state},
		"scope":                 {spotifyScopes},
	}
	authURL := spotifyAuthorizeURL + "?" + params.Encode()

	if err := opener(authURL); err != nil {
		return domain.AuthStatus{}, fmt.Errorf("open browser for authorization: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	var cb pkceCallback
	select {
	case cb = <-callbackCh:
	case <-waitCtx.Done():
		return domain.AuthStatus{}, domain.ErrAuthCancelled
	}

	if cb.err != "" {
		return domain.AuthStatus{}, fmt.Errorf("spotify authorization denied: %s", cb.err)
	}
	if cb.state != state || cb.code == "" {
		return domain.AuthStatus{}, errors.New("invalid oauth callback state or code")
	}

	tok, err := a.exchangeToken(waitCtx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {cb.code},
		"redirect_uri":  {redirectURI},
		"client_id":     {cid},
		"code_verifier": {verifier},
	})
	if err != nil {
		return domain.AuthStatus{}, err
	}

	profile, err := a.fetchMe(waitCtx, tok.AccessToken)
	if err != nil {
		return domain.AuthStatus{}, fmt.Errorf("fetch spotify profile: %w", err)
	}

	return a.openSession(storage.OAuthToken{
		ClientID:     cid,
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		ExpiresAt:    time.Now().Unix() + tok.ExpiresIn,
		UserID:       profile.ID,
		DisplayName:  profile.name(),
	}), nil
}

func (a *AuthClient) exchangeToken(ctx context.Context, form url.Values) (*tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var parsed tokenResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		if parsed.Error == "invalid_grant" || resp.StatusCode == http.StatusUnauthorized {
			return nil, domain.ErrNotAuthenticated
		}
		if parsed.ErrorDescription != "" {
			return nil, fmt.Errorf("token error (%d): %s", resp.StatusCode, parsed.ErrorDescription)
		}
		return nil, fmt.Errorf("token error (%d): %s", resp.StatusCode, parsed.Error)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token request failed (%d)", resp.StatusCode)
	}
	if parsed.AccessToken == "" {
		return nil, errors.New("empty access token in response")
	}
	if parsed.ExpiresIn <= 0 {
		parsed.ExpiresIn = 3600
	}
	return &parsed, nil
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

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, domain.ErrNotAuthenticated
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("profile request failed (%d)", resp.StatusCode)
	}

	var profile meResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func randomURLToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
