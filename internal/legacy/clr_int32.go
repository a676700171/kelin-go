package legacy

import "errors"

var ErrCLRInt32ArgumentNull = errors.New("legacy System.Int32.Parse argument was null")

// Int32 and Int64 use the same raw NumberStyles.Integer grammar. Validate
// the complete spelling before applying the narrower signed range.
func ParseCLRInt32(value Text) (int32, error) {
	if value == nil {
		return 0, ErrCLRInt32ArgumentNull
	}
	parsed, err := parseCLRVisitRegularInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if parsed < -1<<31 || parsed > 1<<31-1 {
		return 0, ErrCLROverflow
	}
	return int32(parsed), nil
}
