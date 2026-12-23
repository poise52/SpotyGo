package service

import (
	"context"
	"errors"
	"spotygo/internal/domain"
)

type AuthService struct {
	engine  domain.PlayerEngine
	openURL func(string) error
}

func NewAuthService(engine domain.PlayerEngine) *AuthService {
	return &AuthService{engine: engine}
}

//wails:ignore
func (s *AuthService) SetURLOpener(fn func(string) error) {
	s.openURL = fn
}

func (s *AuthService) GetStatus() domain.AuthStatus {
	return s.engine.AuthStatus()
}

func (s *AuthService) RestoreSession(ctx context.Context) (domain.AuthStatus, error) {
	return s.engine.RestoreSession(ctx)
}

func (s *AuthService) StartDeviceAuth(ctx context.Context) error {
	_, err := s.engine.LoginOAuth(ctx)
	return err
}

func (s *AuthService) StartZeroconf(ctx context.Context) error {
	return s.engine.StartZeroconf(ctx)
}

func (s *AuthService) OpenExternalURL(url string) error {
	if s.openURL == nil || url == "" {
		return errors.New("url opener is not configured")
	}
	return s.openURL(url)
}

func (s *AuthService) Logout(ctx context.Context) error {
	return s.engine.Logout(ctx)
}
