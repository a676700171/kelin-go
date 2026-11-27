package legacy

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

var ErrCLRVisitFormatPending = errors.New("original Visit CurrentCulture formatting is outside the verified zh-CN domain")

func visitCivilTime(value CLRDateTimeValue) (time.Time, error) {
	if err := value.Validate(); err != nil {
		return time.Time{}, err
	}
	return time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC(), nil
}

func FormatCLRVisitDateZhCN(format Text, value CLRDateTimeValue) (Text, error) {
	if !slices.Equal(format, TextFromString("{0:yyy-MM-dd 00:00:00}")) {
		return nil, ErrCLRVisitFormatPending
	}
	d, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	// yyy is a three-digit minimum, not the four-digit yyyy used elsewhere.
	return TextFromString(fmt.Sprintf("%03d-%02d-%02d 00:00:00", d.Year(), d.Month(), d.Day())), nil
}

func FormatCLRVisitGeneralDateZhCN(value CLRDateTimeValue) (Text, error) {
	d, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	return TextFromString(fmt.Sprintf("%04d/%d/%d %d:%02d:%02d", d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second())), nil
}

// This parser admits only the captured DateTime.ToString() output language,
// not arbitrary strings accepted by Framework DateTime.Parse.
func ParseCLRVisitGeneralDateZhCN(value Text) (CLRDateTimeValue, error) {
	if value == nil {
		return CLRDateTimeValue{}, ErrCLRVisitFormatPending
	}
	d, err := time.Parse("2006/1/2 15:04:05", value.String())
	if err != nil {
		return CLRDateTimeValue{}, ErrCLRVisitFormatPending
	}
	ticks := (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)
	result := CLRDateTimeValue{Ticks: ticks}
	if err := result.Validate(); err != nil {
		return CLRDateTimeValue{}, ErrCLRVisitFormatPending
	}
	canonical, err := FormatCLRVisitGeneralDateZhCN(result)
	if err != nil || !slices.Equal(canonical, value) {
		return CLRDateTimeValue{}, ErrCLRVisitFormatPending
	}
	return result, nil
}

func FormatCLRVisitInt32ZhCN(value int32) (Text, error) {
	return TextFromString(strconv.FormatInt(int64(value), 10)), nil
}

func FormatCLRVisitDayOfWeekZhCN(value int32, format Text) (Text, error) {
	if value < 0 || value > 6 || !slices.Equal(format, TextFromString("d")) {
		return nil, ErrCLRVisitFormatPending
	}
	return FormatCLRVisitInt32ZhCN(value)
}

func ParseCLRVisitDayOfWeekZhCN(value Text) (int32, error) {
	if len(value) != 1 || value[0] < '0' || value[0] > '6' {
		return 0, ErrCLRVisitFormatPending
	}
	return int32(value[0] - '0'), nil
}

func ConcatCLRVisitBoxesZhCN(values []any) (Text, error) {
	result := Text{}
	for _, value := range values {
		var text Text
		switch value := value.(type) {
		case nil:
		case Text:
			text = value
		case int32:
			text = TextFromString(strconv.FormatInt(int64(value), 10))
		case int64:
			text = TextFromString(strconv.FormatInt(value, 10))
		case CLRDateTimeValue:
			var err error
			text, err = FormatCLRVisitGeneralDateZhCN(value)
			if err != nil {
				return nil, err
			}
		default:
			return nil, ErrCLRVisitFormatPending
		}
		result = append(result, text...)
	}
	return result, nil
}
