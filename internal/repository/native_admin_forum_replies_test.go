package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminForumRepliesTestFilter() NativeAdminForumRepliesFilter {
	return NativeAdminForumRepliesFilter{Global: true, Page: 1, PageSize: 25, OrderType: 1}
}

func TestNativeAdminForumRepliesOriginalQueryBranches(t *testing.T) {
	f := nativeAdminForumRepliesTestFilter()
	check, class, book, dev := int64(1), int64(7), int64(9), "01000"
	f.Check, f.ClassID, f.BookID, f.DevID, f.Keyword = &check, &class, &book, &dev, "raw%_[$"
	p, err := nativeAdminForumRepliesQueryPlan(f)
	if err != nil || p.where != "1=1 AND `ischeck`=? AND `devid`=? AND `classid`=? AND `bookid`=? AND (`nickname` LIKE ? OR `content` LIKE ?)" || p.order != "`id` DESC" || !reflect.DeepEqual(p.args, []any{int64(1), "01000", int64(7), int64(9), "%raw%_[$", "%raw%_[$"}) {
		t.Fatal(p, err)
	}
	f.SearchEvent = true
	p, err = nativeAdminForumRepliesQueryPlan(f)
	if err != nil || !strings.HasSuffix(p.where, " AND `nickname` LIKE ? OR `content` LIKE ?") {
		t.Fatal("original Search precedence changed", p, err)
	}
	f.Global, f.SiteID, f.DevID, f.SearchEvent = false, 1000, nil, false
	p, err = nativeAdminForumRepliesQueryPlan(f)
	if err != nil || strings.Contains(p.where, "LIKE") || !reflect.DeepEqual(p.args, []any{"1000", int64(1), int64(7), int64(9)}) {
		t.Fatal("scoped bindData unexpectedly used keyword", p, err)
	}
	f.SearchEvent = true
	p, err = nativeAdminForumRepliesQueryPlan(f)
	if err != nil || p.where != "`devid`=? AND `ischeck`=? AND `classid`=? AND `bookid`=? AND `nickname` LIKE ? OR `content` LIKE ?" {
		t.Fatal(p, err)
	}
	*f.ClassID, *f.BookID = 70, 90
	if *p.filter.ClassID != 7 || *p.filter.BookID != 9 {
		t.Fatal("filter is not cloned")
	}
}

func TestNativeAdminForumRepliesFixedWritePlans(t *testing.T) {
	q, a, err := nativeAdminForumReplyCheckSQL(false, 1000, 9, 0)
	if err != nil || q != "UPDATE `wap_bbsre` SET `isCheck`=? WHERE `id`=? AND `devid`=?" || !reflect.DeepEqual(a, []any{int64(0), int64(9), "1000"}) {
		t.Fatal(q, a, err)
	}
	q, a, err = nativeAdminForumReplyAttachmentSQL(false, 1000, 9, true)
	if err != nil || q != "DELETE FROM `wap2_attachment` WHERE `siteid`=? AND `book_type`='bbsre' AND `book_id`=?" || !reflect.DeepEqual(a, []any{int64(1000), int64(9)}) {
		t.Fatal(q, a, err)
	}
	q, a, err = nativeAdminForumReplyAttachmentSQL(true, 1000, 9, true)
	if err != nil || strings.Contains(q, "siteid") || !reflect.DeepEqual(a, []any{int64(9)}) {
		t.Fatal("global attachment accidentally scoped", q, a, err)
	}
	q, a = nativeAdminForumReplyDeleteSQL(9)
	if q != "DELETE FROM `wap_bbsre` WHERE `id`=?" || !reflect.DeepEqual(a, []any{int64(9)}) {
		t.Fatal("original Delete(id) changed", q, a)
	}
	q, _ = nativeAdminForumReplyOriginalCounterSQL(false, 9)
	if q != "UPDATE `wap_book` SET `book_re`=`book_re`-1 WHERE `id`=(SELECT `bookid` FROM `wap_bookre` WHERE `id`=? LIMIT 1)" {
		t.Fatal("wrong original scoped tables silently fixed", q)
	}
	q, _ = nativeAdminForumReplyOriginalCounterSQL(true, 9)
	if q != "UPDATE `wap_bbs` SET `book_re`=`book_re`-1 WHERE `id`=(SELECT `bookid` FROM `wap_bbsre` WHERE `id`=? LIMIT 1)" {
		t.Fatal(q)
	}
}

func TestNativeAdminForumRepliesPlanRejectsUnknownSortScopeAndInvalidDomain(t *testing.T) {
	for _, change := range []func(*NativeAdminForumRepliesFilter){
		func(f *NativeAdminForumRepliesFilter) { f.OrderField = "id DESC; DROP TABLE x" },
		func(f *NativeAdminForumRepliesFilter) { f.Page = 0 },
		func(f *NativeAdminForumRepliesFilter) { f.PageSize = 0 },
		func(f *NativeAdminForumRepliesFilter) { f.OrderType = 2 },
		func(f *NativeAdminForumRepliesFilter) { f.Global = false },
		func(f *NativeAdminForumRepliesFilter) { f.Global = false; f.SiteID = 1000; v := "2000"; f.DevID = &v },
		func(f *NativeAdminForumRepliesFilter) { f.Keyword = string([]byte{255}) },
	} {
		f := nativeAdminForumRepliesTestFilter()
		change(&f)
		if _, err := nativeAdminForumRepliesQueryPlan(f); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal(f, err)
		}
	}
}

func TestNativeAdminForumReplyRawCellsPreserveNullAndRejectStorageDrift(t *testing.T) {
	var row NativeAdminForumReplyRow
	row.Cells[0] = sql.NullString{String: "9", Valid: true}
	row.Cells[9] = sql.NullString{String: "0", Valid: true}
	row.Cells[3] = sql.NullString{String: "<b>raw</b>", Valid: true}
	if err := nativeAdminForumReplyValidate(row); err != nil {
		t.Fatal(err)
	}
	cell, ok := row.Column("IScheck")
	if !ok || cell.Valid {
		t.Fatal("NULL check became zero", cell)
	}
	clone := CloneNativeAdminForumRepliesPage(NativeAdminForumRepliesPage{Rows: []NativeAdminForumReplyRow{row}})
	clone.Rows[0].Cells[3].String = "changed"
	if row.Cells[3].String != "<b>raw</b>" {
		t.Fatal("raw row aliases clone")
	}
	for _, bad := range []sql.NullString{{String: "01", Valid: true}, {String: "bad-null", Valid: false}, {}} {
		copy := row
		copy.Cells[0] = bad
		if nativeAdminForumReplyValidate(copy) == nil {
			t.Fatal("bad id accepted", bad)
		}
	}
}

func nativeAdminForumRepliesTestMock(t *testing.T) (NativeAdminForumRepliesRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminForumRepliesRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}, mock
}

func nativeAdminForumRepliesTestGuard(mock sqlmock.Sqlmock) {
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery("^" + regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbsre`") + "$").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbsre", replyAddMappedDDL))
}

func TestNativeAdminForumRepliesListActualBaseProjectionAndCountOrder(t *testing.T) {
	r, mock := nativeAdminForumRepliesTestMock(t)
	expectNativeAdminDirectBinding(mock)
	nativeAdminForumRepliesTestGuard(mock)
	mock.ExpectQuery("^" + regexp.QuoteMeta("SELECT COUNT(`id`) AS `total` FROM `wap_bbsre` WHERE 1=1") + "$").WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(1)).RowsWillBeClosed()
	projection := "SELECT " + nativeAdminForumRepliesProjection() + " FROM `wap_bbsre` WHERE 1=1 ORDER BY `id` DESC LIMIT ? OFFSET ?"
	values := make([]driver.Value, 14)
	values[0], values[3], values[6], values[9] = "9", "<b>nick</b>", "raw-content", "0"
	mock.ExpectQuery("^"+regexp.QuoteMeta(projection)+"$").WithArgs(25, int64(0)).WillReturnRows(sqlmock.NewRows(nativeAdminForumReplyColumns).AddRow(values...)).RowsWillBeClosed()
	nativeAdminForumRepliesTestGuard(mock)
	p, err := r.List(context.Background(), nativeAdminForumRepliesTestFilter())
	if err != nil || p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].Cells[3].String != "<b>nick</b>" || p.Rows[0].Cells[10].Valid {
		t.Fatal(p, err)
	}
}

func TestNativeAdminForumRepliesFailClosedOnCountReadError(t *testing.T) {
	r, mock := nativeAdminForumRepliesTestMock(t)
	expectNativeAdminDirectBinding(mock)
	nativeAdminForumRepliesTestGuard(mock)
	sentinel := errors.New("count failed")
	mock.ExpectQuery("^" + regexp.QuoteMeta("SELECT COUNT(`id`) AS `total` FROM `wap_bbsre` WHERE 1=1") + "$").WillReturnError(sentinel)
	p, err := r.List(context.Background(), nativeAdminForumRepliesTestFilter())
	if !errors.Is(err, sentinel) || p.Rows != nil || p.Total != 0 {
		t.Fatal(p, err)
	}
}
