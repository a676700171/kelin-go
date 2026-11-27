package legacy

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"
)

type visitFormatBox struct {
	Kind     string `json:"kind"`
	Units    Text   `json:"units"`
	Ticks    string `json:"ticks"`
	DateKind int32  `json:"date_kind"`
	Number   string `json:"number"`
}

func visitFormatOperand(t *testing.T, box visitFormatBox) any {
	t.Helper()
	switch box.Kind {
	case "null":
		return nil
	case "text":
		return box.Units
	case "datetime":
		ticks, err := strconv.ParseInt(box.Ticks, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return CLRDateTimeValue{Ticks: ticks, Kind: box.DateKind}
	case "int32", "int64":
		n, err := strconv.ParseInt(box.Number, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if box.Kind == "int32" {
			return int32(n)
		}
		return n
	default:
		t.Fatalf("unknown oracle operand %q", box.Kind)
		return nil
	}
}

func TestCLRVisitFormatOriginalFramework(t *testing.T) {
	data, err := os.ReadFile("testdata/clr_visit_format.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Culture      string `json:"culture"`
		ShortDate    string `json:"short_date"`
		LongTime     string `json:"long_time"`
		NegativeSign string `json:"negative_sign"`
		Dates        []struct {
			Input       visitFormatBox
			Midnight    Text
			General     Text
			ParsedTicks string `json:"parsed_ticks"`
			ParsedKind  int32  `json:"parsed_kind"`
		}
		Concats []struct {
			Operands []visitFormatBox
			Result   Text
		}
		Days []struct {
			Number int32
			Text   Text
			Parsed int32
		}
		Ints []struct {
			Number int32
			Text   Text
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Culture != "zh-CN" || fixture.ShortDate != "yyyy/M/d" || fixture.LongTime != "H:mm:ss" || fixture.NegativeSign != "-" || len(fixture.Dates) != 159 || len(fixture.Concats) != 20 {
		t.Fatal("original Framework formatting identity changed")
	}
	for i, item := range fixture.Dates {
		value := visitFormatOperand(t, item.Input).(CLRDateTimeValue)
		midnight, err := FormatCLRVisitDateZhCN(TextFromString("{0:yyy-MM-dd 00:00:00}"), value)
		if err != nil || !slices.Equal(midnight, item.Midnight) {
			t.Fatalf("date %d midnight mismatch: %v", i, err)
		}
		general, err := FormatCLRVisitGeneralDateZhCN(value)
		if err != nil || !slices.Equal(general, item.General) {
			t.Fatalf("date %d general mismatch: %v", i, err)
		}
		parsed, err := ParseCLRVisitGeneralDateZhCN(general)
		if err != nil || strconv.FormatInt(parsed.Ticks, 10) != item.ParsedTicks || parsed.Kind != item.ParsedKind {
			t.Fatalf("date %d parse mismatch: %+v %v", i, parsed, err)
		}
	}
	for i, item := range fixture.Concats {
		values := make([]any, len(item.Operands))
		for j, box := range item.Operands {
			values[j] = visitFormatOperand(t, box)
		}
		text, err := ConcatCLRVisitBoxesZhCN(values)
		if err != nil || !slices.Equal(text, item.Result) {
			t.Fatalf("concat %d mismatch: %v", i, err)
		}
	}
	for _, item := range fixture.Days {
		text, err := FormatCLRVisitDayOfWeekZhCN(item.Number, TextFromString("d"))
		parsed, parseErr := ParseCLRVisitDayOfWeekZhCN(text)
		if err != nil || parseErr != nil || parsed != item.Parsed || !slices.Equal(text, item.Text) {
			t.Fatal("day mismatch")
		}
	}
	for _, item := range fixture.Ints {
		text, err := FormatCLRVisitInt32ZhCN(item.Number)
		if err != nil || !slices.Equal(text, item.Text) {
			t.Fatal("int mismatch")
		}
	}
}

func TestCLRVisitFormatBoundaries(t *testing.T) {
	for _, text := range []Text{nil, Text{}, TextFromString("2026/01/01 00:00:00"), TextFromString("2026/1/1 0:00:00.1"), TextFromString("2026-01-01"), TextFromString("2026/2/30 0:00:00")} {
		if _, err := ParseCLRVisitGeneralDateZhCN(text); !errors.Is(err, ErrCLRVisitFormatPending) {
			t.Fatalf("unverified parser input admitted: %v", text)
		}
	}
	if _, err := ConcatCLRVisitBoxesZhCN([]any{"Go string"}); !errors.Is(err, ErrCLRVisitFormatPending) {
		t.Fatal("unknown box admitted")
	}
	if _, err := FormatCLRVisitDateZhCN(TextFromString("{0:yyyy-MM-dd}"), CLRDateTimeValue{}); !errors.Is(err, ErrCLRVisitFormatPending) {
		t.Fatal("unknown format admitted")
	}
}
