package legacy

import (
	"testing"
	"time"
)

func TestBusinessCalendarIgnoresInputAndHostTimezone(t *testing.T) {
	previousLocal := time.Local
	defer func() { time.Local = previousLocal }()
	instant := time.Date(2024, 2, 29, 15, 30, 0, 0, time.UTC)
	var header string
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("server-west", -8*60*60), time.FixedZone("server-east", 13*60*60), Shanghai()} {
		time.Local = zone
		if BusinessNow().Location() != Shanghai() {
			t.Fatal("business clock depends on time.Local")
		}
		expires, err := AddLegacyYear(instant.In(zone))
		if err != nil || expires.Location().String() != "Asia/Shanghai" || expires.Day() != 28 || expires.Hour() != 23 {
			t.Fatalf("business zone drift: %v %v", expires, err)
		}
		wire := (SIDCookie{Name: "sidwap", Value: "token", Expires: &expires}).Header()
		if header != "" && wire != header {
			t.Fatal("cookie depends on machine timezone")
		}
		header = wire
	}
	if BusinessNow().Location().String() != "Asia/Shanghai" {
		t.Fatal("business clock uses host timezone")
	}
}

func TestEmbeddedShanghaiIncludesHistoricalDST(t *testing.T) {
	_, summer := time.Date(1991, 7, 1, 12, 0, 0, 0, Shanghai()).Zone()
	_, current := time.Date(2026, 7, 1, 12, 0, 0, 0, Shanghai()).Zone()
	if summer != 9*60*60 || current != 8*60*60 {
		t.Fatal("Asia/Shanghai was replaced by a fixed offset")
	}
}
