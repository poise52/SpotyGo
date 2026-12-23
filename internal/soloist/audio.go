package soloist

import (
	"encoding/json"
	"strings"
	"time"

	"spotygo/internal/domain"
)

const (
	audioListTimeout = 5 * time.Second

	endpointInstancePrefix = `SWD\MMDEVAPI\`
	renderEndpointPrefix   = "{0.0.0."
)

func resolveAudioDevice(saved string, devices []domain.AudioDevice) (string, bool) {
	for _, device := range devices {
		if device.ID == saved {
			return device.ID, true
		}
	}
	for _, device := range devices {
		if device.Name == saved {
			return device.ID, true
		}
	}
	return "", false
}

func parsePipeWireSinks(out []byte) ([]domain.AudioDevice, error) {
	var sinks []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(out, &sinks); err != nil {
		return nil, err
	}
	devices := make([]domain.AudioDevice, 0, len(sinks))
	for _, sink := range sinks {
		devices = appendAudioDevice(devices, sink.Name, sink.Description)
	}
	return devices, nil
}

func parseWindowsEndpoints(out []byte) ([]domain.AudioDevice, error) {
	var endpoints []struct {
		InstanceID   string `json:"InstanceId"`
		FriendlyName string `json:"FriendlyName"`
	}
	if err := json.Unmarshal(out, &endpoints); err != nil {
		return nil, err
	}
	devices := make([]domain.AudioDevice, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if len(endpoint.InstanceID) < len(endpointInstancePrefix) ||
			!strings.EqualFold(endpoint.InstanceID[:len(endpointInstancePrefix)], endpointInstancePrefix) {
			continue
		}
		id := strings.ToLower(endpoint.InstanceID[len(endpointInstancePrefix):])
		if strings.HasPrefix(id, renderEndpointPrefix) {
			devices = appendAudioDevice(devices, id, endpoint.FriendlyName)
		}
	}
	return devices, nil
}

func appendAudioDevice(devices []domain.AudioDevice, id, name string) []domain.AudioDevice {
	id, name = strings.TrimSpace(id), strings.TrimSpace(name)
	if id == "" {
		return devices
	}
	if name == "" {
		name = id
	}
	return append(devices, domain.AudioDevice{ID: id, Name: name})
}
