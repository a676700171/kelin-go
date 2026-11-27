package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestTitleSQLStructuralLimitsAndParameters(t *testing.T) {
	q, err := parseTitleSQL(legacy.TextFromString(" select top 25 * from (select top 20 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and (book_classid > 154 and book_classid < 157) order by id desc) t order by newid() "))
	if err != nil || q.top != 25 || !q.random || q.inner.top != 20 || q.inner.table != "wap_bbs" || q.inner.order != "`id` DESC" || !reflect.DeepEqual(q.inner.args, []any{int64(0), int64(1000), int64(154), int64(157)}) {
		t.Fatal("nested original TOP/range structure lost", err)
	}
	q, err = parseTitleSQL(legacy.TextFromString("select top 1 siteid as userid,classid as book_classid,id,(planeNum+'.'+planeltd) as book_title from wap_airplane where ischeck=0 and siteid=1000 order by id desc"))
	if err != nil || !reflect.DeepEqual(q.args, []any{".", int64(0), int64(1000)}) || q.columns != "`siteid` AS `userid`,`classid` AS `book_classid`,`id`,CONCAT(`planenum`,?,`planeltd`) AS `book_title`" {
		t.Fatal("literal/alias/concat parameter order lost", err)
	}
	for _, s := range []string{
		"select top -1 id from wap_bbs where userid=1000",
		"select top +1 id from wap_bbs where userid=1000",
		"select top 1 id from wap_bbs where book_classid in ((book_classid>6 and book_classid<10) 10)",
	} {
		_, err := parseTitleSQL(legacy.TextFromString(s))
		var e *TitleSQLError
		if !errors.As(err, &e) || e.Number != 102 {
			t.Fatal("actual original syntax failure was repaired", err)
		}
	}
	if _, err := parseTitleSQL(legacy.TextFromString("select top 1 id from wap_download where book_img like '%png%'")); !errors.Is(err, auth.ErrWAPTitlePending) {
		t.Fatal("unimplemented SQL LIKE disguised as supported")
	}
}

func TestTitleCellDBNullAndNativeDateToString(t *testing.T) {
	got, err := titleCellText(sql.NullString{}, "DATETIME")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("DBNull became a null string")
	}
	got, err = titleCellText(sql.NullString{String: "2008-09-01 06:03:04.997", Valid: true}, "DATETIME")
	if err != nil || got.String() != "2008/9/1 6:03:04" {
		t.Fatal("DateTime.ToString retained fractions or padded civil fields", err)
	}
	for _, value := range []string{"", " ", "0", "0.0000", "title  "} {
		got, err := titleCellText(sql.NullString{String: value, Valid: true}, "VARCHAR")
		if err != nil || got.String() != value {
			t.Fatal("typed cell string changed")
		}
	}
}

func TestWAPTitleOpenFailurePrecedesSQLTranslation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	_, openError := db.Conn(context.Background())
	_, err = c.QueryTitle(context.Background(), legacy.TextFromString("select top -1 id from wap_book where userid="))
	if openError == nil || err == nil || openError.Error() != err.Error() {
		t.Fatal("malformed Title SQL was evaluated before opening the original connection", openError, err)
	}
}

func TestTitlePendingBeforeConnectionAndRandomEmptyDoesNotReadEntropy(t *testing.T) {
	r := WAPTitleQueries{}
	for _, table := range []string{"wap_download_view", "wap_link_view"} {
		_, err := r.Query(context.Background(), legacy.TextFromString("select top 1 id from "+table+" where ischeck=0"))
		if !errors.Is(err, auth.ErrWAPTitlePending) {
			t.Fatal("unsupported view accessed a database or became empty success", err)
		}
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `id`,`id` AS `__title_order_0` FROM `wap_bbs` WHERE `userid`=\\? ORDER BY `id` DESC LIMIT \\?").WithArgs(int64(1000), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"id", "__title_order_0"}))
	mock.ExpectRollback()
	r = WAPTitleQueries{DB: db, Timeout: time.Second, GUID: func() (legacy.SQLGUID, error) { t.Fatal("TOP zero consumed random GUID"); return legacy.SQLGUID{}, nil }}
	d, err := r.Query(context.Background(), legacy.TextFromString("select top 0 * from (select top 20 id from wap_bbs where userid=1000 order by id desc) t order by newid()"))
	if err != nil || d == nil || len(d.Tables) != 1 || len(d.Tables[0]) != 0 {
		t.Fatal("TOP zero dataset shape differs", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTitleTiedTOPRemainsPendingIncludingCutoff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		top     int
		ids     []int64
		keys    []any
		pending bool
	}{
		{"inside", 3, []int64{60, 61, 58}, []any{14, 10, 10}, true},
		{"cutoff", 1, []int64{61, 58}, []any{10, 10}, true},
		{"null-cutoff", 1, []int64{61, 58}, []any{nil, nil}, true},
		{"different-cutoff", 1, []int64{60, 61}, []any{14, 10}, false},
		{"only-candidate", 1, []int64{60}, []any{14}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
			for i, id := range tc.ids {
				rows.AddRow(id, tc.keys[i])
			}
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT `id`,`book_click` AS `__title_order_0` FROM `wap_book` WHERE `userid`=\\? ORDER BY `book_click` DESC LIMIT \\?").WithArgs(int64(1000), int64(tc.top+1)).WillReturnRows(rows)
			mock.ExpectRollback()
			r := WAPTitleQueries{DB: db, Timeout: time.Second}
			data, err := r.Query(context.Background(), legacy.TextFromString(fmt.Sprintf("select top %d id from wap_book where userid=1000 order by book_click desc", tc.top)))
			if tc.pending {
				if !errors.Is(err, errTitleOrderPending) || data != nil {
					t.Fatal("ambiguous TOP became success or partial result", err)
				}
			} else if err != nil || data == nil || len(data.Tables[0]) != 1 || len(data.Tables[0][0]) != 1 || data.Tables[0][0]["id"].String() != "60" {
				t.Fatal("boundary witness leaked into candidates or projection", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTitleRandomOnlyConsumesInnerCandidatesNotCutoffWitness(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0)))
	rows.AddRow(3, 3).AddRow(2, 2).AddRow(1, 1)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `id`,`id` AS `__title_order_0` FROM `wap_book` WHERE `userid`=\\? ORDER BY `id` DESC LIMIT \\?").WithArgs(int64(1000), int64(3)).WillReturnRows(rows)
	mock.ExpectRollback()
	used := 0
	r := WAPTitleQueries{DB: db, Timeout: time.Second, GUID: func() (legacy.SQLGUID, error) {
		used++
		var guid legacy.SQLGUID
		guid[10] = byte(3 - used)
		return guid, nil
	}}
	data, err := r.Query(context.Background(), legacy.TextFromString("select top 1 * from (select top 2 id from wap_book where userid=1000 order by id desc) t order by newid()"))
	if err != nil || used != 2 || data == nil || len(data.Tables[0]) != 1 || len(data.Tables[0][0]) != 1 || data.Tables[0][0]["id"].String() != "2" {
		t.Fatal("inner TOP boundary witness changed randomness, candidates or projection", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTitleUnorderedAndTextOrderingNotSilentlySupported(t *testing.T) {
	for _, tc := range []struct {
		name, query, statement, typ string
		keys                        []any
	}{
		{"unordered", "select top 1 id from wap_book where userid=1000", "SELECT `id` FROM `wap_book` WHERE `userid`=\\? LIMIT \\?", "", nil},
		{"text-order", "select top 1 id from wap_book where userid=1000 order by book_title desc", "SELECT `id`,`book_title` AS `__title_order_0` FROM `wap_book` WHERE `userid`=\\? ORDER BY `book_title` DESC LIMIT \\?", "VARCHAR", []any{"b", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var rows *sqlmock.Rows
			if tc.typ == "" {
				rows = sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2)
			} else {
				rows = sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType(tc.typ, ""))
				rows.AddRow(1, tc.keys[0]).AddRow(2, tc.keys[1])
			}
			mock.ExpectBegin()
			mock.ExpectQuery(tc.statement).WithArgs(int64(1000), int64(2)).WillReturnRows(rows)
			mock.ExpectRollback()
			r := WAPTitleQueries{DB: db, Timeout: time.Second}
			data, err := r.Query(context.Background(), legacy.TextFromString(tc.query))
			if !errors.Is(err, auth.ErrWAPTitlePending) || data != nil {
				t.Fatal("unproven ordering became successful output", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
