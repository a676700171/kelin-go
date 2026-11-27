package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceDateSecondsStrictBoundaries(t *testing.T) {
	cases := []struct {
		seconds     int64
		long, short string
	}{
		{-1 << 63, "1\u79d2", "1\u79d2"},
		{-1, "1\u79d2", "1\u79d2"},
		{0, "0\u79d2", "0\u79d2"},
		{1, "1\u79d2", "1\u79d2"},
		{60, "60\u79d2", "60\u79d2"},
		{61, "1\u52061\u79d2", "1\u5206\u949f"},
		{1800, "30\u52060\u79d2", "30\u5206\u949f"},
		{1859, "30\u520659\u79d2", "30\u5206\u949f"},
		{1860, "31\u52060\u79d2", "\u534a\u5c0f\u65f6"},
		{3600, "60\u52060\u79d2", "\u534a\u5c0f\u65f6"},
		{3659, "60\u520659\u79d2", "\u534a\u5c0f\u65f6"},
		{3660, "1\u5c0f\u65f61\u52060\u79d2", "1\u5c0f\u65f6"},
		{43200, "12\u5c0f\u65f60\u52060\u79d2", "12\u5c0f\u65f6"},
		{46799, "12\u5c0f\u65f659\u520659\u79d2", "12\u5c0f\u65f6"},
		{46800, "13\u5c0f\u65f60\u52060\u79d2", "\u534a\u5929"},
		{86400, "24\u5c0f\u65f60\u52060\u79d2", "\u534a\u5929"},
		{89999, "24\u5c0f\u65f659\u520659\u79d2", "\u534a\u5929"},
		{90000, "1\u59291\u5c0f\u65f60\u52060\u79d2", "\u6628\u5929"},
		{172799, "1\u592923\u5c0f\u65f659\u520659\u79d2", "\u6628\u5929"},
		{172800, "2\u59290\u5c0f\u65f60\u52060\u79d2", "\u524d\u5929"},
		{259199, "2\u592923\u5c0f\u65f659\u520659\u79d2", "\u524d\u5929"},
		{259200, "3\u59290\u5c0f\u65f60\u52060\u79d2", "3\u5929"},
		{604800, "7\u59290\u5c0f\u65f60\u52060\u79d2", "7\u5929"},
		{691199, "7\u592923\u5c0f\u65f659\u520659\u79d2", "7\u5929"},
		{691200, "8\u59290\u5c0f\u65f60\u52060\u79d2", "\u4e00\u5468"},
		{1296000, "15\u59290\u5c0f\u65f60\u52060\u79d2", "\u4e00\u5468"},
		{1382399, "15\u592923\u5c0f\u65f659\u520659\u79d2", "\u4e00\u5468"},
		{1382400, "16\u59290\u5c0f\u65f60\u52060\u79d2", "\u534a\u6708"},
		{2592000, "30\u59290\u5c0f\u65f60\u52060\u79d2", "\u534a\u6708"},
		{2678399, "30\u592923\u5c0f\u65f659\u520659\u79d2", "\u534a\u6708"},
		{2678400, "1\u4e2a\u67081\u59290\u5c0f\u65f60\u52060\u79d2", "1\u4e2a\u6708"},
		{31104000, "12\u4e2a\u67080\u59290\u5c0f\u65f60\u52060\u79d2", "12\u4e2a\u6708"},
		{33695999, "12\u4e2a\u670829\u592923\u5c0f\u65f659\u520659\u79d2", "12\u4e2a\u6708"},
		{33696000, "1\u5e741\u4e2a\u67080\u59290\u5c0f\u65f60\u52060\u79d2", "1\u5e74"},
		{36561906, "1\u5e742\u4e2a\u67083\u59294\u5c0f\u65f65\u52066\u79d2", "1\u5e74"},
		{1<<63 - 1, "296533308798\u5e740\u4e2a\u670820\u592915\u5c0f\u65f630\u52067\u79d2", "296533308798\u5e74"},
	}
	for _, test := range cases {
		for _, mode := range []int32{0, 1, -1} {
			t.Run(fmt.Sprintf("%d/mode%d", test.seconds, mode), func(t *testing.T) {
				want := test.short
				if mode == 0 {
					want = test.long
				}
				got, err := WAPReferenceDateSecondsText(test.seconds, nil, mode)
				if err != nil || !slices.Equal(got, legacy.TextFromString(want)) {
					t.Fatalf("seconds %d mode %d = %q, %v; want %q", test.seconds, mode, got.String(), err, want)
				}
			})
		}
	}
}

func TestWAPReferenceDateTextDefaultChain(t *testing.T) {
	cases := []struct {
		ticks int64
		want  string
		err   error
	}{
		{0, "0\u79d2", nil},
		{1, "", legacy.ErrCLRFormat},
		{-1, "", legacy.ErrCLRFormat},
		{10, "", legacy.ErrCLRFormat},
		{15, "1\u79d2", nil},
		{-15, "1\u79d2", nil},
		{123, "1\u79d2", nil},
		{999, "9\u79d2", nil},
		{1000, "0\u79d2", nil},
		{-1000, "0\u79d2", nil},
		{9999999, "0\u79d2", nil},
		{10000001, "1\u79d2", nil},
		{-10000001, "1\u79d2", nil},
		{600000000, "60\u79d2", nil},
		{610000000, "1\u5206\u949f", nil},
	}
	for _, test := range cases {
		t.Run(fmt.Sprint(test.ticks), func(t *testing.T) {
			date := legacy.CLRDateTimeValue{Ticks: 1000000000000, Kind: 2}
			now := legacy.CLRDateTimeValue{Ticks: date.Ticks + test.ticks, Kind: 1}
			got, err := WAPReferenceDateText(date, now, nil, 1)
			if !errors.Is(err, test.err) || !slices.Equal(got, legacy.TextFromString(test.want)) && test.err == nil || test.err != nil && got != nil {
				t.Fatalf("default chain = %q, %v; want %q, %v", got.String(), err, test.want, test.err)
			}
		})
	}
}

func TestWAPReferenceDateTextDefaultBuffer(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{0, "0"}, {math.Copysign(0, -1), "0"}, {1, "1"}, {-1, "-1"},
		{1e-7, "1E-07"}, {-1e-7, "-1E-07"}, {1.5e-6, "1.5E-06"},
		{0.0001, "0.0001"}, {0.125, "0.125"}, {1.234567890123456, "1.23456789012346"},
		{100000000000, "100000000000"},
		{251456006179.8125, "251456006179.813"}, {-251456006179.8125, "-251456006179.813"},
		{math.Nextafter(251456006179.8125, 0), "251456006179.812"},
		{math.Nextafter(251456006179.8125, math.Inf(1)), "251456006179.813"},
		{math.Nextafter(-251456006179.8125, 0), "-251456006179.812"},
		{math.Nextafter(-251456006179.8125, math.Inf(-1)), "-251456006179.813"},
	}
	for _, test := range cases {
		got, err := wapReferenceDateDefaultDoubleText(test.value)
		if err != nil || !slices.Equal(got, legacy.TextFromString(test.want)) {
			t.Fatalf("G15 %016X = %q, %v; want %q", math.Float64bits(test.value), got.String(), err, test.want)
		}
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64} {
		if got, err := wapReferenceDateDefaultDoubleText(value); got != nil || !errors.Is(err, ErrWAPReferenceDateTextPending) {
			t.Fatalf("outside DateTime seconds = %v, %v", got, err)
		}
	}
}

func TestWAPReferenceDateTextUTF16SplitAndErrors(t *testing.T) {
	failure := errors.New("default Double.ToString failure")
	now, date := legacy.CLRDateTimeValue{Ticks: 10000001}, legacy.CLRDateTimeValue{Ticks: 0}
	ticks := now.Ticks - date.Ticks
	expectedSeconds := float64(ticks) * 1e-7
	cases := []struct {
		text   legacy.Text
		format error
		want   string
		err    error
	}{
		{nil, nil, "", legacy.ErrCLRNullString},
		{legacy.Text{}, nil, "", legacy.ErrCLRFormat},
		{legacy.TextFromString("1E-07"), nil, "", legacy.ErrCLRFormat},
		{legacy.TextFromString("1.5E-06"), nil, "1\u79d2", nil},
		{legacy.TextFromString("-1.5E-06"), nil, "1\u79d2", nil},
		{legacy.TextFromString("+42.75"), nil, "42\u79d2", nil},
		{legacy.Text{'4', '2', 0, '.', 0xd800}, nil, "42\u79d2", nil},
		{legacy.Text{0xd800, '.', '1'}, nil, "", legacy.ErrCLRFormat},
		{legacy.TextFromString("9223372036854775808.9"), nil, "", legacy.ErrCLROverflow},
		{legacy.TextFromString("-9223372036854775809"), nil, "", legacy.ErrCLROverflow},
		{legacy.TextFromString("ignored"), failure, "", failure},
	}
	for i, test := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			calls := 0
			original := slices.Clone(test.text)
			got, err := WAPReferenceDateTextWithSteps(date, now, legacy.Text{0xd800}, 1, WAPReferenceDateTextSteps{
				DefaultDoubleText: func(seconds float64) (legacy.Text, error) {
					calls++
					if math.Float64bits(seconds) != math.Float64bits(expectedSeconds) {
						t.Fatal("TotalSeconds division/integer truncation replaced multiplication")
					}
					return test.text, test.format
				},
			})
			if calls != 1 || !errors.Is(err, test.err) || test.err == nil && !slices.Equal(got, legacy.TextFromString(test.want)) || test.err != nil && got != nil {
				t.Fatalf("Split/Parse = %q, %v; want %q, %v", got.String(), err, test.want, test.err)
			}
			if !slices.Equal(test.text, original) {
				t.Fatal("Split modified the formatter's UTF16 buffer")
			}
		})
	}
	if got, err := WAPReferenceDateTextWithSteps(date, now, nil, 0, WAPReferenceDateTextSteps{}); got != nil || !errors.Is(err, ErrWAPReferenceDateTextPending) {
		t.Fatalf("unbound formatter = %v, %v", got, err)
	}
}

func TestWAPReferenceDateTextDateRangeAndKind(t *testing.T) {
	valid := legacy.CLRDateTimeValue{Ticks: 10000000000}
	for _, invalid := range []legacy.CLRDateTimeValue{{Ticks: -1}, {Ticks: legacy.CLRDateTimeMaxTicks + 1}, {Kind: -1}, {Kind: 3}} {
		for _, invalidNow := range []bool{false, true} {
			date, now := invalid, valid
			if invalidNow {
				date, now = valid, invalid
			}
			calls := 0
			got, err := WAPReferenceDateTextWithSteps(date, now, nil, 0, WAPReferenceDateTextSteps{
				DefaultDoubleText: func(float64) (legacy.Text, error) { calls++; return legacy.TextFromString("1"), nil },
			})
			if got != nil || !errors.Is(err, invalid.Validate()) || calls != 0 {
				t.Fatalf("invalid date = %v, %v, calls %d", got, err, calls)
			}
		}
	}
	for dateKind := int32(0); dateKind < 3; dateKind++ {
		for nowKind := int32(0); nowKind < 3; nowKind++ {
			got, err := WAPReferenceDateText(legacy.CLRDateTimeValue{Ticks: 0, Kind: dateKind}, legacy.CLRDateTimeValue{Ticks: 10000000, Kind: nowKind}, nil, 1)
			if err != nil || got.String() != "1\u79d2" {
				t.Fatalf("Kind altered civil subtraction = %q, %v", got.String(), err)
			}
		}
	}
}

func TestWAPReferenceDateTextFrameworkSecondsVectors(t *testing.T) {
	path := filepath.Join("testdata", "reference_date_seconds_20261109.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "B4E49919A6D9A9AA3FA5A794D3C4888C1C52160FBDA16EAE73DCC81D3E22B801" {
		t.Fatal("Framework seconds fixture differs from pinned native capture")
	}
	var fixture struct {
		Runtime string `json:"runtime"`
		Culture string `json:"culture"`
		Cases   []struct {
			Ticks  string `json:"ticks"`
			Bits   string `json:"bits"`
			Text   string `json:"text"`
			Head   string `json:"head"`
			Parsed string `json:"parsed"`
			Error  string `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fixture.Runtime, "4.0.30319.") || fixture.Culture != "zh-CN" || len(fixture.Cases) != 61513 {
		t.Fatalf("native fixture scope = %q/%q/%d", fixture.Runtime, fixture.Culture, len(fixture.Cases))
	}
	errorClass := func(err error) string {
		switch {
		case err == nil:
			return ""
		case errors.Is(err, legacy.ErrCLRFormat):
			return "System.FormatException"
		case errors.Is(err, legacy.ErrCLROverflow):
			return "System.OverflowException"
		case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
			return "System.ArgumentNullException"
		default:
			return err.Error()
		}
	}
	for i, test := range fixture.Cases {
		ticks, err := strconv.ParseInt(test.Ticks, 10, 64)
		if err != nil || ticks < -legacy.CLRDateTimeMaxTicks || ticks > legacy.CLRDateTimeMaxTicks {
			t.Fatalf("case %d invalid ticks %q: %v", i, test.Ticks, err)
		}
		date, now := legacy.CLRDateTimeValue{Kind: 2}, legacy.CLRDateTimeValue{Kind: 1}
		if ticks < 0 {
			date.Ticks = -ticks
		} else {
			now.Ticks = ticks
		}
		subtracted, err := legacy.CLRDateTimeSubtract(now, date)
		if err != nil || subtracted != ticks {
			t.Fatalf("case %d subtraction = %d, %v", i, subtracted, err)
		}
		seconds := float64(subtracted) * 1e-7
		bits, err := strconv.ParseUint(test.Bits, 16, 64)
		if err != nil || math.Float64bits(seconds) != bits {
			t.Fatalf("case %d ticks %s TotalSeconds = %016X, want %s: %v", i, test.Ticks, math.Float64bits(seconds), test.Bits, err)
		}
		text, err := wapReferenceDateDefaultDoubleText(seconds)
		if err != nil || !slices.Equal(text, legacy.TextFromString(test.Text)) {
			t.Fatalf("case %d ticks %s default = %q, %v; Framework %q", i, test.Ticks, text.String(), err, test.Text)
		}
		head, err := wapReferenceDateSecondsHead(text)
		if err != nil || !slices.Equal(head, legacy.TextFromString(test.Head)) {
			t.Fatalf("case %d ticks %s Split = %q, %v; Framework %q", i, test.Ticks, head.String(), err, test.Head)
		}
		parsed, err := legacy.ParseCLRInt64ZhCN(head)
		if errorClass(err) != test.Error || err == nil && strconv.FormatInt(parsed, 10) != test.Parsed {
			t.Fatalf("case %d ticks %s Parse = %d, %v; Framework %q/%q", i, test.Ticks, parsed, err, test.Parsed, test.Error)
		}
		got, chainErr := WAPReferenceDateText(date, now, nil, 1)
		if errorClass(chainErr) != test.Error || chainErr != nil && got != nil {
			t.Fatalf("case %d ticks %s default chain = %q, %v; Framework %q", i, test.Ticks, got.String(), chainErr, test.Error)
		}
		if chainErr == nil {
			want, err := WAPReferenceDateSecondsText(parsed, nil, 1)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("case %d ticks %s chain changed parsed seconds", i, test.Ticks)
			}
		}
	}
}
