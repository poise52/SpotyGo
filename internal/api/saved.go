package api

import (
	"context"
	"errors"
	"os"

	"spotygo/internal/domain"
)

type libraryStore interface {
	Load(name string, out any) error
	Save(name string, value any) error
	Clear() error
}

type savedCopy[T any] struct {
	Owner string `json:"owner"`
	Value T      `json:"value"`
}

func (c *Client) ForgetLibrary() error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	return c.store.Clear()
}

func (c *Client) owner() string {
	return c.auth.AuthStatus().Username
}

func withSavedCopy[T any](ctx context.Context, c *Client, name string, fetch func() (T, error)) (T, error) {
	owner := c.owner()
	fresh, err := fetch()
	if err == nil {
		saveCopy(c, owner, name, fresh)
		return fresh, nil
	}
	if ctx.Err() != nil || errors.Is(err, domain.ErrNotAuthenticated) {
		return fresh, err
	}
	saved, ok := loadCopy[T](c, name)
	if !ok {
		return fresh, err
	}
	c.log.Warn("spotify request failed, using the saved copy", "name", name, "error", err)
	return saved, nil
}

func saveCopy[T any](c *Client, owner, name string, value T) {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	if owner == "" || owner != c.owner() {
		return
	}
	if err := c.store.Save(name, savedCopy[T]{Owner: owner, Value: value}); err != nil {
		c.log.Warn("save library copy failed", "name", name, "error", err)
	}
}

func loadCopy[T any](c *Client, name string) (T, bool) {
	var saved savedCopy[T]
	err := c.store.Load(name, &saved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.log.Warn("load library copy failed", "name", name, "error", err)
	}
	return saved.Value, err == nil && saved.Owner != "" && saved.Owner == c.owner()
}
