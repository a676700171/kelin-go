package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func TestCLRGroupBuyAddDaysAgainstFramework(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_group_buy_add_days.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "041C6CF295064D4C30D2CFC5E340CD68608B787F5BF87928D0BEDD1DE4382AD5" {
		t.Fatal("closed Framework AddDays fixture changed", err)
	}
	var fixture struct {
		Framework string
		Culture   string
		Cases     []struct {
			Name        string
			Ticks       string
			Kind        int32
			Days        int32
			Months      *int32
			ResultTicks *string `json:"result_ticks"`
			ResultKind  *int32  `json:"result_kind"`
			Exception   *string
			Parameter   *string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Framework != "4.0.30319.42000" || fixture.Culture != "zh-CN" || len(fixture.Cases) != 1107 {
		t.Fatal("Framework AddDays fixture scope differs")
	}
	seen := make(map[string]bool)
	success, rejected, months := 0, 0, 0
	for _, c := range fixture.Cases {
		if seen[c.Name] {
			t.Fatal("duplicate native case", c.Name)
		}
		seen[c.Name] = true
		ticks, err := strconv.ParseInt(c.Ticks, 10, 64)
		if err != nil {
			t.Fatal(c.Name, err)
		}
		if c.Months != nil {
			months++
			if *c.Months*int32(30) != c.Days {
				t.Fatal("unchecked month product differs", c.Name)
			}
		}
		got, err := CLRDateTimeAddWholeDays(CLRDateTimeValue{Ticks: ticks, Kind: c.Kind}, c.Days)
		if c.Exception != nil {
			rejected++
			if *c.Exception != "System.ArgumentOutOfRangeException" || c.Parameter == nil || *c.Parameter != "value" || c.ResultTicks != nil || c.ResultKind != nil || !errors.Is(err, ErrLegacyDateRange) || got != (CLRDateTimeValue{}) {
				t.Fatalf("%s: native failure differs: %+v %v", c.Name, got, err)
			}
			continue
		}
		success++
		if err != nil || c.ResultTicks == nil || c.ResultKind == nil || strconv.FormatInt(got.Ticks, 10) != *c.ResultTicks || got.Kind != *c.ResultKind {
			t.Fatalf("%s: native result differs: %+v %v", c.Name, got, err)
		}
	}
	if success != 528 || rejected != 579 || months != 39 {
		t.Fatal("native success/failure/month inventory differs", success, rejected, months)
	}
}

func TestCLRGroupBuyAddDaysRejectsInvalidModel(t *testing.T) {
	for _, c := range []struct {
		value CLRDateTimeValue
		want  error
	}{
		{CLRDateTimeValue{Ticks: -1}, ErrLegacyDateRange},
		{CLRDateTimeValue{Ticks: CLRDateTimeMaxTicks + 1}, ErrLegacyDateRange},
		{CLRDateTimeValue{Kind: -1}, ErrCLRDateTimeKind},
		{CLRDateTimeValue{Kind: 3}, ErrCLRDateTimeKind},
	} {
		if _, err := CLRDateTimeAddWholeDays(c.value, 0); !errors.Is(err, c.want) {
			t.Fatalf("invalid model %+v: %v", c.value, err)
		}
	}
}
