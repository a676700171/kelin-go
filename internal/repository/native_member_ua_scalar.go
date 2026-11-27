package repository

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberUANumericPending = errors.New("native UA original SQL numeric comparison pending")

type NativeMemberUANumericPendingError struct{ Field string }

func (e *NativeMemberUANumericPendingError) Error() string {
	return ErrNativeMemberUANumericPending.Error() + " at " + e.Field
}
func (e *NativeMemberUANumericPendingError) Unwrap() error { return ErrNativeMemberUANumericPending }

// Original width/height are unquoted SQL expressions, NOT CLR Int64.Parse.
// Only the existing exact signed64 ASCII integer-literal subset is admitted.
// Decimal/float/expression/large-numeric SQL domains stay explicit PENDING;
// no raw expression is sent to MySQL, and no CLR format error is substituted.
func nativeMemberUASQLIntegerLiteral(value legacy.Text, field string) (int64, error) {
	pending := func() (int64, error) { return 0, &NativeMemberUANumericPendingError{Field: field} }
	if value == nil {
		return pending()
	}
	raw := strings.Trim(value.String(), " \t\r\n")
	if raw == "" {
		return pending()
	}
	digits := raw
	if raw[0] == '+' || raw[0] == '-' {
		digits = raw[1:]
	}
	if digits == "" {
		return pending()
	}
	for _, unit := range digits {
		if unit < '0' || unit > '9' {
			return pending()
		}
	}
	number, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return pending()
	}
	return number, nil
}

// Reuse the pinned original SqlParameter(DateTime) 300-Hz conversion. It is
// distinct from SQL string CONVERT(datetime) and from DataRow.ToString().
// Physical DATETIME(3) readback keeps SQL's displayed .000/.003/.007 pattern.
func nativeMemberUASQLDateTime(value time.Time) (time.Time, error) {
	civil, err := legacy.CLRBusinessDateTime(value.In(legacy.Shanghai()), 2)
	if err != nil {
		return time.Time{}, err
	}
	day, clock, err := replySQLDateTime300(civil)
	if err != nil {
		return time.Time{}, err
	}
	milliseconds := (clock*1000 + 150) / 300
	date := time.Date(1900, 1, 1, 0, 0, 0, 0, legacy.Shanghai()).AddDate(0, 0, int(day))
	return date.Add(time.Duration(milliseconds) * time.Millisecond), nil
}
