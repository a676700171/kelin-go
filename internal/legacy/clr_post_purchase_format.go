package legacy

import (
	"errors"
	"fmt"
	"slices"
)

var ErrCLRPostPurchaseFormatPending = errors.New("original post purchase date format is outside the verified zh-CN domain")

func FormatCLRPostPurchaseDateZhCN(format Text, value CLRDateTimeValue) (Text, error) {
	if !slices.Equal(format, TextFromString("yyyyMMddhhmmss")) {
		return nil, ErrCLRPostPurchaseFormatPending
	}
	d, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	// The original uses hh (12-hour clock) without an AM/PM marker.
	hour := d.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	return TextFromString(fmt.Sprintf("%04d%02d%02d%02d%02d%02d", d.Year(), d.Month(), d.Day(), hour, d.Minute(), d.Second())), nil
}
