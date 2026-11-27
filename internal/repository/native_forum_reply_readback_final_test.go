package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeForumRepliesFinalInsertRequiresSameLeaseIdentityAndContent(t *testing.T) {
	for _, count := range []int64{1, 0} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		check, err := nativeReplyInsertProof("`qualified`.`wap_bbsre`", []string{"content", "ischeck"}, []any{"exact raw reply", int64(0)})(context.Background(), conn)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery("SELECT COUNT").WithArgs(int64(99), "exact raw reply", int64(0)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
		err = check(NativeForumReplyReceipt{Attempted: true, Rows: 1, Identity: 99})
		if (err == nil) != (count == 1) {
			t.Fatal("readback flag ignored stored result", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}

func TestNativeForumRepliesFinalUpdateRejectsChangedIdentityOrCounter(t *testing.T) {
	for _, after := range []struct{ id, count int64 }{{9, 5}, {10, 5}, {9, 6}} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		query := "SELECT id,numFinish FROM test WHERE id=? ORDER BY id"
		mock.ExpectQuery("SELECT id,numFinish").WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"id", "numFinish"}).AddRow(int64(9), int64(4)))
		verify, err := nativeReplyUpdateProof(query, []any{int64(9)}, func(row *nativeCommonRow) error { return nativeReplyAddCell(row, "numFinish", 1) })(context.Background(), conn)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery("SELECT id,numFinish").WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"id", "numFinish"}).AddRow(after.id, after.count))
		err = verify(NativeForumReplyReceipt{Attempted: true, Rows: 1})
		if (err == nil) != (after.id == 9 && after.count == 5) {
			t.Fatal("same row complete readback not enforced", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}
