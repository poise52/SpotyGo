//go:build !windows

package soloist

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const interruptWhenInputEnds = `trap '' HUP INT TERM; read -r _; kill -INT "$0"`

func endWithApp(proc *os.Process) (func(), error) {
	watcher := exec.Command("/bin/sh", "-c", interruptWhenInputEnds, strconv.Itoa(proc.Pid))
	watcher.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	lifeline, err := watcher.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open watcher input: %w", err)
	}
	if err := watcher.Start(); err != nil {
		return nil, fmt.Errorf("start watcher: %w", err)
	}
	return func() {
		_ = watcher.Process.Kill()
		_ = watcher.Wait()
		_ = lifeline.Close()
	}, nil
}
