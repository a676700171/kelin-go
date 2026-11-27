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
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func attachmentTestSource(where string) legacy.Text {
	return legacy.TextFromString(auth.WAPAttachmentSelect + " FROM wap2_attachment  where " + where + " order by id asc")
}
func TestWAPAttachmentQueryProjectionOrderAndTypeComparison(t *testing.T) {
	source := attachmentTestSource(" book_type='bbs' and book_id=101")
	query, args, err := planWAPAttachmentQuery(source)
	if err != nil || !reflect.DeepEqual(args, []any{int64(101)}) || !strings.Contains(query, "`manual` AS `manual`") || strings.Contains(query, "LIMIT") || strings.Contains(query, "siteid") && !strings.Contains(query, "`siteid` AS `siteid`") {
		t.Fatal("attachment SQL plan", query, args, err)
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows(strings.Split(wapAttachmentColumns, ","))
	fixture := func(id int64, typ string) []driver.Value {
		return []driver.Value{id, int64(9999), int64(23), int64(101), "raw <title>", ".zip", "12K", typ, "abcde", "raw <content>", int64(8), "p", "s", "n", nil}
	}
	rows.AddRow(fixture(1, "news")...).AddRow(fixture(2, "BBS ")...).AddRow(fixture(3, "\uff22\uff22\uff33")...)
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(101)).WillReturnRows(rows).RowsWillBeClosed()
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
	bll, err := runtime.NewAttachmentBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := bll.GetListVo(legacy.TextFromString(" book_type='bbs' and book_id=101"))
	if err != nil || list == nil || len(list.Rows) != 2 || list.Rows[0].ID != 2 || list.Rows[1].ID != 3 || list.Rows[0].SiteID != 9999 || list.Rows[0].BookFile.String() != "        " || list.Rows[0].Manual == nil || len(list.Rows[0].Manual) != 0 {
		t.Fatal("native row mapping/filter/cross-site/raw file", list, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAttachmentQueryPendingPreservesNativeCause(t *testing.T) {
	for _, where := range []string{"book_id=101", "book_type='news' and book_id=101", "book_type='bbs' and book_id=101 OR 1=1", "book_type='bbs' and book_id='101'", "book_type='bbs' and book_id=1; UPDATE user SET money=0"} {
		if _, _, err := planWAPAttachmentQuery(attachmentTestSource(where)); !errors.Is(err, ErrWAPAttachmentStoragePending) {
			t.Fatal("unsupported SQL accepted", where, err)
		}
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := attachmentTestSource("book_type='bbs' and book_id=101")
	query, _, err := planWAPAttachmentQuery(source)
	if err != nil {
		t.Fatal(err)
	}
	cause := &mysql.MySQLError{Number: 1146, Message: "fixture missing table"}
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(101)).WillReturnError(cause)
	list, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPAttachmentList(context.Background(), 1, source)
	if list != nil || err != cause {
		t.Fatal("native missing-table cause became fake empty", list, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAttachmentBLLSavedProviderAndBinderOverrides(t *testing.T) {
	a := &WAPBLLConnection{}
	b := &WAPBLLConnection{}
	current := a
	resolves := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return current, nil }}
	first, err := runtime.NewAttachmentBLL(context.Background(), legacy.TextFromString("A"))
	if err != nil {
		t.Fatal(err)
	}
	current = b
	second, err := runtime.NewAttachmentBLL(context.Background(), legacy.TextFromString("B"))
	if err != nil {
		t.Fatal(err)
	}
	if first.connection != a || second.connection != b || runtime.LastAttachmentInstance().String() != "B" || resolves != 2 {
		t.Fatal("attachment saved provider/static")
	}
	token := &struct{}{}
	p := runtime.BindBookViewAttachment(context.Background(), auth.WAPBookViewAttachmentSteps{
		Construct: func(legacy.Text) (any, error) { return token, nil },
		GetList:   func(any, legacy.Text) (*auth.WAPAttachmentList, error) { return &auth.WAPAttachmentList{}, nil },
	})
	owner, err := p.Construct(nil)
	if err != nil || owner != token || resolves != 2 {
		t.Fatal("explicit constructor override overwritten")
	}
	list, err := p.GetList(nil, nil)
	if err != nil || list == nil {
		t.Fatal("explicit list override overwritten")
	}
	native := runtime.BindBookViewAttachment(context.Background(), auth.WAPBookViewAttachmentSteps{})
	if _, err := native.GetList(nil, nil); err != legacy.ErrCLRNullString {
		t.Fatal("nil BLL became pending", err)
	}
}
