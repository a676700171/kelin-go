package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
)

func TestCLRMembershipFormatAgainstFramework(t *testing.T) {
	const hash = "55E9E3FC579DCECF41C6B05ABB0CFA0F082AB36153BCD4AE2931498D365137C3"
	raw, err := os.ReadFile("testdata/csharp_membership_format.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original Framework primitive evidence changed", err)
	}
	var f struct {
		Framework string
		Culture   struct {
			Name          string `json:"name"`
			Calendar      string `json:"calendar"`
			Negative      Text   `json:"negative_sign"`
			Positive      Text   `json:"positive_sign"`
			Digits        []Text `json:"native_digits"`
			DateSeparator Text   `json:"date_separator"`
		} `json:"format_culture"`
		Fixed []struct {
			Bits   string
			Text   Text `json:"f0"`
			Parsed string
		}
		Integers []struct {
			Value string
			Text  Text
		}
		Dates []struct {
			Ticks string
			Kind  int32
			Text  Text
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Framework != "4.0.30319.42000" || f.Culture.Name != "zh-CN" || f.Culture.Calendar != "System.Globalization.GregorianCalendar" || len(f.Fixed) != 2604 || len(f.Integers) != 7 || len(f.Dates) != 21 {
		t.Fatal("Framework primitive scope differs")
	}
	if !slices.Equal(f.Culture.Negative, TextFromString("-")) || !slices.Equal(f.Culture.Positive, TextFromString("+")) || !slices.Equal(f.Culture.DateSeparator, TextFromString("/")) || len(f.Culture.Digits) != 10 {
		t.Fatal("Framework culture metadata differs")
	}
	for i, digit := range f.Culture.Digits {
		if !slices.Equal(digit, TextFromString(strconv.Itoa(i))) {
			t.Fatal("Framework native digits differ", i)
		}
	}
	for _, c := range f.Fixed {
		bits, err := strconv.ParseUint(c.Bits, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		got, err := FormatCLRMembershipDoubleZhCN(math.Float64frombits(bits), TextFromString("f0"))
		if err != nil || !slices.Equal(got, c.Text) {
			t.Fatalf("f0 %s got %q want %q: %v", c.Bits, got.String(), c.Text.String(), err)
		}
		parsed, err := ParseCLRMembershipInt64ZhCN(got)
		if err != nil || strconv.FormatInt(parsed, 10) != c.Parsed {
			t.Fatal("f0 -> CLR Int64.Parse differs", c.Bits, err)
		}
	}
	for _, c := range f.Integers {
		value, err := strconv.ParseInt(c.Value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		got, err := FormatCLRMembershipInt64ZhCN(value)
		if err != nil || !slices.Equal(got, c.Text) {
			t.Fatal("Int64.ToString differs", c.Value, err)
		}
	}
	for _, c := range f.Dates {
		ticks, err := strconv.ParseInt(c.Ticks, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		got, err := FormatCLRMembershipDateZhCN(TextFromString("{0:yyyy-MM-dd}"), CLRDateTimeValue{Ticks: ticks, Kind: c.Kind})
		if err != nil || !slices.Equal(got, c.Text) {
			t.Fatal("civil date formatting differs", c.Ticks, c.Kind, got.String(), err)
		}
	}
}
