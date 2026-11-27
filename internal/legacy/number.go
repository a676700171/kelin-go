package legacy

import (
	"errors"
	"strconv"
	"strings"
)

var ErrCLRFormat = errors.New("legacy System.FormatException")
var ErrCLROverflow = errors.New("legacy System.OverflowException")

// ParseInt64 follows the observed zh-CN Int64.Parse integer grammar. Syntax is
// validated before range, as in the CLR, including a terminal run of NULs.
func ParseInt64(value string) (int64, error) {
	value = strings.TrimRight(value, "\x00")
	value = strings.Trim(value, " \t\r\n\v\f")
	digits := value
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, ErrCLRFormat
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, ErrCLRFormat
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if errors.Is(err, strconv.ErrRange) {
		return 0, ErrCLROverflow
	}
	if err != nil {
		return 0, ErrCLRFormat
	}
	return n, nil
}
