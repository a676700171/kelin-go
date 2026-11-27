package auth

import "kelin-go/internal/legacy"

// ErrorToWAPString preserves the original UTF-16 replacement order. This
// method does not read WapTool fields and must not initialize its cache.
func ErrorToWAPString(value legacy.Text, config func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	if value == nil {
		return legacy.Text{}, nil
	}
	if config == nil {
		return nil, ErrWAPMessagePending
	}
	show, err := config(legacy.TextFromString("KL_ShowAllError"))
	if err != nil {
		return nil, err
	}
	if textEqual(show, "0") {
		first := len(value)
		for i, unit := range value {
			if unit == '\n' {
				first = i
				break
			}
		}
		value = concatWAPGateText(value[:first], legacy.TextFromString("<br/>"))
	}
	value = replaceWAPMessageText(value, "&", legacy.TextFromString("&amp;"))
	return replaceWAPMessageText(value, "\r\n", legacy.TextFromString("<br/>")), nil
}
