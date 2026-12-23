package api

import (
	"context"

	"github.com/devgianlu/go-librespot/daemon"
	"spotygo/internal/domain"
)

type Requester interface {
	Request(ctx context.Context, reqType daemon.ApiRequestType, data any) (any, error)
	AuthStatus() domain.AuthStatus
}

type Client struct {
	req Requester
}

var _ domain.LibraryProvider = (*Client)(nil)

func NewClient(req Requester) *Client {
	return &Client{req: req}
}
