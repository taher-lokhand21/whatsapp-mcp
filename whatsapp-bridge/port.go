package main

import (
	"fmt"
	"strconv"
)

const defaultPort = 8080

// bridgePort turns WHATSAPP_BRIDGE_PORT into a port number. Unset means 8080.
// A bad value is an error: falling back quietly would leave clients talking to
// whatever else is listening on 8080.
func bridgePort(raw string) (int, error) {
	if raw == "" {
		return defaultPort, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1024 || port > 65535 {
		return 0, fmt.Errorf("WHATSAPP_BRIDGE_PORT must be a number from 1024 to 65535, got %q", raw)
	}
	return port, nil
}
