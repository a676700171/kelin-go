package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func favoritesMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return db, mock
}

func favoriteCells(values ...string) []sql.NullString {
	cells := make([]sql.NullString, len(values))
	for i, value := range values {
		cells[i] = sql.NullString{String: value, Valid: true}
	}
	return cells
}

func favoriteQuery() auth.WAPFavoritesListQuery {
	t := legacy.TextFromString
	return auth.WAPFavoritesListQuery{PageSize: 10, PageIndex: 2, TotalCount: 13, OrderType: 1, Fields: t("*"), OrderField: t("id"), Where: t(" siteid = 1000 and userid=42")}
}

func TestWAPFavoritesStorageSavedOwners(t *testing.T) {
	db1, m1 := favoritesMock(t)
	db2, m2 := favoritesMock(t)
	txt := legacy.TextFromString
	r := &WAPBLLRuntime{}
	calls := 0
	r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if instance.String() == "first" {
			if r.LastFavoriteDetailInstance().String() != "first" {
				t.Fatal("detail static assignment order")
			}
			return &WAPBLLConnection{CommandDB: db1}, nil
		}
		if r.LastFavoriteSubjectInstance().String() != "second" {
			t.Fatal("subject static assignment order")
		}
		return &WAPBLLConnection{CommandDB: db2}, nil
	}
	detail, err := r.NewFavoriteDetailBLL(context.Background(), txt("first"))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := r.NewFavoriteSubjectBLL(context.Background(), txt("second"))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("next construction failed")
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { calls++; return nil, failure }
	if next, err := r.NewFavoriteDetailBLL(context.Background(), nil); next != nil || !errors.Is(err, failure) {
		t.Fatal(next, err)
	}
	if r.LastFavoriteDetailInstance() != nil || r.LastFavoriteSubjectInstance().String() != "second" {
		t.Fatal("independent static state not preserved")
	}
	m1.ExpectQuery("SELECT `id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi` FROM `favdetail` WHERE `id`=? LIMIT 1").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(favoriteDetailColumns).AddRow(7, 1000, 42, 5, "raw", nil, "2026-11-09 12:34:00", 99)).RowsWillBeClosed()
	m, err := detail.GetModel(7)
	if err != nil || m.ID != 7 || m.FavoriteTypeID != 5 || m.HangBiaoShi != 99 || m.URL == nil || len(m.URL) != 0 {
		t.Fatal(m, err)
	}
	m2.ExpectQuery("SELECT `id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi` FROM `favsubject` WHERE `id`=? LIMIT 1").WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows(favoriteSubjectColumns)).RowsWillBeClosed()
	if m, err := subject.GetModel(5); err != nil || m != nil {
		t.Fatal(m, err)
	}
	if calls != 3 {
		t.Fatalf("saved BLL resolved again: %d", calls)
	}
}

func TestWAPFavoritesStorageNullAndOpenPrecedence(t *testing.T) {
	var detail *WAPFavoriteDetailBLL
	var subject *WAPFavoriteSubjectBLL
	for _, call := range []func() error{
		func() error { _, e := detail.GetModel(0); return e }, func() error { _, e := detail.GetListCount(nil); return e }, func() error { _, e := detail.GetListVo(favoriteQuery()); return e },
		func() error { _, e := subject.GetModel(0); return e }, func() error { _, e := subject.GetListCount(nil); return e }, func() error { _, e := subject.GetListVo(favoriteQuery()); return e },
		func() error { _, e := (&WAPFavoriteDetailBLL{}).GetModel(0); return e }, func() error { _, e := (&WAPFavoriteSubjectBLL{}).GetListVo(favoriteQuery()); return e },
	} {
		if err := call(); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	db, _ := favoritesMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	detail = &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{ctx: ctx, connection: &WAPBLLConnection{CommandDB: db}}}
	if _, err := detail.GetListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := detail.GetListCount(legacy.TextFromString("title like '%x%'")); !errors.Is(err, context.Canceled) {
		t.Fatal("open must precede SQL planning", err)
	}
	q := favoriteQuery()
	q.TotalCount = math.MaxInt64
	if _, err := detail.GetListVo(q); !errors.Is(err, context.Canceled) {
		t.Fatal("open must precede parameter coercion", err)
	}
	for _, r := range []*WAPBLLRuntime{nil, {}} {
		if _, err := r.NewFavoriteDetailBLL(context.Background(), legacy.Text{}); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal(err)
		}
		if _, err := r.NewFavoriteSubjectBLL(context.Background(), legacy.Text{}); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal(err)
		}
	}
}

func TestWAPFavoritesStorageNumericPredicates(t *testing.T) {
	for _, tc := range []struct {
		source  string
		subject bool
		clause  string
		args    []any
	}{
		{" siteid = 1000 and userid=42", false, " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "42"}},
		{"[siteid]=+001000 AND [userid]=-00042 and favtypeid=9223372036854775808", false, " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `favtypeid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "-42", "9223372036854775808"}},
		{"ID=-0", true, " WHERE `id`=CAST(? AS DECIMAL(38,0))", []any{"-0"}},
		{"", false, "", nil}, {"   ", true, "", nil},
	} {
		t.Run(tc.source, func(t *testing.T) {
			clause, args, err := favoritesWhere(legacy.TextFromString(tc.source), tc.subject)
			if err != nil || clause != tc.clause || !reflect.DeepEqual(args, tc.args) {
				t.Fatal(clause, args, err)
			}
		})
	}
	for _, source := range []legacy.Text{nil, legacy.TextFromString("\t"), legacy.TextFromString("title like '%x%'"), legacy.TextFromString("siteid=1 or userid=2"), legacy.TextFromString("siteid=1;delete from favdetail"), legacy.TextFromString("siteid=1 and"), legacy.TextFromString("siteid=1e2"), legacy.TextFromString("siteid=--1"), legacy.TextFromString("siteid=1.5"), legacy.TextFromString("siteid=" + strings.Repeat("9", 39)), legacy.TextFromString("siteid<1")} {
		if _, _, err := favoritesWhere(source, false); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal(source, err)
		}
	}
	if _, _, err := favoritesWhere(legacy.TextFromString("favtypeid=1"), true); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal(err)
	}
}

func TestWAPFavoritesStorageCountCommandAndTrim(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	mock.ExpectQuery("SELECT COUNT(*) FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000", "42").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	if n, err := d.count(legacy.TextFromString(" siteid = 1000 and userid=42")); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	d.subject = true
	mock.ExpectQuery("SELECT COUNT(*) FROM `favsubject`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(math.MaxInt32))
	if n, err := d.count(legacy.TextFromString("\t\u3000\r\n")); err != nil || n != math.MaxInt32 {
		t.Fatal(n, err)
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `favsubject`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(math.MaxInt32) + 1))
	_, err := d.count(legacy.Text{})
	var sqlErr *WAPFavoritesSQLError
	if !errors.As(err, &sqlErr) || sqlErr.Number != 8115 {
		t.Fatal(err)
	}
	if _, err := d.count(legacy.TextFromString("subjectname like '%x%'")); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal(err)
	}
}

func TestWAPFavoritesStorageListSQL(t *testing.T) {
	for _, tc := range []struct {
		name       string
		subject    bool
		direction  int64
		order      string
		projection string
		table      string
	}{
		{"detail_asc", false, 0, "id", "`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`", "favdetail"},
		{"detail_desc", false, -7, "id", "`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`", "favdetail"},
		{"subject_asc", true, 0, "ordernum", "`id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`", "favsubject"},
		{"subject_desc", true, 1, "ordernum", "`id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`", "favsubject"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := favoriteQuery()
			q.OrderField = legacy.TextFromString(tc.order)
			q.OrderType = tc.direction
			actual, args, err := favoritesListSQL(q, tc.subject)
			fwd, rev := "ASC", "DESC"
			if tc.direction != 0 {
				fwd, rev = rev, fwd
			}
			forward := "`" + tc.order + "` " + fwd + ",`HangBiaoShi` ASC"
			reverse := "`" + tc.order + "` " + rev + ",`HangBiaoShi` DESC"
			want := "SELECT * FROM (SELECT * FROM (SELECT " + tc.projection + " FROM `" + tc.table + "` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) ORDER BY " + forward + " LIMIT ?) AS `_favorites_first` ORDER BY " + reverse + " LIMIT ?) AS `_favorites_last` ORDER BY " + forward
			if err != nil || actual != want || !reflect.DeepEqual(args, []any{"1000", "42", int32(20), int32(3)}) {
				t.Fatal(actual, args, err)
			}
		})
	}
	for _, tc := range []struct {
		total, size, page int64
		first, last       int32
		code              int
	}{
		{100, 5, 1, 5, 5, 0}, {100, 100, 1, 100, 100, 0}, {0, 10, 1, 10, 0, 0}, {8, 5, 2, 10, 3, 0}, {100, 0, 2, 0, 0, 0},
		{0, 10, 2, 0, 0, 102}, {100, -1, 1, 0, 0, 102}, {math.MaxInt32, math.MaxInt32, 2, 0, 0, 8115}, {math.MinInt32, 0, 0, 0, 0, 8115},
	} {
		q := favoriteQuery()
		q.TotalCount = tc.total
		q.PageSize = tc.size
		q.PageIndex = tc.page
		_, args, err := favoritesListSQL(q, false)
		if tc.code != 0 {
			var e *WAPFavoritesSQLError
			if !errors.As(err, &e) || e.Number != tc.code {
				t.Fatal(tc, err)
			}
			continue
		}
		if err != nil || args[len(args)-2] != tc.first || args[len(args)-1] != tc.last {
			t.Fatal(tc, args, err)
		}
	}
}

func TestWAPFavoritesStorageParameterBoundaries(t *testing.T) {
	q := favoriteQuery()
	q.TotalCount = math.MaxInt64
	q.PageSize = math.MaxInt64
	q.PageIndex = math.MaxInt64
	q.Where = nil
	for _, name := range []string{"@TotalCount", "@PageSize", "@PageIndex"} {
		_, _, err := favoritesListSQL(q, false)
		var e *WAPFavoritesParameterError
		if !errors.As(err, &e) || e.Parameter != name || !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(name, err)
		}
		switch name {
		case "@TotalCount":
			q.TotalCount = 100
		case "@PageSize":
			q.PageSize = 10
		case "@PageIndex":
			q.PageIndex = 1
		}
	}
	if _, _, err := favoritesListSQL(q, false); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input legacy.Text
		limit int
		ok    bool
		want  legacy.Text
	}{
		{legacy.TextFromString(strings.Repeat("\u4e2d", 500)), 1000, true, legacy.TextFromString(strings.Repeat("\u4e2d", 500))},
		{legacy.TextFromString(strings.Repeat("\u4e2d", 501)), 1000, false, nil},
		{legacy.Text{0xd800}, 1, true, legacy.TextFromString("?")},
		{nil, 1000, false, nil}, {legacy.Text{}, 1000, true, legacy.Text{}},
	} {
		got, err := favoritesVarChar(tc.input, tc.limit)
		if tc.ok {
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatal(got, err)
			}
		} else if !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal(err)
		}
	}
}

func TestWAPFavoritesStorageModelAndListMapping(t *testing.T) {
	detail, err := mapFavoriteDetail(make([]sql.NullString, 8), true)
	if err != nil || detail.ID != 0 || detail.AddDate.Ticks != 0 || detail.Title == nil || detail.URL == nil {
		t.Fatal(detail, err)
	}
	subject, err := mapFavoriteSubject(make([]sql.NullString, 7), true)
	if err != nil || subject.SubjectName == nil || subject.OrderNum != 0 {
		t.Fatal(subject, err)
	}
	detailRow := favoriteCells("7", "1000", "42", "5", "raw & <title>", "http://a/?x=1&y=2", "2026-11-09 12:34:00", "99")
	subjectRow := favoriteCells("5", "1000", "42", "raw & <name>", "17", "-2", "88")
	for _, model := range []bool{false, true} {
		detail, err := mapFavoriteDetail(detailRow, model)
		if err != nil || detail.ID != 7 || detail.FavoriteTypeID != 5 || detail.Title.String() != "raw & <title>" || detail.AddDate.Ticks == 0 {
			t.Fatal(detail, err)
		}
		subject, err := mapFavoriteSubject(subjectRow, model)
		if err != nil || subject.SubjectLogNum != 17 || subject.OrderNum != -2 {
			t.Fatal(subject, err)
		}
		if model {
			if detail.HangBiaoShi != 99 || subject.HangBiaoShi != 88 {
				t.Fatal("model HangBiaoShi")
			}
		} else if detail.HangBiaoShi != 0 || subject.HangBiaoShi != 0 {
			t.Fatal("list populated unread HangBiaoShi")
		}
	}
	for _, i := range []int{0, 1, 2, 3, 6} {
		t.Run("detail_null_"+favoriteDetailColumns[i], func(t *testing.T) {
			row := append([]sql.NullString(nil), detailRow...)
			row[i] = sql.NullString{}
			if _, err := mapFavoriteDetail(row, false); !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal(err)
			}
			if _, err := mapFavoriteDetail(row, true); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, i := range []int{0, 1, 2, 4, 5} {
		t.Run("subject_null_"+favoriteSubjectColumns[i], func(t *testing.T) {
			row := append([]sql.NullString(nil), subjectRow...)
			row[i] = sql.NullString{}
			if _, err := mapFavoriteSubject(row, false); !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal(err)
			}
			if _, err := mapFavoriteSubject(row, true); err != nil {
				t.Fatal(err)
			}
		})
	}
	detailRow[7] = sql.NullString{String: "bad unread value", Valid: true}
	if _, err := mapFavoriteDetail(detailRow, false); err != nil {
		t.Fatal(err)
	}
	if _, err := mapFavoriteDetail(detailRow, true); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal(err)
	}
	for _, date := range []string{"1900-01-01 00:00:00", "2079-06-06 23:59:00"} {
		detailRow[6] = sql.NullString{String: date, Valid: true}
		if _, err := mapFavoriteDetail(detailRow, false); err != nil {
			t.Fatal(date, err)
		}
	}
	for _, date := range []string{"1899-12-31 23:59:00", "2079-06-07 00:00:00", "2026-11-09 12:34:01", "2026-11-09 12:34:00.001"} {
		detailRow[6] = sql.NullString{String: date, Valid: true}
		if _, err := mapFavoriteDetail(detailRow, false); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal(date, err)
		}
	}
	if _, err := favoritesCellText(sql.NullString{String: string([]byte{0xff}), Valid: true}); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal(err)
	}
}

func TestWAPFavoritesStorageFillBeforeMappingAndNullLists(t *testing.T) {
	db, mock := favoritesMock(t)
	d := &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}
	b := &WAPFavoriteDetailBLL{dal: d}
	q := favoriteQuery()
	query := "SELECT * FROM (SELECT * FROM (SELECT `id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi` FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ?) AS `_favorites_first` ORDER BY `id` ASC,`HangBiaoShi` DESC LIMIT ?) AS `_favorites_last` ORDER BY `id` DESC,`HangBiaoShi` ASC"
	mock.ExpectQuery(query).WithArgs("1000", "42", 20, 3).WillReturnRows(sqlmock.NewRows(favoriteDetailColumns)).RowsWillBeClosed()
	if list, err := b.GetListVo(q); err != nil || list != nil {
		t.Fatal(list, err)
	}
	fillErr := errors.New("reader failed after first row")
	rows := sqlmock.NewRows(favoriteDetailColumns).AddRow("bad id", 1000, 42, 5, "raw", nil, "2026-11-09 12:34:00", 77).AddRow(2, 1000, 42, 5, "second", nil, "2026-11-09 12:34:00", 78).RowError(1, fillErr)
	mock.ExpectQuery(query).WithArgs("1000", "42", 20, 3).WillReturnRows(rows).RowsWillBeClosed()
	if list, err := b.GetListVo(q); list != nil || !errors.Is(err, fillErr) {
		t.Fatal(list, err)
	}
	rows = sqlmock.NewRows(favoriteDetailColumns).AddRow(7, 1000, 42, 5, nil, nil, "2026-11-09 12:34:00", 99)
	mock.ExpectQuery(query).WithArgs("1000", "42", 20, 3).WillReturnRows(rows).RowsWillBeClosed()
	if list, err := b.GetListVo(q); err != nil || len(list) != 1 || list[0].Title == nil || list[0].URL == nil || list[0].HangBiaoShi != 0 {
		t.Fatal(list, err)
	}
}

func TestWAPFavoritesStorageSubjectListAndReaderFailures(t *testing.T) {
	db, mock := favoritesMock(t)
	b := &WAPFavoriteSubjectBLL{dal: &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}, subject: true}}
	q := favoriteQuery()
	q.OrderField, q.OrderType, q.TotalCount, q.PageSize, q.PageIndex = legacy.TextFromString("ordernum"), 0, 100, 100, 1
	query := "SELECT * FROM (SELECT * FROM (SELECT `id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi` FROM `favsubject` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) ORDER BY `ordernum` ASC,`HangBiaoShi` ASC LIMIT ?) AS `_favorites_first` ORDER BY `ordernum` DESC,`HangBiaoShi` DESC LIMIT ?) AS `_favorites_last` ORDER BY `ordernum` ASC,`HangBiaoShi` ASC"
	mock.ExpectQuery(query).WithArgs("1000", "42", 100, 100).WillReturnRows(sqlmock.NewRows(favoriteSubjectColumns)).RowsWillBeClosed()
	if list, err := b.GetListVo(q); err != nil || list != nil {
		t.Fatal(list, err)
	}
	rows := sqlmock.NewRows(favoriteSubjectColumns).AddRow(5, 1000, 42, nil, 17, -2, 88).AddRow(6, 1000, 42, "next", 1, 0, 99)
	mock.ExpectQuery(query).WithArgs("1000", "42", 100, 100).WillReturnRows(rows).RowsWillBeClosed()
	list, err := b.GetListVo(q)
	if err != nil || len(list) != 2 || list[0].SubjectName == nil || list[0].SubjectLogNum != 17 || list[0].OrderNum != -2 || list[0].HangBiaoShi != 0 || list[1].ID != 6 {
		t.Fatal(list, err)
	}
	mock.ExpectQuery(query).WithArgs("1000", "42", 100, 100).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5)).RowsWillBeClosed()
	if _, err := b.GetListVo(q); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal(err)
	}
	closeErr := errors.New("reader close failed")
	mock.ExpectQuery(query).WithArgs("1000", "42", 100, 100).WillReturnRows(sqlmock.NewRows(favoriteSubjectColumns).CloseError(closeErr)).RowsWillBeClosed()
	if _, err := b.GetListVo(q); !errors.Is(err, closeErr) {
		t.Fatal(err)
	}
}
