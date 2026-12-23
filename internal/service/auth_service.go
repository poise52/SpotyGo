package service

import (
	"context"
	"errors"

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

func (s *AuthService) OpenExternalURL(url string) error {
	if s.openURL == nil || url == "" {
		return errors.New("url opener is not configured")
	}
	return s.openURL(url)
}

func (s *AuthService) Logout(ctx context.Context) error {
	return s.auth.Logout(ctx)
}
