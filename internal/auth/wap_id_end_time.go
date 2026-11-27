package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPIDEndTimePending = errors.New("original showIDEndTime reached dependency is missing")

type WAPIDEndTimeSteps struct {
	Int64Text  func(int64) (legacy.Text, error)
	Now        func() (legacy.CLRDateTimeValue, error)
	DateText   func(legacy.Text, legacy.CLRDateTimeValue) (legacy.Text, error)
	FixedText  func(float64, legacy.Text) (legacy.Text, error)
	ParseInt64 func(legacy.Text) (int64, error)
	// Observers cannot substitute an arithmetic result or create a dependency.
	ObservedSubtract  func(legacy.CLRDateTimeValue, legacy.CLRDateTimeValue, int64) error
	ObservedTotalDays func(int64, float64) error
}

func wapIDEndTimePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPIDEndTimePending, stage)
}

func wapIDEndTimeEqual(site, user int64, p WAPIDEndTimeSteps) (bool, error) {
	if p.Int64Text == nil {
		return false, wapIDEndTimePending("siteid.ToString")
	}
	siteText, err := p.Int64Text(site)
	if err != nil {
		return false, err
	}
	userText, err := p.Int64Text(user)
	if err != nil {
		return false, err
	}
	return (siteText == nil) == (userText == nil) && slices.Equal(siteText, userText), nil
}

func wapIDEndTimeDays(end legacy.CLRDateTimeValue, p WAPIDEndTimeSteps) (int64, error) {
	if p.Now == nil {
		return 0, wapIDEndTimePending("DateTime.Now")
	}
	now, err := p.Now()
	if err != nil {
		return 0, err
	}
	ticks, err := legacy.CLRDateTimeSubtract(end, now)
	if err != nil {
		return 0, err
	}
	if p.ObservedSubtract != nil {
		if err := p.ObservedSubtract(end, now, ticks); err != nil {
			return 0, err
		}
	}
	days := legacy.CLRTimeSpanTotalDays(ticks)
	if p.ObservedTotalDays != nil {
		if err := p.ObservedTotalDays(ticks, days); err != nil {
			return 0, err
		}
	}
	if p.FixedText == nil {
		return 0, wapIDEndTimePending("Double.ToString f0 CurrentCulture")
	}
	text, err := p.FixedText(days, legacy.TextFromString("f0"))
	if err != nil {
		return 0, err
	}
	if p.ParseInt64 == nil {
		return 0, wapIDEndTimePending("Int64.Parse CurrentCulture")
	}
	return p.ParseInt64(text)
}

func ShowWAPIDEndTime(site, user int64, end legacy.CLRDateTimeValue, p WAPIDEndTimeSteps) (int64, error) {
	equal, err := wapIDEndTimeEqual(site, user, p)
	if err != nil {
		return 0, err
	}
	if equal || end.Ticks == 0 {
		end = legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks}
	}
	return wapIDEndTimeDays(end, p)
}

// lang is an unused original argument; the original output remains Chinese.
// Unlimited text shortcuts do not format a date, sample Now or parse a number.
func ShowWAPIDEndTimeText(site, user int64, end legacy.CLRDateTimeValue, lang legacy.Text, p WAPIDEndTimeSteps) (legacy.Text, error) {
	equal, err := wapIDEndTimeEqual(site, user, p)
	if err != nil {
		return nil, err
	}
	if equal || end.Ticks == 0 {
		return legacy.TextFromString("\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650"), nil
	}
	if p.DateText == nil {
		return nil, wapIDEndTimePending("String.Format yyyy-MM-dd CurrentCulture")
	}
	date, err := p.DateText(legacy.TextFromString("{0:yyyy-MM-dd}"), end)
	if err != nil {
		return nil, err
	}
	prefix := concatWAPGateText(legacy.TextFromString("\u6709\u6548\u671f\u81f3:"), date)
	days, err := wapIDEndTimeDays(end, p)
	if err != nil {
		return nil, err
	}
	if p.Int64Text == nil {
		return nil, wapIDEndTimePending("boxed Int64.ToString CurrentCulture")
	}
	number, err := p.Int64Text(days)
	if err != nil {
		return nil, err
	}
	label := " \u5df2\u8fc7:"
	if days >= 1 {
		label = " \u8fd8\u6709:"
	}
	return concatWAPGateText(prefix, legacy.TextFromString(label), number, legacy.TextFromString("\u5929")), nil
}
