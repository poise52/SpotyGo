//go:build !windows

package soloist

import "os/exec"

func hideConsole(*exec.Cmd) {}
