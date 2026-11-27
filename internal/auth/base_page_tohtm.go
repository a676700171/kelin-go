package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrBasePageToHtmPending = errors.New("original BasePage.ToHtm dependency is pending")

const BasePageToHtmRegexIgnoreCase int32 = 1

// Config is the raw appSettings lookup, not a cached KL_In value. Unsupported
// lookups must report ErrAppSettingsPending; GetAppString owns its native catch.
// Replace and RegexReplace receive independent immutable UTF-16 snapshots.
type BasePageToHtmSteps struct {
	Config       func(legacy.Text) (legacy.Text, error)
	Replace      func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	RegexReplace func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error)
}

// Only a qualified, nonterminal System.Exception from Regex.Replace belongs
// in this wrapper. A tool failure, missing profile or terminal signal does not.
type BasePageToHtmNativeRegexException struct{ Cause error }

func (e *BasePageToHtmNativeRegexException) Error() string {
	if e == nil || e.Cause == nil {
		return "original Regex.Replace System.Exception"
	}
	return "original Regex.Replace System.Exception: " + e.Cause.Error()
}

func (e *BasePageToHtmNativeRegexException) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// BasePageToHtm implements the original local flow, not WAP filtering. The
// fallback regex domain is deliberately limited to empty or case-neutral
// literal patterns. General syntax and culture-sensitive matching need the
// explicit RegexReplace adapter; no Go regexp equivalence is assumed.
func BasePageToHtm(value legacy.Text, p BasePageToHtmSteps) (legacy.Text, error) {
	current := basePageToHtmCopy(value)
	if len(current) == 0 {
		return current, nil
	}
	replace := p.Replace
	if replace == nil {
		replace = basePageToHtmLiteralReplace
	}
	for _, pair := range [][2]string{
		{"&", "&amp;"}, {"\"", "\u201c"}, {"'", "\u2018"},
		{"<", "&lt;"}, {">", "&gt;"}, {"$", "$$"}, {"\r\n", "[br]"},
	} {
		next, err := replace(basePageToHtmCopy(current), legacy.TextFromString(pair[0]), legacy.TextFromString(pair[1]))
		if err != nil {
			return nil, err
		}
		if next == nil {
			return nil, basePageToHtmPending("String.Replace returned null")
		}
		current = basePageToHtmCopy(next)
	}
	// This lookup is after all seven replacements, on every nonempty call.
	config, err := legacy.GetAppString(legacy.TextFromString("KL_In"), p.Config)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBasePageToHtmPending, err)
	}
	if len(config) == 0 {
		return current, nil
	}
	patterns := basePageToHtmSplit(basePageToHtmCopy(config))
	regex := p.RegexReplace
	if regex == nil {
		regex = basePageToHtmLiteralRegexReplace
	}
	for _, pattern := range patterns {
		next, err := regex(basePageToHtmCopy(current), basePageToHtmCopy(pattern), legacy.TextFromString("*"), BasePageToHtmRegexIgnoreCase)
		if err != nil {
			// Missing support never becomes a successful native regex exception.
			if errors.Is(err, ErrBasePageToHtmPending) || errors.Is(err, legacy.ErrAppSettingsPending) || errors.Is(err, legacy.ErrWAPFilterPatternPending) {
				return nil, err
			}
			var native *BasePageToHtmNativeRegexException
			if errors.As(err, &native) && native != nil {
				continue
			}
			return nil, err
		}
		if next == nil {
			return nil, basePageToHtmPending("Regex.Replace returned null")
		}
		current = basePageToHtmCopy(next)
	}
	return current, nil
}

func basePageToHtmPending(step string) error {
	return fmt.Errorf("%w: %s", ErrBasePageToHtmPending, step)
}

func basePageToHtmCopy(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func basePageToHtmSplit(value legacy.Text) []legacy.Text {
	var parts []legacy.Text
	start := 0
	for i := 0; i <= len(value); i++ {
		if i == len(value) || value[i] == '|' {
			parts = append(parts, basePageToHtmCopy(value[start:i]))
			start = i + 1
		}
	}
	return parts
}

func basePageToHtmLiteralReplace(value, old, replacement legacy.Text) (legacy.Text, error) {
	if value == nil || len(old) == 0 {
		return nil, basePageToHtmPending("literal String.Replace receiver/oldValue")
	}
	out := legacy.Text{}
	for i := 0; i < len(value); {
		if i+len(old) <= len(value) && slices.Equal(value[i:i+len(old)], old) {
			out = append(out, replacement...)
			i += len(old)
		} else {
			out = append(out, value[i])
			i++
		}
	}
	return out, nil
}

func basePageToHtmLiteralRegexReplace(value, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
	if value == nil || !textEqual(replacement, "*") || options != BasePageToHtmRegexIgnoreCase {
		return nil, basePageToHtmPending("literal Regex.Replace input/replacement/options")
	}
	if len(pattern) == 0 {
		// CLR regex advances empty matches by one UTF-16 code unit, not a rune.
		out := legacy.Text{'*'}
		for _, unit := range value {
			out = append(out, unit, '*')
		}
		return out, nil
	}
	for _, unit := range pattern {
		if unit >= 0xd800 && unit <= 0xdfff {
			continue
		}
		if unit >= 0x80 || unit >= 'A' && unit <= 'Z' || unit >= 'a' && unit <= 'z' {
			return nil, basePageToHtmPending("Regex.Replace literal current-culture casing")
		}
		switch unit {
		case '.', '$', '^', '{', '}', '[', ']', '(', ')', '|', '*', '+', '?', '\\':
			return nil, basePageToHtmPending("Regex.Replace general pattern")
		}
	}
	return basePageToHtmLiteralReplace(value, pattern, replacement)
}
