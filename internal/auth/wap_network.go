package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

// WAPNetworkState contains raw legacy server-variable derived page fields.
// IP is not a validated client address and UA is not an authenticated identity.
type WAPNetworkState struct {
	HTTPStart, UA, IP legacy.Text
}

// ReadWAPNetwork restores the interval after initialization and before SID
// source selection. The adapter must supply actual legacy server variables;
// Gin ClientIP/proxy normalization is deliberately not used here.
func ReadWAPNetwork(read func(string) (legacy.Text, error), state *WAPNetworkState) error {
	if read == nil || state == nil {
		return errors.New("WAP network dependencies are missing")
	}
	host, err := read("HTTP_HOST")
	if err != nil {
		return err
	}
	root := append(legacy.TextFromString("http://"), host...)
	state.HTTPStart = append(root, '/')
	ua, err := read("HTTP_USER_AGENT")
	if err != nil {
		return err
	}
	state.UA = ua
	if ua == nil {
		state.UA = legacy.Text{}
	}
	ip, err := read("REMOTE_ADDR")
	if err != nil {
		return err
	}
	state.IP = ip
	if len(ip) == 0 {
		ip, err = read("HTTP_X_FORWARDED_FOR")
		if err != nil {
			return err
		}
		state.IP = ip
	}
	// An explicit empty forwarded value survives; only null becomes 0.0.0.0.
	if state.IP == nil {
		state.IP = legacy.TextFromString("0.0.0.0")
	}
	return nil
}
