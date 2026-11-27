package legacy

import "errors"

var ErrCLRInt64ArgumentNull = errors.New("legacy System.Int64.Parse argument was null")

// ParseCLRInt64ZhCN is the raw UTF-16 Framework NumberStyles.Integer parser.
// Do not route it through Text.String, Unicode trimming or catch-to-zero.
func ParseCLRInt64ZhCN(value Text) (int64, error) {
	if value == nil {
		return 0, ErrCLRInt64ArgumentNull
	}
	return parseCLRVisitRegularInt64ZhCN(value)
}

// CLRIsNumericZhCN retains WapTool.IsNumeric's null/empty fast path and catch.
func CLRIsNumericZhCN(value Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	_, err := ParseCLRInt64ZhCN(value)
	return err == nil, nil
}
