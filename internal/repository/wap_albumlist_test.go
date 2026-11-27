package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func albumListQuery() auth.WAPMyAlbumQuery {
	return auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 2, TotalCount: 12, OrderType: 1, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(" userid = 1000 and makerid=42 and ishidden =0 ")}
}

func TestWAPAlbumListStoragePredicateAndTop(t *testing.T) {
	q := albumListQuery()
	p, err := planAlbumList(q)
	if err != nil || p.first != 20 || p.last != 2 || strings.Count(p.query, "SELECT * FROM") != 3 || strings.Contains(p.query, "OFFSET") || strings.Contains(p.query, "ischeck") {
		t.Fatal(p, err)
	}
	if !reflect.DeepEqual(p.args, []any{"1000", "42", "0", int32(20), int32(2)}) {
		t.Fatal(p.args)
	}
	q.TotalCount = 0
	p, err = planAlbumList(q)
	if err == nil {
		t.Fatal("negative TOP must fail", p)
	}
	q = albumListQuery()
	q.Where = legacy.TextFromString("userid=+001000 and makerid=-00042 and book_title like '%a''b_%'")
	p, err = planAlbumList(q)
	if err != nil || strings.Count(p.query, "SELECT") != 1 || len(p.predicate.patterns) != 1 || legacy.Text(p.predicate.patterns[0].Units).String() != "%a'b_%" || !reflect.DeepEqual(p.args, []any{"1000", "-42"}) {
		t.Fatal(p, err)
	}
	for _, where := range []string{"userid=1 OR 1=1", "userid=1;DELETE FROM wap_album", "book_title LIKE N'%a%'", "smalltype=1 and", "ischeck=0", "book_title like '%a'broken%'"} {
		if _, err := compileAlbumListPredicate(legacy.TextFromString(where)); !errors.Is(err, auth.ErrWAPAlbumListPending) {
			t.Fatal(where, err)
		}
	}
}

func TestWAPAlbumListStorageSearchBeforeTopAndMapping(t *testing.T) {
	q := albumListQuery()
	q.PageSize, q.PageIndex, q.TotalCount = 1, 2, 2
	q.Where = legacy.TextFromString("userid=1000 and book_title like '%photo%'")
	p, err := planAlbumList(q)
	if err != nil {
		t.Fatal(err)
	}
	like, err := albumListMatcher(p.predicate)
	if err != nil {
		t.Fatal(err)
	}
	rows := []referenceUserInfoRow{{"book_title": {String: "excluded", Valid: true}}, myAlbumRow(), myAlbumRow()}
	rows[1]["book_date"] = sql.NullString{String: "bad discarded earlier page", Valid: true}
	rows[2]["id"] = sql.NullString{String: "7", Valid: true}
	selected, err := filterAlbumListPage(context.Background(), rows, p, like)
	if err != nil || len(selected) != 1 {
		t.Fatal(selected, err)
	}
	photo, err := mapMyAlbumPhoto(selected[0], true)
	if err != nil || photo.ID != 7 || photo.Replies != 0 {
		t.Fatal(photo, err)
	}
	for _, tc := range []struct {
		title string
		want  bool
	}{{"PHOTO", true}, {"unrelated", false}, {strings.Repeat("x", 499) + "p", false}} {
		ok, err := albumListTitleMatches(context.Background(), sql.NullString{String: tc.title, Valid: true}, p.predicate.patterns, like)
		if err != nil || ok != tc.want {
			t.Fatal(tc, ok, err)
		}
	}
	if ok, err := albumListTitleMatches(context.Background(), sql.NullString{}, p.predicate.patterns, like); err != nil || ok {
		t.Fatal(ok, err)
	}
	if _, err := albumListTitleMatches(context.Background(), sql.NullString{String: strings.Repeat("x", 501), Valid: true}, p.predicate.patterns, like); !errors.Is(err, auth.ErrWAPAlbumListPending) {
		t.Fatal(err)
	}
}

func TestWAPAlbumListStorageCountBaseAndSubjectNulls(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := NewWAPBLLRuntimeWithCommands(Users{DB: db}, db, nil)
	b, err := r.NewAlbumListBLL(legacy.TextFromString("kelinkWAP_Check"), false, true)
	if err != nil {
		t.Fatal(err)
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `wap_album` WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2)).RowsWillBeClosed()
	if n, err := b.Count(context.Background(), legacy.TextFromString("userid=1000")); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT `book_title` FROM `wap_album` WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"book_title"}).AddRow("Photo").AddRow("different").AddRow(nil)).RowsWillBeClosed()
	if n, err := b.Count(context.Background(), legacy.TextFromString("userid=1000 and book_title like '%photo%'")); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	subject, err := r.NewAlbumListBLL(legacy.TextFromString("kelinkWAP_Check"), true, true)
	if err != nil {
		t.Fatal(err)
	}
	query := "SELECT `id`,`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`ischeck`,`HangBiaoShi` FROM `wap_albumSubject` WHERE `id`=? LIMIT 1"
	names := []string{"id", "siteid", "userid", "subjectname", "subjectlognum", "ordernum", "ischeck", "HangBiaoShi"}
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(20)).WillReturnRows(sqlmock.NewRows(names).AddRow(20, nil, nil, nil, nil, nil, nil, nil)).RowsWillBeClosed()
	got, err := subject.Subject(context.Background(), 20)
	if err != nil || got.ID != 20 || got.Name.String() != "" || got.HangBiaoShi != 0 {
		t.Fatal(got, err)
	}
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(99)).WillReturnRows(sqlmock.NewRows(names)).RowsWillBeClosed()
	if got, err := subject.Subject(context.Background(), 99); err != nil || got != nil {
		t.Fatal(got, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
