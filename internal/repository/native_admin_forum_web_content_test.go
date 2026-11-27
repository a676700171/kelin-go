package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminForumWebContentTestFilter(global bool) NativeAdminForumWebContentFilter {
	return NativeAdminForumWebContentFilter{Global: global, ScopeSiteID: 1000, OrderField: "id", OrderType: 1, Page: 1, PageSize: 15}
}

func TestNativeAdminForumWebContentScopedPlanKeepsScopeStateTwoAndParenthesizedSearch(t *testing.T) {
	f := nativeAdminForumWebContentTestFilter(false)
	f.Check, f.ClassID, f.TopicID = nativeAdminGlobalForumInt(2), nativeAdminGlobalForumInt(0), nativeAdminGlobalForumInt(-7)
	f.Keyword = "O'Reilly%_[]"
	for _, search := range []bool{false, true} {
		f.SearchEvent = search
		p, err := nativeAdminForumWebContentPlan(f)
		want := "1=1 AND `userid`=? AND `ischeck`=? AND `book_classid`=? AND `topic`=? AND (`book_title` LIKE ? OR `book_content` LIKE ?)"
		args := []any{int64(1000), int64(2), int64(0), int64(-7), "%O'Reilly%_[]%", "%O'Reilly%_[]%"}
		if err != nil || p.where != want || !reflect.DeepEqual(p.args, args) || p.order != "`id` DESC" {
			t.Fatal(p, err)
		}
	}
}

func TestNativeAdminForumWebContentGlobalPlanPreservesDistinctOriginalSearch(t *testing.T) {
	f := nativeAdminForumWebContentTestFilter(true)
	f.Check, f.ClassID, f.SiteID = nativeAdminGlobalForumInt(1), nativeAdminGlobalForumInt(8), nativeAdminGlobalForumInt(9)
	f.Keyword, f.SearchEvent = "needle", true
	p, err := nativeAdminForumWebContentPlan(f)
	if err != nil || p.where != "1=1 AND `ischeck`=? AND `userid`=? AND `book_classid`=? AND `book_title` LIKE ? OR `book_content` LIKE ?" || !reflect.DeepEqual(p.args, []any{int64(1), int64(9), int64(8), "%needle", "%needle"}) {
		t.Fatal(p, err)
	}
}

func TestNativeAdminForumWebContentClosedSortAndInt32Inputs(t *testing.T) {
	for _, global := range []bool{false, true} {
		for _, name := range []string{"book_title", "id DESC", "book_re,id", "id`", "ID"} {
			f := nativeAdminForumWebContentTestFilter(global)
			f.OrderField = name
			if _, err := nativeAdminForumWebContentPlan(f); !errors.Is(err, ErrAdminForumInput) {
				t.Fatal(name, err)
			}
		}
	}
	for _, name := range []string{"book_img", "book_author", "book_good", "book_top", "topic", "islock"} {
		f := nativeAdminForumWebContentTestFilter(false)
		f.OrderField = name
		f.PageSize = 101
		if _, err := nativeAdminForumWebContentPlan(f); err != nil {
			t.Fatal(name, err)
		}
		f.Global = true
		if _, err := nativeAdminForumWebContentPlan(f); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("scoped sort entered global", name, err)
		}
	}
	f := nativeAdminForumWebContentTestFilter(false)
	f.SiteID = nativeAdminGlobalForumInt(1000)
	if _, err := nativeAdminForumWebContentPlan(f); !errors.Is(err, ErrAdminForumInput) {
		t.Fatal(err)
	}
	f = nativeAdminForumWebContentTestFilter(true)
	f.TopicID = nativeAdminGlobalForumInt(9)
	if _, err := nativeAdminForumWebContentPlan(f); !errors.Is(err, ErrAdminForumInput) {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebContentClonesAllNullableRawAndPointerFields(t *testing.T) {
	p := NativeAdminForumWebContentPage{Filter: nativeAdminForumWebContentTestFilter(false), List: AdminForumList{Posts: []AdminForumPost{{ID: 9, Title: "raw"}}}, Rows: []NativeAdminGlobalForumRow{{}}}
	p.Filter.Check, p.Filter.TopicID = nativeAdminGlobalForumInt(2), nativeAdminGlobalForumInt(3)
	p.Rows[0].Cells[28] = sql.NullString{String: "image", Valid: true}
	c := CloneNativeAdminForumWebContentPage(p)
	*c.Filter.Check, *c.Filter.TopicID = 0, 0
	c.List.Posts[0].Title, c.Rows[0].Cells[28].String = "changed", "changed"
	if *p.Filter.Check != 2 || *p.Filter.TopicID != 3 || p.List.Posts[0].Title != "raw" || p.Rows[0].Cells[28].String != "image" {
		t.Fatal("clone aliased caller")
	}
	choices := NativeAdminForumWebContentChoices{Classes: []NativeAdminForumWebContentOption{{Value: "9", Text: "raw"}}, Topics: []NativeAdminForumWebContentOption{{Value: "0", Text: "cancel"}}}
	cc := CloneNativeAdminForumWebContentChoices(choices)
	cc.Classes[0].Text, cc.Topics[0].Value = "changed", "99"
	if choices.Classes[0].Text != "raw" || choices.Topics[0].Value != "0" {
		t.Fatal("choice clone aliased caller")
	}
}

func expectNativeAdminForumWebContentData(t *testing.T, mock sqlmock.Sqlmock, f NativeAdminForumWebContentFilter, total int64, records ...[]driver.Value) {
	t.Helper()
	p, err := nativeAdminForumWebContentPlan(f)
	if err != nil {
		t.Fatal(err)
	}
	list, offset, err := nativeAdminGlobalForumPager(total, p.filter)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE " + p.where)).WithArgs(nativeAdminGlobalForumDriverValues(p.args)...).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total)).RowsWillBeClosed()
	rows := sqlmock.NewRows(nativeAdminGlobalForumColumns)
	for _, record := range records {
		rows.AddRow(record...)
	}
	args := append(slices.Clone(p.args), int64(list.PageSize), offset)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT " + nativeAdminGlobalForumProjection() + " FROM `wap_bbs_view` WHERE " + p.where + " ORDER BY " + p.order + " LIMIT ? OFFSET ?")).WithArgs(nativeAdminGlobalForumDriverValues(args)...).WillReturnRows(rows).RowsWillBeClosed()
}

func TestNativeAdminForumWebContentRealListGuardCountRaw31AndScope(t *testing.T) {
	for _, global := range []bool{false, true} {
		t.Run(map[bool]string{false: "scoped", true: "global"}[global], func(t *testing.T) {
			base, mock := nativeAdminGlobalForumMock(t)
			f := nativeAdminForumWebContentTestFilter(global)
			f.Page = 99
			f.PageSize = 101
			expectNativeAdminDirectBinding(mock)
			expectNativeAdminGlobalForumGuard(mock)
			expectNativeAdminForumWebContentData(t, mock, f, 1, nativeAdminGlobalForumTestRow(71))
			expectNativeAdminGlobalForumGuard(mock)
			result, err := (NativeAdminForumWebContentRepository{Pool: base.Pool}).List(context.Background(), f)
			if err != nil || result.List.Page != 1 || result.Filter.Page != 1 || result.List.PageSize != 101 || len(result.Rows) != 1 || result.Rows[0].Cells[6].String != "content O'Reilly%_[]" || result.Rows[0].Cells[28].Valid {
				t.Fatal(result, err)
			}
		})
	}
}

func TestNativeAdminForumWebContentScopedForeignRowFailsClosed(t *testing.T) {
	base, mock := nativeAdminGlobalForumMock(t)
	f := nativeAdminForumWebContentTestFilter(false)
	expectNativeAdminDirectBinding(mock)
	expectNativeAdminGlobalForumGuard(mock)
	row := nativeAdminGlobalForumTestRow(71)
	row[1] = "1001"
	expectNativeAdminForumWebContentData(t, mock, f, 1, row)
	result, err := (NativeAdminForumWebContentRepository{Pool: base.Pool}).List(context.Background(), f)
	if !errors.Is(err, ErrNativeAdminForumWebContent) || !reflect.DeepEqual(result, NativeAdminForumWebContentPage{}) {
		t.Fatal(result, err)
	}
}

func TestNativeAdminForumWebContentChoiceReaderKeepsSQLNullAndReturnedOrder(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminForumWebContentClassesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname"}).AddRow("9", "raw<&").AddRow("3", nil)).RowsWillBeClosed()
	got, err := nativeAdminForumWebContentChoiceRows(context.Background(), conn, nativeAdminForumWebContentClassesSQL, []string{"classid", "classname"}, true, int64(1000))
	want := []NativeAdminForumWebContentOption{{Value: "9", Text: "9_raw<&"}, {Value: "3", Text: ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebContentChoiceReaderRejectsMetadataDrift(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminForumWebContentTopicsSQL)).WithArgs(int64(1000), "bbs8").WillReturnRows(sqlmock.NewRows([]string{"id", "wrong"}).AddRow("9", "9_raw")).RowsWillBeClosed()
	got, err := nativeAdminForumWebContentChoiceRows(context.Background(), conn, nativeAdminForumWebContentTopicsSQL, []string{"id", "subclassname"}, false, int64(1000), "bbs8")
	if !errors.Is(err, ErrNativeAdminForumWebContent) || got != nil {
		t.Fatal(got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
