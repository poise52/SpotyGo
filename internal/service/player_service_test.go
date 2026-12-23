package service

import (
	"context"
	"errors"
	"testing"

	"spotygo/internal/domain"
)

type jamLibrary struct {
	domain.LibraryProvider
	err error
}

func (l jamLibrary) EndOrLeaveJam(context.Context) error { return l.err }

func TestEndOrLeaveJamReportsRejection(t *testing.T) {
	rejected := errors.New("403")
	svc := NewPlayerService(nil, nil, jamLibrary{err: rejected})
	if err := svc.EndOrLeaveJam(context.Background()); !errors.Is(err, rejected) {
		t.Fatalf("expected rejection to reach the caller, got %v", err)
	}
}

func TestPlayRejectsInvalidURIs(t *testing.T) {
	svc := NewPlayerService(nil, nil, nil)
	if err := svc.PlayTrack(context.Background(), "spotify:album:a"); !errors.Is(err, domain.ErrInvalidURI) {
		t.Fatalf("unexpected track error: %v", err)
	}
	if err := svc.PlayContext(context.Background(), "", ""); !errors.Is(err, domain.ErrInvalidURI) {
		t.Fatalf("unexpected context error: %v", err)
	}
}
