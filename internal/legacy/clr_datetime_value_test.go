package legacy

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"
)

func TestCLRDateTimeTicksArithmeticAgainstExpiryOracle(t *testing.T) {
	raw, err := os.ReadFile("../auth/testdata/csharp_wap_id_end_time.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Events []struct {
				Stage     string `json:"stage"`
				Bits      string `json:"bits"`
				Ticks     *int64 `json:"ticks"`
				NowTicks  *int64 `json:"now_ticks"`
				SpanTicks *int64 `json:"span_ticks"`
				Kind      *int32 `json:"kind"`
				Completed bool   `json:"completed"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f.Cases) != 623 {
		t.Fatal("expiry ticks evidence incomplete", err)
	}
	compared := 0
	for _, c := range f.Cases {
		var span int64
		for _, e := range c.Events {
			if !e.Completed {
				continue
			}
			if e.Stage == "subtract" {
				got, err := CLRDateTimeSubtract(CLRDateTimeValue{*e.Ticks, *e.Kind}, CLRDateTimeValue{Ticks: *e.NowTicks})
				if err != nil || got != *e.SpanTicks {
					t.Fatal("full-range DateTime.Subtract differs", got, err)
				}
				span = got
			}
			if e.Stage == "total" {
				got := CLRTimeSpanTotalDays(span)
				if fmt.Sprintf("%016X", math.Float64bits(got)) != e.Bits {
					t.Fatal("TimeSpan.TotalDays double bits differ", span, e.Bits, got)
				}
				compared++
			}
		}
	}
	if compared < 300 {
		t.Fatal("missing completed wide-range arithmetic captures", compared)
	}
}

func TestCLRBusinessDateTimeCivilTicksAndKind(t *testing.T) {
	for _, kind := range []int32{0, 1, 2} {
		for _, date := range []time.Time{time.Date(1, 1, 1, 0, 0, 0, 0, Shanghai()), time.Date(9999, 12, 31, 23, 59, 59, 999999900, Shanghai()), time.Date(1989, 4, 16, 3, 0, 0, 123456789, Shanghai()), time.Date(1800, 1, 1, 0, 0, 0, 0, Shanghai())} {
			value, err := CLRBusinessDateTime(date, kind)
			if err != nil || value.Kind != kind {
				t.Fatal(value, err)
			}
			civil := date.In(Shanghai())
			expected := (time.Date(civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second(), 0, time.UTC).Unix()+62135596800)*10000000 + int64(civil.Nanosecond()/100)
			if value.Ticks != expected {
				t.Fatal("business civil ticks/100ns quantization differs", value, expected)
			}
		}
	}
	for _, value := range []CLRDateTimeValue{{Ticks: -1}, {Ticks: CLRDateTimeMaxTicks + 1}, {Kind: 3}, {Kind: -1}} {
		if value.Validate() == nil {
			t.Fatal("invalid CLR value accepted", value)
		}
	}
	if _, err := CLRBusinessDateTime(time.Date(10000, 1, 1, 0, 0, 0, 0, Shanghai()), 0); !errors.Is(err, ErrLegacyDateRange) {
		t.Fatal("out-of-range date accepted", err)
	}
	min, max := CLRDateTimeValue{}, CLRDateTimeValue{Ticks: CLRDateTimeMaxTicks, Kind: 2}
	days, err := CLRDateTimeTotalDays(max, min)
	if err != nil || days < 3652058 {
		t.Fatal("wide date range was saturated as time.Duration", days, err)
	}
}
