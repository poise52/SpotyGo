//go:build windows

package soloist

import (
	"context"
	"os/exec"
	"strings"
)

func listAudioDevices(ctx context.Context) []string {
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-CimInstance Win32_SoundDevice | Select-Object -ExpandProperty Name").Output()
	if err != nil {
		return []string{}
	}

	seen := make(map[string]struct{})
	devices := make([]string, 0)
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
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
