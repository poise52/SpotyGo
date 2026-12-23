//go:build darwin

package soloist

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

type spAudioReport struct {
	SPAudioDataType []struct {
		Items []struct {
			Name   string `json:"_name"`
			Output int    `json:"coreaudio_device_output"`
		} `json:"_items"`
	} `json:"SPAudioDataType"`
}

func listAudioDevices(ctx context.Context) []string {
	out, err := exec.CommandContext(ctx, "system_profiler", "SPAudioDataType", "-json").Output()
	if err != nil {
		return []string{}
	}

	var report spAudioReport
	if err := json.Unmarshal(out, &report); err != nil {
		return []string{}
	}

	seen := make(map[string]struct{})
	devices := make([]string, 0)
	for _, section := range report.SPAudioDataType {
		for _, item := range section.Items {
			name := strings.TrimSpace(item.Name)
			if item.Output <= 0 || name == "" {
				continue
			}
			if _, exists := seen[name]; exists {
				continue
			}
			seen[name] = struct{}{}
			devices = append(devices, name)
		}
	}
	return devices
}
