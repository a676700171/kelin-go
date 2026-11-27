package legacy

import (
	"errors"
	"time"
)

var ErrClassStorage = errors.New("value violates original class storage")

// ClassSQLText follows the non-N SQL literal roundtrip, then the nvarchar
// assignment. SQL Server permits truncation of excess U+0020 spaces only.
func ClassSQLText(input Text, maxUnits int) (string, error) {
	value, err := SQLVarCharCP936(input)
	if err != nil {
		return "", err
	}
	if maxUnits > 0 && len(value) > maxUnits {
		for _, unit := range value[maxUnits:] {
			if unit != ' ' {
				return "", ErrClassStorage
			}
		}
		value = value[:maxUnits]
	}
	return value.String(), nil
}

// ClassCreatedTime reproduces getdate() -> smalldatetime, including SQL
// datetime's 1/300-second rounding before the minute assignment. The caller
// supplies the database wall clock, not the host's local timezone.
func ClassCreatedTime(at time.Time) (time.Time, error) {
	at = at.In(Shanghai())
	minute := time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 0, 0, Shanghai())
	if time.Duration(at.Second())*time.Second+time.Duration(at.Nanosecond()) >= 30*time.Second-time.Second/600 {
		minute = minute.Add(time.Minute)
	}
	if minute.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, Shanghai())) || minute.After(time.Date(2079, 6, 6, 23, 59, 0, 0, Shanghai())) {
		return time.Time{}, ErrClassStorage
	}
	return minute, nil
}
