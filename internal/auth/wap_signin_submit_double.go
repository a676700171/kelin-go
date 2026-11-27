package auth

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninRatioDoublePending = errors.New("original CLR2 zh-CN four-unit signin ratio conversion pending")

// This admission is the original NVARCHAR(4) ratio column, not an unrestricted
// replacement for System.Convert.ToDouble(string) elsewhere in the program.
func WAPSigninRatioDoubleCLR2ZhCN(text legacy.Text) (float64, error) {
	if text == nil {
		return 0, nil
	}
	if len(text) > 4 {
		return 0, ErrWAPSigninRatioDoublePending
	}
	raw := text.String()
	switch strings.TrimSpace(raw) {
	case "\u975e\u6570\u5b57":
		return math.Float64frombits(0xfff8000000000000), nil
	case "\u6b63\u65e0\u7a77\u5927":
		return math.Inf(1), nil
	case "\u8d1f\u65e0\u7a77\u5927":
		return math.Inf(-1), nil
	}
	raw = strings.Trim(strings.TrimRight(raw, "\x00"), " \t\r\n\v\f")
	i := 0
	if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
		i++
	}
	digits, dot := false, false
	for i < len(raw) {
		c := raw[i]
		if c >= '0' && c <= '9' {
			digits = true
		} else if c == ',' && digits && !dot {
			// NumberStyles.AllowThousands does not validate group widths.
		} else if c == '.' && !dot {
			dot = true
		} else {
			break
		}
		i++
	}
	if !digits {
		return 0, legacy.ErrCLRFormat
	}
	if i < len(raw) && (raw[i] == 'e' || raw[i] == 'E') {
		i++
		if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
			i++
		}
		start := i
		for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
			i++
		}
		if i == start {
			return 0, legacy.ErrCLRFormat
		}
	}
	if i != len(raw) {
		return 0, legacy.ErrCLRFormat
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", ""), 64)
	if err != nil {
		return 0, legacy.ErrCLRFormat
	}
	return value, nil
}

func WAPSigninLongDoubleCLR2X64(value int64) (float64, error) {
	return float64(value), nil
}

func WAPSigninDoubleMultiplyCLR2X64(a, b float64) (float64, error) {
	value := a * b
	if math.IsNaN(value) && !math.IsNaN(a) && !math.IsNaN(b) {
		return math.Float64frombits(0xfff8000000000000), nil
	}
	return value, nil
}

func WAPSigninDoubleToLongCLR2X64(value float64) (int64, error) {
	const limit = 9223372036854775808.0
	if math.IsNaN(value) || math.IsInf(value, 0) || value >= limit || value < -limit {
		return math.MinInt64, nil
	}
	return int64(value), nil
}
