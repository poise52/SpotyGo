//go:build !windows

package soloist

import "os"

func endWithApp(*os.Process) error { return nil }
