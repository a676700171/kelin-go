package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPStrCountPending = errors.New("original CheckStrCount culture dependency is missing")

// CheckWAPStrCount preserves both IndexOf calls per match and advances one
// UTF-16 code unit, not key length. Empty/ignorable keys can end in a CLR error.
func CheckWAPStrCount(source, key legacy.Text, indexOf WAPIndexOfFrom) (int32, error) {
	if source == nil {
		return 0, legacy.ErrCLRNullString
	}
	if indexOf == nil {
		return 0, ErrWAPStrCountPending
	}
	var start, count int32
	for {
		found, err := indexOf(source, key, int(start))
		if err != nil {
			return 0, err
		}
		if found < 0 {
			return count, nil
		}
		found, err = indexOf(source, key, int(start))
		if err != nil {
			return 0, err
		}
		start = int32(found) + 1
		count++
	}
}
