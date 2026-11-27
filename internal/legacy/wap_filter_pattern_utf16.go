package legacy

import (
	"fmt"
	"strings"
)

// A Go string cannot retain lone UTF-16 surrogate units. Encode literal
// surrogate patterns as regex escapes, without interpreting regex syntax.
func wapFilterPatternUTF16(pattern Text) (string, error) {
	hasSurrogate := false
	for _, unit := range pattern {
		if unit >= 0xd800 && unit <= 0xdfff {
			hasSurrogate = true
			break
		}
	}
	if !hasSurrogate {
		return pattern.String(), nil
	}
	for _, unit := range pattern {
		if unit >= 0x80 && (unit < 0xd800 || unit > 0xdfff) {
			return "", fmt.Errorf("%w: mixed non-ASCII surrogate pattern casing", ErrWAPFilterPatternPending)
		}
		if strings.ContainsRune(`\.^$|?*+()[]{}`, rune(unit)) {
			return "", fmt.Errorf("%w: non-literal surrogate pattern conversion", ErrWAPFilterPatternPending)
		}
	}
	var expression strings.Builder
	for _, unit := range pattern {
		if unit >= 0xd800 && unit <= 0xdfff {
			fmt.Fprintf(&expression, `\u%04X`, unit)
		} else {
			expression.WriteRune(rune(unit))
		}
	}
	return expression.String(), nil
}
