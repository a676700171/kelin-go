package repository

import (
	"strings"
	"unicode/utf8"
)

// This key is comparison-only. Keep the stored/input text unchanged, including
// width and case, while reproducing the witnessed Chinese_PRC_CI_AS equality.
func wapVuserComparisonKey(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", countStoragePending("vuser comparison UTF-8 input")
	}
	key := make([]byte, 0, len(value))
	for _, unit := range value {
		if unit >= 0xff10 && unit <= 0xff19 || unit >= 0xff21 && unit <= 0xff3a || unit >= 0xff41 && unit <= 0xff5a {
			unit -= 0xfee0
		}
		if unit >= 'A' && unit <= 'Z' {
			unit += 'a' - 'A'
		}
		if unit >= 'a' && unit <= 'z' || unit >= '0' && unit <= '9' || unit == '.' || unit == '_' || unit == '@' || unit == '-' || unit == ' ' || unit == '?' || unit == '\'' {
			key = append(key, byte(unit))
			continue
		}
		return "", countStoragePending("vuser comparison outside witnessed ASCII/fullwidth-alphanumeric domain")
	}
	return strings.TrimRight(string(key), " "), nil
}

func wapVuserNarrowSQL(ref string) string {
	for _, unit := range "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz" {
		ref = "REPLACE(" + ref + ",'" + string(unit+0xfee0) + "','" + string(unit) + "')"
	}
	return ref
}
