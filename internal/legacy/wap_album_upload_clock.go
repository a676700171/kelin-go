package legacy

import "fmt"

// WapTool reads Month, Day and Year from three separate DateTime.Now values.
// In particular, a boundary crossing may produce a mixed calendar path.
func WAPAlbumUploadDatePath(now func() (CLRDateTimeValue, error)) (Text, error) {
	if now == nil {
		return nil, ErrCLRNullString
	}
	monthValue, err := now()
	if err != nil {
		return nil, err
	}
	month, err := visitCivilTime(monthValue)
	if err != nil {
		return nil, err
	}
	dayValue, err := now()
	if err != nil {
		return nil, err
	}
	day, err := visitCivilTime(dayValue)
	if err != nil {
		return nil, err
	}
	yearValue, err := now()
	if err != nil {
		return nil, err
	}
	year, err := visitCivilTime(yearValue)
	if err != nil {
		return nil, err
	}
	// Year is Int32.ToString(), not the four-digit yyyy date format.
	return TextFromString(fmt.Sprintf("%d/%02d/%02d/", year.Year(), month.Month(), day.Day())), nil
}

func WAPAlbumUploadClockText(value CLRDateTimeValue) (Text, error) {
	now, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	return TextFromString(fmt.Sprintf("%02d%02d%02d", now.Hour(), now.Minute(), now.Second())), nil
}
