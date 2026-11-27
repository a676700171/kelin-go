package repository

import (
	"database/sql"
	"testing"
	"time"
)

func replyNextProfileCells() [10]sql.NullString {
	var cells [10]sql.NullString
	for i, value := range []string{"8", "7", "1", "city", "40", "50", "/bbs/head/60.gif", "rank", "1", "2026-11-17 12:00:00.123456"} {
		cells[i] = sql.NullString{String: value, Valid: true}
	}
	return cells
}
func TestReplyNextProfileExplicitCapturedFields(t *testing.T) {
	out, err := nativeReplyProfileCells(replyNextProfileCells(), 7, 8)
	if err != nil || out.UserID != 8 || out.SiteID != 7 || out.Sex != 1 || out.Money != 40 || out.Expr != 50 || out.City != "city" || out.HeadImg != "/bbs/head/60.gif" || out.IDName != "rank" || out.IsOnline != "1" || out.EndTime.Nanosecond() != 123456000 {
		t.Fatal(out, err)
	}
}
func TestReplyNextProfileMissingOptionalValuesPreserveModelDefaults(t *testing.T) {
	cells := replyNextProfileCells()
	for i := 2; i < len(cells); i++ {
		cells[i] = sql.NullString{}
	}
	out, err := nativeReplyProfileCells(cells, 7, 8)
	if err != nil || out.Sex != 0 || out.Money != 0 || out.Expr != 0 || out.IDName != "" || out.EndTime != time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatal(out, err)
	}
}
func TestReplyNextProfileRejectsCrossSiteAndMalformedNumeric(t *testing.T) {
	for _, index := range []int{0, 1, 2, 4, 5} {
		cells := replyNextProfileCells()
		cells[index] = sql.NullString{String: "not-integer", Valid: true}
		if _, err := nativeReplyProfileCells(cells, 7, 8); err == nil {
			t.Fatal(index)
		}
	}
	if _, err := nativeReplyProfileCells(replyNextProfileCells(), 9, 8); err == nil {
		t.Fatal("accepted different site")
	}
	if _, err := nativeReplyProfileCells(replyNextProfileCells(), 7, 9); err == nil {
		t.Fatal("accepted different author")
	}
}
