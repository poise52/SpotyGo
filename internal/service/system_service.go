package service

import (
	"fmt"
	"runtime"
	"time"
)

type PingResponse struct {
	Message   string `json:"message"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
	Timestamp string `json:"timestamp"`
}

type SystemService struct {
	appName string
	version string
}

func NewSystemService(appName, version string) *SystemService {
	return &SystemService{
		appName: appName,
		version: version,
	}
}

func (s *SystemService) GetPlatform() string {
	return runtime.GOOS
}

func (s *SystemService) Ping(name string) PingResponse {
	if name == "" {
		name = "SpotyGo"
	}

	return PingResponse{
		Message:   fmt.Sprintf("Pong from %s v%s, hello %s!", s.appName, s.version, name),
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
		Timestamp: time.Now().Format(time.RFC3339),
	}
}
