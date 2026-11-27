package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"regexp"
	"testing"
)

func referenceMemberMock(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, m
}

func TestWAPReferenceUserInfoVisitWritesMatchedRowsAndPartialFailure(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		rows                     int64
		updateError, insertError bool
	}{{"existing", 1, false, false}, {"duplicates", 2, false, false}, {"insert", 0, false, false}, {"update-error", 0, true, false}, {"insert-error", 0, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := referenceMemberMock(t)
			failure := errors.New("write failure")
			expect := m.ExpectExec(regexp.QuoteMeta(referenceUserInfoVisitUpdateSQL)).WithArgs(1000, 1001, 1002)
			if tc.updateError {
				expect.WillReturnError(failure)
			} else {
				expect.WillReturnResult(sqlmock.NewResult(0, tc.rows))
			}
			if !tc.updateError && tc.rows == 0 {
				e := m.ExpectExec(regexp.QuoteMeta(referenceUserInfoVisitInsertSQL)).WithArgs(1000, 1001, "viewer", 1002, "target")
				if tc.insertError {
					e.WillReturnError(failure)
				} else {
					e.WillReturnResult(sqlmock.NewResult(61, 1))
				}
			}
			err := c.SaveReferenceUserInfoVisit(context.Background(), 1000, 1001, 1002, legacy.TextFromString("viewer"), legacy.TextFromString("target"))
			if (tc.updateError || tc.insertError) && err != failure || !(tc.updateError || tc.insertError) && err != nil {
				t.Fatal(err)
			}
		})
	}
	c, _ := referenceMemberMock(t)
	c.userVisitWriteFoundRows = false
	if err := c.SaveReferenceUserInfoVisit(context.Background(), 1, 2, 3, nil, nil); !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
		t.Fatal(err)
	}
}

func TestWAPReferenceUserInfoZoneAndActionCommands(t *testing.T) {
	ctx := context.Background()
	c, m := referenceMemberMock(t)
	failure := errors.New("second statement")
	m.ExpectExec(regexp.QuoteMeta(referenceUserInfoZoneSQL)).WithArgs(1000, 1002).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(referenceUserInfoFlagSQL)).WithArgs("ZONE1002,", "127.0.0.1", 1000, 1001).WillReturnError(failure)
	if err := c.UpdateReferenceUserInfoZone(ctx, 1000, 1001, 1002, legacy.TextFromString("ZONE1002,"), legacy.TextFromString("127.0.0.1")); err != failure {
		t.Fatal(err)
	}
	// Exact SQL asserts state is assigned before increment, avoiding MySQL's double increment test.
	want := "UPDATE `wap_action` SET `state`=CASE WHEN `numFinish`+1>=`num` THEN 1 ELSE 0 END,`numFinish`=`numFinish`+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=?"
	m.ExpectExec(regexp.QuoteMeta(want)).WithArgs(1000, 1001, 4).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := c.UpdateReferenceUserInfoAction(ctx, 1000, 1001, 4); err != nil {
		t.Fatal(err)
	}
	m.ExpectExec(regexp.QuoteMeta(referenceUserInfoRewardSQL)).WithArgs(5, 6, 1000, 1001).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := c.RewardReferenceUserInfoActions(ctx, 1000, 1001, 5, 6); err != nil {
		t.Fatal(err)
	}
	m.ExpectExec(regexp.QuoteMeta(referenceUserInfoBankSQL)).WithArgs(1000, 1001, "action", "5", 1001, "viewer", "remark", "ip", 1001, 1000).WillReturnResult(sqlmock.NewResult(10, 1))
	x := legacy.TextFromString
	if err := c.SaveReferenceUserInfoBankLog(ctx, 1000, 1001, x("action"), x("5"), x("viewer"), x("remark"), x("ip")); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceUserInfoTodayCountTryParse(t *testing.T) {
	for _, cell := range []sql.NullString{{}, {String: "0", Valid: true}, {String: "9", Valid: true}, {String: "bad", Valid: true}, {String: "9223372036854775808", Valid: true}} {
		c, m := referenceMemberMock(t)
		rows := sqlmock.NewRows([]string{"count"})
		if cell.Valid {
			rows.AddRow(cell.String)
		} else {
			rows.AddRow(nil)
		}
		m.ExpectQuery(regexp.QuoteMeta(referenceUserInfoTodaySQL)).WithArgs(1000, 1002).WillReturnRows(rows)
		got, err := c.ReferenceUserInfoTodayCount(context.Background(), 1000, 1002)
		want := int64(0)
		if cell.String == "9" {
			want = 9
		}
		if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
}
