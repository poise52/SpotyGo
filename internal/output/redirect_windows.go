//go:build windows

package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"golang.org/x/sys/windows"
)

const busyRetryInterval = 50 * time.Millisecond

func Redirect(appName string, patience time.Duration) error {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("resolve log directory: %w", err)
	}
	dir := filepath.Join(cacheDir, appName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	file, err := startLog(filepath.Join(dir, appName+".log"), patience)
	if err != nil {
		return err
	}
	os.Stdout = file
	os.Stderr = file
	if err := debug.SetCrashOutput(file, debug.CrashOptions{}); err != nil {
		return fmt.Errorf("write crashes to log file: %w", err)
	}
	return nil
}

func startLog(path string, patience time.Duration) (*os.File, error) {
	if err := keepPrevious(path, patience); err != nil {
		return nil, fmt.Errorf("keep previous log file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	return file, nil
}

func keepPrevious(path string, patience time.Duration) error {
	deadline := time.Now().Add(patience)
	for {
		err := os.Rename(path, path+".old")
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(busyRetryInterval)
	}
}
