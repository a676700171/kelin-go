package legacy

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"
)

var ErrLegacySubstring = errors.New("legacy Substring bounds failure")

// MD5 is PubConstant.md5: UTF-8, uppercase hex, Substring(8, 16).
func MD5(value string) string {
	h := md5.Sum([]byte(value))
	return strings.ToUpper(hex.EncodeToString(h[:]))[8:24]
}

// Inputs have already passed the original page's GetRequestValue/ToHtm pipeline.
func WAPPasswordMatches(stored, submitted string) bool {
	return strings.ToLower(stored) == strings.ToLower(submitted) ||
		strings.ToLower(stored) == strings.ToLower(MD5(submitted))
}

func AdminPasswordMatches(stored, submitted string) bool {
	return strings.ToLower(stored) == strings.ToLower(MD5(submitted))
}

func WAPSessionDigest(userid int64, stored string) (string, error) {
	units := utf16.Encode([]rune(stored))
	n := 4
	if len(units) >= 5 {
		n = 6 // Preserve the original Length >= 5 / Substring(0, 6) mismatch.
	}
	if len(units) < n {
		return "", ErrLegacySubstring
	}
	return MD5(strconv.FormatInt(userid, 10) + string(utf16.Decode(units[:n]))), nil
}

// ParseNumeric mirrors WapTool.IsNumeric for the original zh-CN oracle cases.
func ParseNumeric(s string) (int64, bool) {
	n, err := ParseInt64(s)
	return n, err == nil
}
