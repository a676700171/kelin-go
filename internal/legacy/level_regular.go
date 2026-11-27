package legacy

import "strings"

// LevelRegular preserves getLvLRegular's independent catch-and-return-zero.
func LevelRegular(value string, key int) int64 {
	parts := strings.Split(value, "|")
	if key < 0 || key >= len(parts) {
		return 0
	}
	n, err := ParseInt64(parts[key])
	if err != nil {
		return 0
	}
	return n
}
