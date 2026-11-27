package legacy

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

var ErrCLRMembershipFormatPending = errors.New("original membership CurrentCulture format is outside the verified domain")

// Framework's f0 formats a 15-significant-digit Number buffer, then rounds
// its decimal digits away from zero. Rounding the original binary float once
// with Go's FormatFloat(..., 'f', 0, ...) differs near half-day boundaries.
func FormatCLRMembershipDoubleZhCN(value float64, format Text) (Text, error) {
	if !slices.Equal(format, TextFromString("f0")) || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 3652060 {
		return nil, ErrCLRMembershipFormatPending
	}
	scientific := strconv.FormatFloat(math.Abs(value), 'e', 14, 64)
	parts := strings.Split(scientific, "e")
	coefficient, err := strconv.ParseInt(strings.ReplaceAll(parts[0], ".", ""), 10, 64)
	if err != nil {
		return nil, err
	}
	exponent, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, err
	}
	shift := exponent - 14
	var rounded int64
	if shift < -15 {
		rounded = 0
	} else if shift < 0 {
		divisor := int64(1)
		for i := 0; i < -shift; i++ {
			divisor *= 10
		}
		rounded = coefficient / divisor
		if coefficient%divisor >= divisor/2 {
			rounded++
		}
	} else {
		rounded = coefficient
		for i := 0; i < shift; i++ {
			rounded *= 10
		}
	}
	if value < 0 && rounded != 0 {
		rounded = -rounded
	}
	return TextFromString(strconv.FormatInt(rounded, 10)), nil
}

func FormatCLRMembershipInt64ZhCN(value int64) (Text, error) {
	return TextFromString(strconv.FormatInt(value, 10)), nil
}

// Ticks are civil fields, not an instant to convert through the host timezone.
func FormatCLRMembershipDateZhCN(format Text, value CLRDateTimeValue) (Text, error) {
	if !slices.Equal(format, TextFromString("{0:yyyy-MM-dd}")) {
		return nil, ErrCLRMembershipFormatPending
	}
	if value.Ticks < 0 || value.Ticks > 3155378975999999999 || value.Kind < 0 || value.Kind > 2 {
		return nil, ErrLegacyDateRange
	}
	date := time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC()
	return TextFromString(date.Format("2006-01-02")), nil
}

func ParseCLRMembershipInt64ZhCN(value Text) (int64, error) {
	if value == nil {
		return 0, ErrCLRMembershipFormatPending
	}
	return ParseInt64(value.String())
}
