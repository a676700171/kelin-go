package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func referenceGuestbookModelTestRow() referenceUserInfoRow {
	row := referenceUserInfoRow{}
	for key, value := range map[string]string{"id": "9", "siteid": "1000", "userid": "42", "fromuserid": "23", "fromnickname": "author", "content": "raw", "addtime": "2026-11-09 12:34:56.345", "ischeck": "1"} {
		row[key] = sql.NullString{String: value, Valid: true}
	}
	return row
}

func TestWAPReferenceGuestbookGetModelStrictMapping(t *testing.T) {
	for _, key := range []string{"id", "siteid", "userid", "fromuserid", "addtime", "ischeck"} {
		t.Run(key, func(t *testing.T) {
			row := referenceGuestbookModelTestRow()
			row[key] = sql.NullString{String: "bad", Valid: true}
			if _, err := mapReferenceGuestbookModel(row); err == nil {
				t.Fatal("DAL Parse failure defaulted")
			}
			row[key] = sql.NullString{}
			if _, err := mapReferenceGuestbookModel(row); err != nil {
				t.Fatal("empty source value did not retain default", err)
			}
			delete(row, key)
			if _, err := mapReferenceGuestbookModel(row); err == nil {
				t.Fatal("missing column was accepted")
			}
		})
	}
	row := referenceGuestbookModelTestRow()
	item, err := mapReferenceGuestbookModel(row)
	if err != nil || item.ID != 9 || item.SiteID != 1000 || item.UserID != 42 || item.FromUserID != 23 || item.IsCheck != 1 || item.Content.String() != "raw" || item.AddTime.Ticks%10000000 != 0 {
		t.Fatal(item, err)
	}
}

func TestWAPReferenceGuestbookGetModelUpdateDeleteCommands(t *testing.T) {
	ctx := context.Background()
	c, m := referenceMemberMock(t)
	b := &WAPReferenceGuestbookBLL{connection: c}
	columns := []string{"id", "siteid", "userid", "fromuserid", "fromnickname", "content", "addtime", "ischeck"}
	m.ExpectQuery(regexp.QuoteMeta(referenceGuestbookModelSQL)).WithArgs(9).WillReturnRows(sqlmock.NewRows(columns))
	if item, err := b.GetModel(ctx, 9); err != nil || item != nil {
		t.Fatal(item, err)
	}
	m.ExpectQuery(regexp.QuoteMeta(referenceGuestbookModelSQL)).WithArgs(9).WillReturnRows(sqlmock.NewRows(columns).AddRow(9, 1000, 42, 23, "author", "old", "2026-11-09 12:34:56.345", 1))
	item, err := b.GetModel(ctx, 9)
	if err != nil || item == nil {
		t.Fatal(item, err)
	}
	item.Content = legacy.TextFromString("new [img]face/0.gif[/img]")
	m.ExpectExec(regexp.QuoteMeta(referenceGuestbookUpdateSQL)).WithArgs(1000, 42, 23, "author", item.Content.String(), "2026-11-09 12:34:56.000", 1, 9).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := b.Update(ctx, item); err != nil {
		t.Fatal("zero affected update is not an error", err)
	}
	m.ExpectExec(regexp.QuoteMeta(referenceGuestbookDeleteSQL)).WithArgs(1000, 9, 42).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := c.DeleteReferenceGuestbook(ctx, 1000, 9, 42); err != nil {
		t.Fatal("zero affected delete is not an error", err)
	}
	failure := errors.New("statement failed")
	m.ExpectExec(regexp.QuoteMeta(referenceGuestbookDeleteSQL)).WithArgs(1000, 9, 42).WillReturnError(failure)
	if err := c.DeleteReferenceGuestbook(ctx, 1000, 9, 42); err != failure {
		t.Fatal(err)
	}
}
