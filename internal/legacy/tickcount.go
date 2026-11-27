package legacy

import "fmt"

func tickCountMilliseconds(milliseconds uint64) int32 {
	return int32(uint32(milliseconds))
}

func tickCountUptime(seconds, nanoseconds int64) (int32, error) {
	if seconds < 0 || nanoseconds < 0 || nanoseconds >= 1000000000 {
		return 0, fmt.Errorf("%w: invalid boot clock result", ErrLegacyTickCountPending)
	}
	return tickCountMilliseconds(uint64(seconds)*1000 + uint64(nanoseconds)/1000000), nil
}
