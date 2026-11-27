package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPAttachmentReplyIndependentPlan(t *testing.T) {
	source := attachmentTestSource(" siteid=1000 and book_type ='bbsre' and book_id=-7")
	query, args, err := planWAPAttachmentReplyQuery(source)
	if err != nil || !reflect.DeepEqual(args, []any{"1000", "-7"}) || !strings.Contains(query, "WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `book_id`=CAST(? AS DECIMAL(38,0)) ORDER BY `ID` ASC") || strings.Contains(query, "book_type`=") || strings.Contains(query, "LIMIT") {
		t.Fatal(query, args, err)
	}
	if _, _, err := planWAPAttachmentQuery(source); !errors.Is(err, ErrWAPAttachmentStoragePending) {
		t.Fatal("old post read scope widened", err)
	}
	for _, where := range []string{
		"book_type='bbsre' and book_id=7", "siteid=1000 and book_type='bbs' and book_id=7", "siteid='1000' and book_type='bbsre' and book_id=7",
		"siteid=1000 and book_type='bbsre' and book_id=7 OR 1=1", "siteid=1000 and book_type='bbsre' and book_id=9223372036854775808",
	} {
		if _, _, err := planWAPAttachmentReplyQuery(attachmentTestSource(where)); !errors.Is(err, ErrWAPAttachmentStoragePending) {
			t.Fatal(where, err)
		}
	}
}

func TestWAPAttachmentReplySavedPoolTypeFilterAndEmpty(t *testing.T) {
	for _, empty := range []bool{true, false} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db2, unused, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db2.Close()
		current := &WAPBLLConnection{CommandDB: db}
		runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return current, nil }}
		bll, err := runtime.NewAttachmentBLL(context.Background(), legacy.TextFromString("saved"))
		if err != nil {
			t.Fatal(err)
		}
		current = &WAPBLLConnection{CommandDB: db2}
		where := " siteid=1000 and book_type ='bbsre' and book_id=7"
		query, _, err := planWAPAttachmentReplyQuery(attachmentTestSource(where))
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRows(strings.Split(wapAttachmentColumns, ","))
		if !empty {
			fixture := func(id int64, typ string) []driver.Value {
				return []driver.Value{id, int64(1000), int64(23), int64(7), "title", ".zip", "12K", typ, "abcde", "content", int64(8), "p", "s", "n", nil}
			}
			rows.AddRow(fixture(1, "bbs")...).AddRow(fixture(2, "BBSRE ")...).AddRow(fixture(3, "\uff22\uff22\uff33\uff32\uff25")...)
		}
		mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs("1000", "7").WillReturnRows(rows).RowsWillBeClosed()
		list, err := bll.GetReplyListVo(legacy.TextFromString(where))
		if err != nil {
			t.Fatal(err)
		}
		if empty && list != nil || !empty && (list == nil || len(list.Rows) != 2 || list.Rows[0].ID != 2 || list.Rows[1].ID != 3) {
			t.Fatal(empty, list)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal("refreshed saved attachment pool", err)
		}
	}
}
