//go:build !windows && !linux

package legacy

func EnvironmentTickCount() (int32, error) {
	return 0, ErrLegacyTickCountPending
}
