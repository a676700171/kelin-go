package repository

import (
	"database/sql"
	"math"
	"testing"
	"time"
)

func TestNativeSigninNullArithmeticAndOverflowWitness(t *testing.T) {
	row := []sql.NullString{{String: "1", Valid: true}, {}, {String: "9", Valid: true}}
	if err := nativeSigninIncrement(row, 1, 5); err != nil || row[1].Valid {
		t.Fatal("NULL arithmetic changed", row, err)
	}
	row[1] = nativeSigninValue(int64(math.MaxInt64))
	if err := nativeSigninIncrement(row, 1, 1); err == nil {
		t.Fatal("overflow accepted before write")
	}
}
func TestNativeSigninClockPreservesOriginalGeneralDateSeconds(t *testing.T) {
	now := time.Date(2026, 11, 18, 1, 2, 3, 987654321, time.UTC)
	if got := nativeSigninClock(now); got != "2026-11-18 09:02:03" {
		t.Fatal(got)
	}
	value, err := nativeSigninTime(sql.NullString{String: "2026-11-18 09:02:03.125", Valid: true})
	if err != nil || value.Nanosecond() != 125000000 {
		t.Fatal(value, err)
	}
	nilDate, err := nativeSigninTime(sql.NullString{})
	if err != nil || nilDate.Year() != 1 {
		t.Fatal(nilDate, err)
	}
}
func TestNativeSigninReadConfigUsesTypedExactProjection(t *testing.T) {
	if _, err := nativeSigninConfig(make([]sql.NullString, 18)); err == nil {
		t.Fatal("incomplete configuration accepted")
	}
	row := make([]sql.NullString, 19)
	row[0] = nativeSigninValue(int64(71))
	row[1] = nativeSigninValue(int64(100))
	row[17] = nativeSigninValue(int64(1000))
	row[6] = nativeSigninValue("1.05")
	m, err := nativeSigninConfig(row)
	if err != nil || m.ID != 71 || m.SiteID != 1000 || m.Coin != 100 || m.Face != nil || m.CoinIncrease.String() != "1.05" {
		t.Fatal(m, err)
	}
}
func TestNativeSigninRequiresBoundPoolEvenForReads(t *testing.T) {
	if _, err := (NativeSigninRepository{}).Config(nil, 1000); err == nil {
		t.Fatal("nil context/pool produced page state")
	}
}
func TestNativeSigninEmptyPageAndStaleHintKeepOriginalNestedTopWindow(t *testing.T) {
	first, last, err := bbsListPageWindow(0, 10, 0)
	if err != nil || first != 0 || last != 10 {
		t.Fatal(first, last, err)
	}
	first, last, err = bbsListPageWindow(12, 10, 2)
	if err != nil || first != 20 || last != 2 {
		t.Fatal(first, last, err)
	}
}
