package app

import (
	"fmt"
	"os"
	"strings"
)

func deviceName() string {
	host, err := os.Hostname()
	host = strings.TrimSuffix(host, ".local")
	if err != nil || host == "" {
		return AppName
	}
	return fmt.Sprintf("%s (%s)", AppName, host)
}
