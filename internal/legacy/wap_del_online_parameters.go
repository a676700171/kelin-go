package legacy

import (
	"errors"
	"fmt"
	"math"
)

var ErrWAPDelOnlineParameterPending = errors.New("original DelOnline parameter comparison domain is pending")

type WAPDelOnlineZeroEqual func(Text) (bool, error)

type WAPDelOnlineParameters struct {
	Skip            bool
	Site, Interval  Text
	IntervalBytes   []byte
	Filtered        bool
	SiteID          *int64
	IntervalMinutes *int32
}

type WAPDelOnlineParameterError struct {
	Number    int
	Parameter string
}

func (e *WAPDelOnlineParameterError) Error() string {
	return fmt.Sprintf("original SQL Server DelOnline %s conversion error %d", e.Parameter, e.Number)
}

// WAPDelOnlineSQLZeroEqual covers only the independently captured SQL
// Chinese_PRC_CI_AS zero domain. It is not a general CLR/SQL collation engine.
func WAPDelOnlineSQLZeroEqual(value Text) (bool, error) {
	if value == nil {
		return false, nil
	}
	units := make(Text, 0, len(value))
	for _, unit := range value {
		switch {
		case unit == 0:
			continue
		case unit >= 0x20 && unit <= 0x7e, unit == '\t', unit == '\r', unit == '\n':
		case unit >= 0xff10 && unit <= 0xff19, unit == 0x3000, unit == 0x7ad9, unit == 0x4e2d:
		default:
			return false, fmt.Errorf("%w: SQL zero unit U+%04X", ErrWAPDelOnlineParameterPending, unit)
		}
		units = append(units, unit)
	}
	for len(units) > 0 && (units[len(units)-1] == ' ' || units[len(units)-1] == 0x3000) {
		units = units[:len(units)-1]
	}
	return len(units) == 1 && (units[0] == '0' || units[0] == 0xff10), nil
}

// SQL VarChar(n) truncation drops an incomplete final DBCS character, unlike
// slicing six bytes and asking the CLR decoder to synthesize a fallback.
func delOnlineVarChar6(input Text) (Text, []byte, error) {
	if input == nil {
		return nil, nil, nil
	}
	wire, err := EncodeSQLVarCharCP936(input)
	if err != nil {
		return nil, nil, err
	}
	end := 0
	for end < len(wire) {
		width := 1
		if wire[end] >= 0x81 && wire[end] <= 0xfe {
			width = 2
		}
		if end+width > 6 {
			break
		}
		end += width
	}
	wire = wire[:end]
	value, err := DecodeBytes(wire, "cp936")
	return value, wire, err
}

func delOnlineSQLInteger(input Text, bits int, parameter string) (*int64, error) {
	if input == nil {
		return nil, nil
	}
	invalid := 8114
	if bits == 32 {
		invalid = 245
	}
	conversion := func(number int) (*int64, error) {
		return nil, &WAPDelOnlineParameterError{Number: number, Parameter: parameter}
	}
	value := input
	for len(value) > 0 && value[0] == ' ' {
		value = value[1:]
	}
	negative := false
	if len(value) > 0 && (value[0] == '+' || value[0] == '-') {
		negative = value[0] == '-'
		value = value[1:]
		for len(value) > 0 && value[0] == ' ' {
			value = value[1:]
		}
	}
	for len(value) > 0 && value[len(value)-1] == ' ' {
		value = value[:len(value)-1]
	}
	// Validate the entire grammar before range checking: an overflowing digit
	// prefix followed by nonnumeric text is 8114, not bigint overflow 8115.
	for _, unit := range value {
		if unit < '0' || unit > '9' {
			return conversion(invalid)
		}
	}
	limit := uint64(math.MaxInt64)
	if bits == 32 {
		limit = math.MaxInt32
	}
	if negative {
		limit++
	}
	var magnitude uint64
	for _, unit := range value {
		digit := uint64(unit - '0')
		if magnitude > (limit-digit)/10 {
			return conversion(8115)
		}
		magnitude = magnitude*10 + digit
	}
	number := int64(magnitude)
	if negative {
		number = -number
	}
	return &number, nil
}

// The temporary original-procedure replay proves eager interval conversion,
// then filtered site conversion even on an empty table/NULL interval. This
// deliberately does not use SqlClient BigInt's CoerceSQLBigInt conversion.
func PrepareWAPDelOnlineParameters(site, interval Text, zeroEqual WAPDelOnlineZeroEqual) (*WAPDelOnlineParameters, error) {
	result := &WAPDelOnlineParameters{}
	if len(interval) == 1 && interval[0] == '0' {
		result.Skip = true
		return result, nil
	}
	if site != nil {
		value, err := SQLVarCharCP936(site)
		if err != nil {
			return result, err
		}
		result.Site = value[:min(len(value), 20)]
	}
	var err error
	result.Interval, result.IntervalBytes, err = delOnlineVarChar6(interval)
	if err != nil {
		return result, err
	}
	if result.Site != nil {
		if zeroEqual == nil {
			zeroEqual = WAPDelOnlineSQLZeroEqual
		}
		equal, err := zeroEqual(result.Site)
		if err != nil {
			return result, err
		}
		result.Filtered = !equal
	}
	minutes, err := delOnlineSQLInteger(result.Interval, 32, "@delTime")
	if err != nil {
		return result, err
	}
	if minutes != nil {
		value := int32(*minutes)
		result.IntervalMinutes = &value
	}
	if result.Filtered {
		result.SiteID, err = delOnlineSQLInteger(result.Site, 64, "@SiteID")
	}
	return result, err
}
