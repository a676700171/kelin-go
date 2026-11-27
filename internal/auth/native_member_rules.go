package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberRulesSource = errors.New("native member rules selected source is unavailable")
var ErrNativeMemberRulesSegment = errors.New("legacy System.IndexOutOfRangeException")

type NativeMemberRulesFailure string

const (
	NativeMemberRulesCountMismatch      NativeMemberRulesFailure = "COUNT_MISMATCH"
	NativeMemberRulesConfigurationError NativeMemberRulesFailure = "CONFIGURATION_ERROR"
)

// Tail is the actual reached conversion/format exception, never a Go-made CLR
// stack string. A page may already have appended Rows when this exception arose.
type NativeMemberRulesTail struct {
	Stage string
	Row   int
	Cause error
}

func (e *NativeMemberRulesTail) Error() string { return "native member rules failed at " + e.Stage }
func (e *NativeMemberRulesTail) Unwrap() error { return e.Cause }

type NativeMemberRulesImageRow struct {
	Range, Markup legacy.Text
}

type NativeMemberRulesImageSection struct {
	Rows    []NativeMemberRulesImageRow
	Failure NativeMemberRulesFailure
	Tail    *NativeMemberRulesTail
}

type NativeMemberRulesLevelRow struct {
	Range, Title, Level, Markup legacy.Text
}

type NativeMemberRulesLevelSection struct {
	Rows    []NativeMemberRulesLevelRow
	Failure NativeMemberRulesFailure
	Tail    *NativeMemberRulesTail
}

// The selected site is read through the existing original owner's-row mapper.
// Its raw UTF-16 properties must not be replaced with renamed request strings.
type NativeMemberRulesStore interface {
	ReadNativeMemberRulesSite(context.Context, int64, time.Time) (*WAPUserModel, error)
}

func nativeMemberRulesSplit(value legacy.Text, separator uint16) ([]legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := []legacy.Text{}
	start := 0
	for i := 0; i <= len(value); i++ {
		if i == len(value) || value[i] == separator {
			parts = append(parts, append(legacy.Text{}, value[start:i]...))
			start = i + 1
		}
	}
	return parts, nil
}

func nativeMemberRulesConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

func nativeMemberRulesColumns(config legacy.Text, needed int) ([][]legacy.Text, error) {
	segments, err := nativeMemberRulesSplit(config, '_')
	if err != nil {
		return nil, err
	}
	if len(segments) < needed {
		return nil, ErrNativeMemberRulesSegment
	}
	columns := make([][]legacy.Text, needed)
	for i := range columns {
		columns[i], err = nativeMemberRulesSplit(segments[i], '|')
		if err != nil {
			return nil, err
		}
	}
	return columns, nil
}

func nativeMemberRulesImageRows(thresholds, images []legacy.Text, prefix legacy.Text) (result NativeMemberRulesImageSection) {
	if len(thresholds) != len(images) {
		result.Failure = NativeMemberRulesCountMismatch
		return result
	}
	x := legacy.TextFromString
	for i, value := range thresholds {
		n, err := legacy.ParseCLRInt64ZhCN(value)
		if err == nil && (n < -2147483648 || n > 2147483647) {
			err = legacy.ErrCLROverflow
		}
		if err != nil {
			result.Failure, result.Tail = NativeMemberRulesConfigurationError, &NativeMemberRulesTail{"Int32 conversion", i, err}
			return result
		}
		// C#'s un-checked Int32 addition is intentional, including MAX -> MIN.
		lower := int32(n) + int32(1)
		rangeText := x(strconv.FormatInt(int64(lower), 10))
		format := nativeMemberRulesConcat(x("{0}:<img src=\""), prefix, x("{1}\" alt=\"{2}\"/><br/>"))
		args := []any{lower, images[i], images[i]}
		if i != len(thresholds)-1 {
			rangeText = nativeMemberRulesConcat(rangeText, x("-"), thresholds[i+1])
			format = nativeMemberRulesConcat(x("{0}-{1}:<img src=\""), prefix, x("{2}\" alt=\"{3}\"/><br/>"))
			args = []any{lower, thresholds[i+1], images[i], images[i]}
		}
		markup, err := legacy.FormatCLRRuleCompositeZhCN(format, args)
		if err != nil {
			result.Failure, result.Tail = NativeMemberRulesConfigurationError, &NativeMemberRulesTail{"String.Format", i, err}
			return result
		}
		result.Rows = append(result.Rows, NativeMemberRulesImageRow{slices.Clone(rangeText), markup})
	}
	return result
}

func ParseNativeMemberTimeRules(config, httpStart legacy.Text) NativeMemberRulesImageSection {
	columns, err := nativeMemberRulesColumns(config, 2)
	if err != nil {
		return NativeMemberRulesImageSection{Failure: NativeMemberRulesConfigurationError, Tail: &NativeMemberRulesTail{"time columns", -1, err}}
	}
	prefix := nativeMemberRulesConcat(httpStart, legacy.TextFromString("bbs/medal/"))
	return nativeMemberRulesImageRows(columns[0], columns[1], prefix)
}

func ParseNativeMemberLevelRules(config legacy.Text) (result NativeMemberRulesLevelSection) {
	columns, err := nativeMemberRulesColumns(config, 3)
	if err != nil {
		result.Failure, result.Tail = NativeMemberRulesConfigurationError, &NativeMemberRulesTail{"level columns", -1, err}
		return result
	}
	if len(columns[0]) != len(columns[1]) || len(columns[1]) != len(columns[2]) {
		result.Failure = NativeMemberRulesCountMismatch
		return result
	}
	x := legacy.TextFromString
	for i, value := range columns[0] {
		n, err := legacy.ParseCLRInt64ZhCN(value)
		if err != nil {
			result.Failure, result.Tail = NativeMemberRulesConfigurationError, &NativeMemberRulesTail{"Int64 conversion", i, err}
			return result
		}
		// This fixed format has no custom numeric spec. String arguments remain
		// unparsed UTF-16 data, including braces and the next raw upper boundary.
		rangeText := x(strconv.FormatInt(n+int64(1), 10))
		if i != len(columns[0])-1 {
			rangeText = nativeMemberRulesConcat(rangeText, x("-"), columns[0][i+1])
		}
		title, level := slices.Clone(columns[1][i]), slices.Clone(columns[2][i])
		markup := nativeMemberRulesConcat(rangeText, x(":"), title, x(":"), level, x("<br/>"))
		result.Rows = append(result.Rows, NativeMemberRulesLevelRow{slices.Clone(rangeText), title, level, markup})
	}
	return result
}

func ParseNativeMemberMedalRules(version legacy.Text) (money, experience NativeMemberRulesImageSection) {
	parse := func(thresholdIndex, imageIndex int32) NativeMemberRulesImageSection {
		thresholds, _ := nativeMemberRulesSplit(legacy.WAPSiteDefault(version, thresholdIndex).Replace("|", ","), ',')
		images, _ := nativeMemberRulesSplit(legacy.WAPSiteDefault(version, imageIndex).Replace("|", ","), ',')
		return nativeMemberRulesImageRows(thresholds, images, legacy.Text{})
	}
	// Each original try/catch is independent; do not stop after the money error.
	money = parse(42, 43)
	experience = parse(44, 45)
	return money, experience
}
