package auth

import (
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

// book_date is a SQL datetime cell. Its zh-CN DataRow.ToString representation
// has a four-digit SQL-range year and unpadded month/day/hour. This is not the
// general DateTime.Parse adapter for arbitrary UBB/user-authored date strings.
func ParseWAPTitleDatabaseDate(value legacy.Text) (time.Time, error) {
	if value != nil && len(value) == 0 {
		return time.Time{}, legacy.ErrCLRFormat // Original DBNull.ToString -> Parse("").
	}
	d, err := time.ParseInLocation("2006/1/2 15:04:05", value.String(), legacy.Shanghai())
	if err == nil && d.Year() >= 1753 && d.Year() <= 9999 {
		canonical := fmt.Sprintf("%d/%d/%d %d:%02d:%02d", d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second())
		if value.String() == canonical {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: GetTitle noncanonical SQL datetime cell", ErrWAPTitlePending)
}
