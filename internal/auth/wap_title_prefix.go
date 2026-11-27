package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPTitlePending = errors.New("original GetTitle culture/content dependency is missing")
	ErrWAPCountStart   = errors.New("original IndexOf startIndex is out of range")
)

type WAPIndexOfFrom func(source, search legacy.Text, start int) (int, error)

// CountWAPTime is the original CountTime, not an occurrence counter.
// It starts at UTF-16 offset 1 and continues after a failed search (-1).
func CountWAPTime(source, search legacy.Text, times int32, indexOf WAPIndexOfFrom) (int32, error) {
	if search == nil {
		return 0, legacy.ErrCLRNullString
	}
	if len(search) == 0 {
		return 0, nil
	}
	start := int32(1)
	for n := int32(0); n < times; n++ {
		if source == nil {
			return 0, legacy.ErrCLRNullString
		}
		if start < 0 || int64(start) > int64(len(source)) {
			return 0, ErrWAPCountStart
		}
		if indexOf == nil {
			return 0, ErrWAPTitlePending
		}
		found, err := indexOf(source, search, int(start))
		if err != nil {
			return 0, err
		}
		start = int32(found) + int32(len(search))
	}
	return start, nil
}

type WAPTitlePrefix struct {
	Module, Arguments legacy.Text
	ArgumentOffset    int32
}

type WAPTitlePrefixSteps struct {
	IndexOfFrom  WAPIndexOfFrom
	ObserveSplit func(source legacy.Text, values []legacy.Text) error
	ObserveTail  func(source legacy.Text, start, length int, value legacy.Text) error
}

// ParseWAPTitlePrefix ends at GetTitle's first Substring. Normalization,
// module dispatch, queries and rendering are deliberately NOT implied here.
func ParseWAPTitlePrefix(source legacy.Text, p WAPTitlePrefixSteps) (WAPTitlePrefix, error) {
	var result WAPTitlePrefix
	if source == nil {
		return result, legacy.ErrCLRNullString
	}
	values := splitWAPTitleUnits(source, '=')
	if p.ObserveSplit != nil {
		if err := p.ObserveSplit(source, values); err != nil {
			return result, err
		}
	}
	start, err := CountWAPTime(source, legacy.TextFromString("="), 1, p.IndexOfFrom)
	if err != nil {
		return result, err
	}
	if start < 0 || int64(start) > int64(len(source)) {
		return result, legacy.ErrLegacySubstring
	}
	value := slices.Clone(source[start:])
	if p.ObserveTail != nil {
		if err := p.ObserveTail(source, int(start), len(source)-int(start), value); err != nil {
			return result, err
		}
	}
	return WAPTitlePrefix{Module: values[0], Arguments: value, ArgumentOffset: start}, nil
}

func splitWAPTitleUnits(source legacy.Text, separator uint16) []legacy.Text {
	values := make([]legacy.Text, 0, 1)
	start := 0
	for n, unit := range source {
		if unit == separator {
			values = append(values, slices.Clone(source[start:n]))
			start = n + 1
		}
	}
	return append(values, slices.Clone(source[start:]))
}

// IndexWAPTitleEqualsASCII is only a printable-ASCII '=' adapter. Do not use
// it for general CLR culture searches, Unicode titles, or other delimiters.
func IndexWAPTitleEqualsASCII(source, search legacy.Text, start int) (int, error) {
	if source == nil {
		return 0, legacy.ErrCLRNullString
	}
	if start < 0 || start > len(source) {
		return 0, ErrWAPCountStart
	}
	if len(search) != 1 || search[0] != '=' {
		return 0, ErrWAPTitlePending
	}
	for _, unit := range source {
		if unit < 0x20 || unit > 0x7e {
			return 0, ErrWAPTitlePending
		}
	}
	for n := start; n < len(source); n++ {
		if source[n] == '=' {
			return n, nil
		}
	}
	return -1, nil
}
