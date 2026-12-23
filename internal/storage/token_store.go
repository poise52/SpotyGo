package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

type OAuthToken struct {
	ClientID     string `json:"clientId"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresAt    int64  `json:"expiresAt"`
	UserID       string `json:"userId"`
	DisplayName  string `json:"displayName"`
}

type TokenStore struct {
	mu   sync.Mutex
	path string
}

func NewTokenStore(appName string) (*TokenStore, error) {
	path, err := configPath(appName, "oauth_token.json")
	if err != nil {
		return nil, err
	}
	return &TokenStore{path: path}, nil
}

func (s *TokenStore) Load() (OAuthToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return OAuthToken{}, nil
	}
	if err != nil {
		return OAuthToken{}, fmt.Errorf("read token file: %w", err)
	}

	var token OAuthToken
	if err := json.Unmarshal(data, &token); err != nil {
		return OAuthToken{}, fmt.Errorf("decode token file: %w", err)
	}
	return token, nil
}

func (s *TokenStore) Save(token OAuthToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return fmt.Errorf("encode token: %w", err)
	}

	return writeAtomic(s.path, data)
}

func (s *TokenStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("remove token file: %w", err)
	}
	return nil
}
