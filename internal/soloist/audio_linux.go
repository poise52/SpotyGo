//go:build linux

package soloist

import (
	"context"
	"os/exec"
	"strings"

	"spotygo/internal/domain"
)

func listAudioDevices(ctx context.Context) []domain.AudioDevice {
	if out, err := exec.CommandContext(ctx, "pactl", "--format=json", "list", "sinks").Output(); err == nil {
		if devices, err := parsePipeWireSinks(out); err == nil {
			return devices
		}
	}

	devices := []domain.AudioDevice{}
	out, err := exec.CommandContext(ctx, "pactl", "list", "short", "sinks").Output()
	if err != nil {
		return devices
	}
	for line := range strings.Lines(string(out)) {
		if fields := strings.Fields(line); len(fields) >= 2 {
			devices = appendAudioDevice(devices, fields[1], "")
		}
	}
	return devices
}
