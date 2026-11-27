package auth

import (
	"errors"
	"strings"
	"sync"

	"kelin-go/internal/legacy"
)

var ErrWAPApplicationPending = errors.New("original application state key domain is pending")

// Application is distinct from WapTool's dictionaries. Set(name,nil) retains
// a named entry; it is not Remove(name) or ClearDataBBSRe's substring eviction.
type WAPApplicationState struct {
	mu     sync.RWMutex
	values map[string]any
}

func wapApplicationKey(name legacy.Text) (string, error) {
	if name == nil {
		return "", ErrWAPApplicationPending
	}
	for _, unit := range name {
		if unit > 0x7f {
			return "", ErrWAPApplicationPending
		}
	}
	return strings.ToLower(name.String()), nil
}

func (a *WAPApplicationState) Set(name legacy.Text, value any) error {
	if a == nil {
		return legacy.ErrCLRNullString
	}
	key, err := wapApplicationKey(name)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.values == nil {
		a.values = make(map[string]any)
	}
	a.values[key] = value
	return nil
}

func (a *WAPApplicationState) Get(name legacy.Text) (any, bool, error) {
	if a == nil {
		return nil, false, legacy.ErrCLRNullString
	}
	key, err := wapApplicationKey(name)
	if err != nil {
		return nil, false, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	value, found := a.values[key]
	return value, found, nil
}

func (a *WAPApplicationState) Clear() error {
	if a == nil {
		return legacy.ErrCLRNullString
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	clear(a.values)
	return nil
}
