package legacy

import (
	"errors"
	"slices"
)

var ErrCLRVisitAgentCulturePending = errors.New("original Visit agent CurrentCulture search dependency is unavailable")

func clrVisitAgentPrefix(source Text) Text {
	if len(source) <= 50 {
		return source
	}
	// CLR Substring counts UTF-16 units, even when it splits a surrogate pair.
	return slices.Clone(source[:50])
}

func BrowserCLRVisit(source Text) (Text, error) {
	if source == nil {
		return Text{}, nil
	}
	if len(source) == 0 {
		return TextFromString("Mobile Visit"), nil
	}
	return clrVisitAgentPrefix(source), nil
}

// OsystemCLRVisit requires the original culture-aware String.IndexOf operation,
// not a modern UA parser or an ordinal/UTF-8 fallback. Search precedes truncation.
func OsystemCLRVisit(source Text, indexOf func(Text, Text) (int, error)) (Text, error) {
	if source == nil {
		return Text{}, nil
	}
	if indexOf == nil {
		return nil, ErrCLRVisitAgentCulturePending
	}
	index, err := indexOf(source, TextFromString("NT"))
	if err != nil {
		return nil, err
	}
	if index > 0 {
		source = TextFromString("Windows XP/2000/NT...")
	}
	return clrVisitAgentPrefix(source), nil
}
