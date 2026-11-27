package auth

import "math"

// The explicitly selected CLR2/x64 profile uses binary64 division/Ceiling,
// then unchecked conv.i8. Invalid conversion returns the integer-indefinite
// value; do not rely on Go's implementation-dependent out-of-range cast.
func WAPSigninPageCountCLR2X64(total, size int64) (int64, error) {
	pages := math.Ceil(float64(total) / float64(size))
	const limit = 9223372036854775808.0
	if math.IsNaN(pages) || math.IsInf(pages, 0) || pages >= limit || pages < -limit {
		return math.MinInt64, nil
	}
	return int64(pages), nil
}
