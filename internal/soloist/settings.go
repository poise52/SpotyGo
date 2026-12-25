package soloist

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"spotygo/internal/domain"
)

var (
	soloistExpiryPattern    = regexp.MustCompile(`(?i)expir\w*[:\s]+(\d{4}-\d{2}-\d{2})`)
	soloistBuildDatePattern = regexp.MustCompile(`\((\d{8})\)`)
)

func (e *Engine) Info() domain.SoloistInfo {
	e.mu.RLock()
	customPath := e.settings.SoloistPath
	status := e.status
	e.mu.RUnlock()

	deviceCtx, deviceCancel := context.WithTimeout(context.Background(), audioListTimeout)
	devices := listAudioDevices(deviceCtx)
	deviceCancel()

	binPath, err := findSoloistBinary(customPath)
	if err != nil {
		return domain.SoloistInfo{
			Status:        domain.SoloistNotFound,
			DeviceName:    e.deviceName,
			ExpiresInDays: -1,
			AudioDevices:  devices,
		}
	}

	if status == domain.SoloistNotFound {
		status = domain.SoloistFailed
	}

	versionCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := newCommand(versionCtx, binPath, "--version").CombinedOutput()
	version := strings.TrimSpace(string(out))
	expiresInDays := -1
	if err == nil {
		expiresInDays = parseSoloistExpiry(version)
	}

	return domain.SoloistInfo{
		Status:        status,
		DeviceName:    e.deviceName,
		Path:          binPath,
		Version:       version,
		ExpiresInDays: expiresInDays,
		AudioDevices:  devices,
	}
}

func normalizeSoloistSettings(s domain.AppSettings) domain.AppSettings {
	s.AudioDevice = strings.TrimSpace(s.AudioDevice)
	s.SoloistPath = strings.TrimSpace(s.SoloistPath)
	switch strings.ToLower(strings.TrimSpace(s.VolumeNormalization)) {
	case "off", "quiet", "normal", "loud", "auto":
		s.VolumeNormalization = strings.ToLower(strings.TrimSpace(s.VolumeNormalization))
	default:
		s.VolumeNormalization = "auto"
	}
	return s
}

func buildSoloistArgs(deviceName, wsAddr string, volume int, settings domain.AppSettings) []string {
	args := []string{
		"--device-name", deviceName,
		"--integrator-name", "SpotyGo",
		"--ws", wsAddr,
		"--initial-volume", strconv.Itoa(volume),
	}
	if settings.AudioDevice != "" {
		args = append(args, "--audio-device", settings.AudioDevice)
	}
	if settings.ExclusiveAudio {
		args = append(args, "--exclusive")
	}
	if settings.VolumeNormalization != "" {
		args = append(args, "--volume-normalization", settings.VolumeNormalization)
	}
	return args
}

func findSoloistBinary(customPath string) (string, error) {
	if trimmed := strings.TrimSpace(customPath); trimmed != "" {
		if isRegularFile(trimmed) {
			return trimmed, nil
		}
		return "", fmt.Errorf("%w: configured path %s", errBinaryNotFound, trimmed)
	}
	if envBin := strings.TrimSpace(os.Getenv("SPOTYGO_SOLOIST_BIN")); envBin != "" {
		if isRegularFile(envBin) {
			return envBin, nil
		}
	}

	binName := "soloist"
	if runtime.GOOS == "windows" {
		binName = "soloist.exe"
	}

	if path, err := exec.LookPath(binName); err == nil {
		return path, nil
	}

	for _, c := range binaryCandidates(binName) {
		if isRegularFile(c) {
			return c, nil
		}
	}
	return "", fmt.Errorf("%w: place %s in PATH, ~/.local/bin, or set SPOTYGO_SOLOIST_BIN", errBinaryNotFound, binName)
}

func binaryCandidates(binName string) []string {
	candidates := make([]string, 0, 6)
	if exePath, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exePath), binName))
	}

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "SpotyGo", binName))
		}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", binName))
		}
	} else {
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", binName))
		}
		candidates = append(candidates, "/opt/homebrew/bin/"+binName, "/usr/local/bin/"+binName)
	}
	return append(candidates, "."+string(os.PathSeparator)+binName)
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func parseSoloistExpiry(version string) int {
	if match := soloistExpiryPattern.FindStringSubmatch(version); len(match) == 2 {
		if exp, err := time.Parse("2006-01-02", match[1]); err == nil {
			days := int(time.Until(exp).Hours() / 24)
			if days < 0 {
				return 0
			}
			return days
		}
	}
	if match := soloistBuildDatePattern.FindStringSubmatch(version); len(match) == 2 {
		if built, err := time.Parse("20060102", match[1]); err == nil {
			exp := built.AddDate(0, 0, 90)
			days := int(time.Until(exp).Hours() / 24)
			if days < 0 {
				return 0
			}
			return days
		}
	}
	return -1
}
