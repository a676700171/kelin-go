package legacy

import (
	"fmt"
	"slices"
)

// This is the original reply template's civil DateTime format, not a host-zone
// conversion. Other format strings belong to separate compatibility leaves.
func FormatCLRReplyDateZhCN(format Text, value CLRDateTimeValue) (Text, error) {
	if !slices.Equal(format, TextFromString("{0:MM-dd HH:mm}")) {
		return nil, ErrCLRVisitFormatPending
	}
	date, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	return TextFromString(fmt.Sprintf("%02d-%02d %02d:%02d", date.Month(), date.Day(), date.Hour(), date.Minute())), nil
}
