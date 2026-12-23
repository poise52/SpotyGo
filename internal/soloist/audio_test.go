package soloist

import (
	"slices"
	"testing"

	"spotygo/internal/domain"
)

func TestListAudioDevicesHasUniqueIDs(t *testing.T) {
	seen := map[string]bool{}
	for _, device := range listAudioDevices(t.Context()) {
		if device.ID == "" || device.Name == "" || seen[device.ID] {
			t.Fatalf("unexpected device %+v", device)
		}
		seen[device.ID] = true
		t.Logf("%s => %s", device.Name, device.ID)
	}
}

func TestResolveAudioDevice(t *testing.T) {
	devices := []domain.AudioDevice{{ID: "uid-1", Name: "Speakers"}, {ID: "uid-2", Name: "Headphones"}}
	for saved, want := range map[string]string{"uid-2": "uid-2", "Speakers": "uid-1", "Unplugged": ""} {
		if got, ok := resolveAudioDevice(saved, devices); got != want || ok != (want != "") {
			t.Fatalf("resolveAudioDevice(%q) = %q, %v", saved, got, ok)
		}
	}
}

func TestParseWindowsEndpointsKeepsOutputs(t *testing.T) {
	got, err := parseWindowsEndpoints([]byte(`[
		{"InstanceId":"SWD\\MMDEVAPI\\{0.0.0.00000000}.{ABC}","FriendlyName":"Speakers (Realtek)"},
		{"InstanceId":"SWD\\MMDEVAPI\\{0.0.1.00000000}.{DEF}","FriendlyName":"Microphone"}
	]`))
	want := []domain.AudioDevice{{ID: "{0.0.0.00000000}.{abc}", Name: "Speakers (Realtek)"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestParsePipeWireSinks(t *testing.T) {
	got, err := parsePipeWireSinks([]byte(`[{"name":"alsa_output.pci","description":"Built-in"},{"name":"bare"}]`))
	want := []domain.AudioDevice{{ID: "alsa_output.pci", Name: "Built-in"}, {ID: "bare", Name: "bare"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}
