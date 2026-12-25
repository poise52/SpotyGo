//go:build !windows

package output

import "time"

func Redirect(string, time.Duration) error { return nil }
