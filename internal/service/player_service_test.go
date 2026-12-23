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

type jamEngine struct {
	domain.PlayerEngine
	deactivations int
}

func (e *jamEngine) Deactivate(context.Context) error {
	e.deactivations++
	return nil
}

func TestEndOrLeaveJamFallsBackToEngine(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 0}, {errors.New("403"), 1}} {
		engine := &jamEngine{}
		svc := NewPlayerService(nil, engine, jamLibrary{err: tc.err})
		if err := svc.EndOrLeaveJam(context.Background()); err != nil {
			t.Fatal(err)
		}
		if engine.deactivations != tc.want {
			t.Fatalf("err=%v: expected %d deactivations, got %d", tc.err, tc.want, engine.deactivations)
		}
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
