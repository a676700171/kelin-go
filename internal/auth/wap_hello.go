package auth

import (
	"time"

	"kelin-go/internal/legacy"
)

// GetWAPHello preserves both fresh clock reads and short-circuiting in each
// original interval check. The clock may cross a boundary between reads.
func GetWAPHello(now func() (time.Time, error)) (legacy.Text, error) {
	if now == nil {
		return nil, ErrWAPExtendPending
	}
	intervals := [...]struct {
		start, end int
		greeting   string
	}{
		{4, 8, "\u65e9\u4e0a\u597d\uff01"},
		{8, 12, "\u4e0a\u5348\u597d\uff01"},
		{12, 14, "\u4e2d\u5348\u597d\uff01"},
		{14, 18, "\u4e0b\u5348\u597d\uff01"},
		{18, 23, "\u665a\u4e0a\u597d\uff01"},
	}
	for _, interval := range intervals {
		date, err := now()
		if err != nil {
			return nil, err
		}
		if date.In(legacy.Shanghai()).Hour() < interval.start {
			continue
		}
		date, err = now()
		if err != nil {
			return nil, err
		}
		if date.In(legacy.Shanghai()).Hour() < interval.end {
			return legacy.TextFromString(interval.greeting), nil
		}
	}
	return legacy.TextFromString("\u5348\u591c\u597d\uff01"), nil
}
