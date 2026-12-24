//go:build linux

package nowplaying

import (
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

func newDisplay() display { return &mediaPlayer{connect: connectSessionBus} }

func connectSessionBus() (messageBus, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect to session bus: %w", err)
	}
	reply, err := conn.RequestName(playerBusName, dbus.NameFlagDoNotQueue)
	if err == nil && reply != dbus.RequestNameReplyPrimaryOwner {
		err = errors.New("name is already taken")
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("take %s: %w", playerBusName, err)
	}
	return conn, nil
}
