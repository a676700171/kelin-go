package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPIsUserManagerPending = errors.New("original IsUserManager dependency is pending")

// This is IsUserManager, not CheckManagerLvl. The original guest assignment
// does not return: the class-admin search and levels 00/01 still run afterward.
func IsWAPUserManager(userID, level, classAdmin legacy.Text, index WAPCultureIndexOf) (bool, error) {
	allowed := false
	if textEqual(userID, "0") {
		allowed = false
	}
	if !textEqual(classAdmin, "") {
		bar := legacy.TextFromString("|")
		admin := concatWAPGateText(bar, classAdmin, bar)
		user := concatWAPGateText(bar, userID, bar)
		if index == nil {
			return false, fmt.Errorf("%w: culture String.IndexOf", ErrWAPIsUserManagerPending)
		}
		position, err := index(admin, user)
		if err != nil {
			return false, err
		}
		if position >= 0 {
			allowed = true
		}
	}
	if textEqual(level, "00") || textEqual(level, "01") {
		allowed = true
	}
	return allowed, nil
}
