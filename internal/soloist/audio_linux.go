//go:build linux

package soloist

import (
	"context"
	"os/exec"
	"strings"
)

func listAudioDevices(ctx context.Context) []string {
	if out, err := exec.CommandContext(ctx, "pactl", "list", "short", "sinks").Output(); err == nil {
		seen := make(map[string]struct{})
		devices := make([]string, 0)
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			name := strings.TrimSpace(fields[1])
			if name == "" {
				continue
			}
			if _, exists := seen[name]; exists {
				continue
			}
			seen[name] = struct{}{}
			devices = append(devices, name)
		}
		if len(devices) > 0 {
			return devices
		}
	}

	out, err := exec.CommandContext(ctx, "aplay", "-L").Output()
	if err != nil {
		return []string{}
	}

	seen := make(map[string]struct{})
	devices := make([]string, 0)
	for _, line := range strings.Split(string(out), "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		name := strings.TrimSpace(line)
		if name == "" || name == "null" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		devices = append(devices, name)
	}
	return devices
}
