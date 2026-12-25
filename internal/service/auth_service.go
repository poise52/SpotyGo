package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"spotygo/internal/domain"
)

type AuthService struct {
	auth    domain.AuthProvider
	openURL func(string) error
}

func NewAuthService(auth domain.AuthProvider) *AuthService {
	return &AuthService{auth: auth}
}

//wails:ignore
func (s *AuthService) SetURLOpener(fn func(string) error) {
	s.openURL = fn
}

func (s *AuthService) GetStatus() domain.AuthStatus {
	return s.auth.AuthStatus()
}

func (s *AuthService) LoginPKCE(ctx context.Context, clientID string) (domain.AuthStatus, error) {
	return s.auth.LoginPKCE(ctx, clientID)
}

func (s *AuthService) OpenExternalURL(link string) error {
	if s.openURL == nil {
		return errors.New("url opener is not configured")
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return fmt.Errorf("open external link: %w", err)
	}
	if (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return errors.New("only web links can be opened")
	}
	return s.openURL(parsed.String())
}

func (s *AuthService) Logout(ctx context.Context) error {
	return s.auth.Logout(ctx)
}
