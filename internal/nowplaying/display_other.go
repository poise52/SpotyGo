//go:build !windows && !linux && (!darwin || !purego)

package nowplaying

import "errors"

type unsupportedDisplay struct{}

func newDisplay() display { return unsupportedDisplay{} }

func (unsupportedDisplay) attach(commands) error { return errors.ErrUnsupported }

func (unsupportedDisplay) wantsCover() bool { return false }

func (unsupportedDisplay) show(item, []byte) error { return nil }
