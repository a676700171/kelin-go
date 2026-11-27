package repository

import (
	"database/sql"
	"testing"
)

func replyNextProofRow(columns, values []string) nativeCommonRow {
	row := nativeCommonRow{columns: columns}
	for _, value := range values {
		row.values = append(row.values, sql.NullString{String: value, Valid: true})
	}
	return row
}
func TestReplyNextProofAddPreservesNULLAndRejectsBIGINTOverflow(t *testing.T) {
	row := replyNextProofRow([]string{"money"}, []string{"9223372036854775807"})
	if err := nativeReplyAddCell(&row, "money", 1); err == nil {
		t.Fatal("accepted overflow")
	}
	row.values[0] = sql.NullString{}
	if err := nativeReplyAddCell(&row, "money", 3); err != nil || row.values[0].Valid {
		t.Fatal(row, err)
	}
	row.values[0] = sql.NullString{String: "1", Valid: true}
	if err := nativeReplyAddCell(&row, "money", -2); err != nil || row.values[0].String != "-1" {
		t.Fatal(row, err)
	}
}
func TestReplyNextProofActionUsesOldNumFinishForThreshold(t *testing.T) {
	for _, test := range []struct{ count, num, want string }{{"3", "5", "0"}, {"4", "5", "1"}, {"5", "5", "1"}} {
		row := replyNextProofRow([]string{"id", "numFinish", "num", "state"}, []string{"9", test.count, test.num, "0"})
		if err := nativeReplyActionCell(&row); err != nil || row.values[3].String != test.want {
			t.Fatal(row, err)
		}
	}
	row := replyNextProofRow([]string{"numFinish", "num", "state"}, []string{"4", "5", "1"})
	row.values[0] = sql.NullString{}
	if err := nativeReplyActionCell(&row); err != nil || row.values[0].Valid || row.values[2].String != "0" {
		t.Fatal(row, err)
	}
}
func TestReplyNextProofMemberChangesAllOriginalCells(t *testing.T) {
	row := replyNextProofRow([]string{"id", "money", "expR", "bbsReCount", "actionstate"}, []string{"8", "40", "50", "9", "0"})
	count := int64(10)
	if err := nativeReplyMemberChange(-3, 4, &count, true)(&row); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"8", "37", "54", "10", "1"} {
		if row.values[i].String != want {
			t.Fatal(row)
		}
	}
}
