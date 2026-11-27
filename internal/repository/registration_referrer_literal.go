package repository

import (
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

// TJ is unquoted Unicode SQL text, not a non-N string assignment. CLR's
// IsNumeric gate alone does not qualify trailing NULs or SQL token whitespace.
func registrationReferrerIntegerLiteral(raw string) (int64, error) {
	if !utf8.ValidString(raw) {
		return 0, registrationWritePending("referrer UTF8 transport")
	}
	id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
	if err != nil {
		return 0, registrationWritePending("referrer CLR numeric gate")
	}
	token := strings.Trim(raw, " ")
	if len(token) > 0 && (token[0] == '+' || token[0] == '-') {
		token = token[1:]
	}
	if token == "" {
		return 0, registrationWritePending("referrer unquoted integer token")
	}
	for i := range len(token) {
		if token[i] < '0' || token[i] > '9' {
			return 0, registrationWritePending("unqualified referrer SQL token")
		}
	}
	return id, nil
}
