//go:build windows

package soloist

import (
	"context"

	"spotygo/internal/domain"
)

const listEndpointsScript = `[Console]::OutputEncoding = [Text.Encoding]::UTF8; ` +
	`ConvertTo-Json -Compress -InputObject @(Get-PnpDevice -Class AudioEndpoint -Status OK | Select-Object InstanceId, FriendlyName)`

func listAudioDevices(ctx context.Context) []domain.AudioDevice {
	out, err := newCommand(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", listEndpointsScript).Output()
	if err != nil {
		return []domain.AudioDevice{}
	}
	devices, err := parseWindowsEndpoints(out)
	if err != nil {
		return []domain.AudioDevice{}
	}
	return devices
}
