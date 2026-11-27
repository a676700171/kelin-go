//go:build linux

package legacy

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// CLOCK_BOOTTIME retains uptime across suspend like Windows GetTickCount.
// Its host resolution is native Linux resolution, not simulated Windows ticks.
func EnvironmentTickCount() (int32, error) {
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrLegacyTickCountPending, err)
	}
	return tickCountUptime(now.Sec, now.Nsec)
}
