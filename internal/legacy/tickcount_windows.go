//go:build windows

package legacy

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var kernelTickCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")

// This is the same native clock used by the observed reference CLR, not a wall
// timestamp, process-start clock or cryptographic seed. Zero is a valid tick.
func EnvironmentTickCount() (int32, error) {
	if err := kernelTickCount.Find(); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrLegacyTickCountPending, err)
	}
	value, _, _ := kernelTickCount.Call()
	return tickCountMilliseconds(uint64(value)), nil
}
