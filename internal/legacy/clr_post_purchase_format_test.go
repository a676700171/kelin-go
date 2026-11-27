package legacy

import (
	"errors"
	"testing"
	"time"
)

func TestCLRPostPurchaseClockUsesTwelveHourCivilFields(t *testing.T) {
	for _, c := range []struct {
		Hour int
		Want string
	}{{0, "20261101120102"}, {12, "20261101120102"}, {13, "20261101010102"}, {23, "20261101110102"}} {
		date := time.Date(2026, 11, 1, c.Hour, 1, 2, 999999900, time.UTC)
		value := CLRDateTimeValue{Ticks: (date.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100), Kind: 2}
		got, err := FormatCLRPostPurchaseDateZhCN(TextFromString("yyyyMMddhhmmss"), value)
		if err != nil || got.String() != c.Want {
			t.Fatal("original 12-hour date pattern changed", got.String(), err)
		}
	}
	if _, err := FormatCLRPostPurchaseDateZhCN(TextFromString("yyyyMMddHHmmss"), CLRDateTimeValue{}); !errors.Is(err, ErrCLRPostPurchaseFormatPending) {
		t.Fatal("unverified uppercase HH accepted", err)
	}
	for _, value := range []CLRDateTimeValue{{Ticks: -1}, {Ticks: CLRDateTimeMaxTicks + 1}, {Kind: 3}} {
		if _, err := FormatCLRPostPurchaseDateZhCN(TextFromString("yyyyMMddhhmmss"), value); err == nil {
			t.Fatal("invalid CLR date accepted")
		}
	}
}
