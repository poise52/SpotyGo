//go:build windows

package soloist

import (
	"context"
	"os/exec"

	"spotygo/internal/domain"
)

const listEndpointsScript = `[Console]::OutputEncoding = [Text.Encoding]::UTF8; ` +
	`ConvertTo-Json -Compress -InputObject @(Get-PnpDevice -Class AudioEndpoint -Status OK | Select-Object InstanceId, FriendlyName)`

func listAudioDevices(ctx context.Context) []domain.AudioDevice {
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", listEndpointsScript).Output()
	if err != nil {
		return []domain.AudioDevice{}
	}
	devices, err := parseWindowsEndpoints(out)
	if err != nil {
		return []domain.AudioDevice{}
	}
	return devices
}
