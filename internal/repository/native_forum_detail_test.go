package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeForumDetailMock(t *testing.T) (NativeForumDetailRepository, sqlmock.Sqlmock) {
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
	return NativeForumDetailRepository{DB: db, CommandDB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{"server", "owned", "actor@host"}}, mock
}

func nativeForumDetailFixture(extended bool) ([]string, []sql.NullString) {
	columns := slices.Clone(nativeForumDetailColumns)
	if extended {
		columns = append(columns, nativeForumDetailExtendedColumns...)
	}
	cells := make([]sql.NullString, len(columns))
	for n := range cells {
		cells[n] = sql.NullString{String: "0", Valid: true}
	}
	for name, value := range map[string]string{"id": "12", "userid": "1000", "book_classid": "7", "book_title": "actual title", "book_author": "author", "book_pub": "1001", "book_content": "[b]actual body[/b]", "book_click": "9", "book_re": "1", "book_date": "2026-11-16 00:00:00.000000", "reDate": "2026-11-16 00:00:00.125000"} {
		cells[slices.Index(columns, name)].String = value
	}
	for _, name := range []string{"whylock", "viewType", "freeRule"} {
		cells[slices.Index(columns, name)] = sql.NullString{}
	}
	if extended {
		cells[slices.Index(columns, "book_img")].String = "cover.png"
		cells[slices.Index(columns, "MarkSixBetID")].String = "2"
	}
	return columns, cells
}

func nativeForumDetailRows(columns []string, rows ...[]sql.NullString) *sqlmock.Rows {
	out := sqlmock.NewRows(columns)
	for _, row := range rows {
		cells := make([]driver.Value, len(row))
		for n, cell := range row {
			if cell.Valid {
				cells[n] = cell.String
			}
		}
		out.AddRow(cells...)
	}
	return out
}

func nativeForumDetailWitness(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
}

func nativeForumDetailGuard(t *testing.T, mock sqlmock.Sqlmock, extended, replies, command bool) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	postFile := "mysql_wap_bbs_xinuhan_ddl.txt"
	if extended {
		postFile = "online_wap_bbs_stage_c.sql"
	}
	postDDL := nativeForumDetailWitness(t, postFile)
	if _, err := nativeForumDetailDDL(postDDL); err != nil {
		t.Fatal("unproven post witness", err)
	}
	for _, table := range []struct{ name, ddl string }{{"wap_bbs", postDDL}, {"class", nativeForumDetailWitness(t, "wap_index_edit_class_ddl.txt")}} {
		mock.ExpectQuery("SHOW CREATE TABLE `" + table.name + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table.name, table.ddl))
	}
	if replies {
		ddl := nativeForumDetailWitness(t, "online_reply_wap_bbsre_20261108.sql")
		if !bookReplyAddDDLProven(ddl) {
			t.Fatal("unproven reply witness")
		}
		mock.ExpectQuery("SHOW CREATE TABLE `wap_bbsre`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbsre", ddl))
	}
	if command {
		nativeForumDetailCommandGuard(mock, postDDL)
	}
}

func nativeForumDetailCommandGuard(mock sqlmock.Sqlmock, postDDL string) {
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", postDDL))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON `owned`.* TO `actor`@`host`"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_bbs')").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeForumDetailExpectPost(mock sqlmock.Sqlmock, q NativeForumPostQuery, columns []string, rows ...[]sql.NullString) {
	query, args := nativeForumPostSelect(q, columns)
	values := make([]driver.Value, len(args))
	for n, value := range args {
		values[n] = value
	}
	mock.ExpectQuery(query).WithArgs(values...).WillReturnRows(nativeForumDetailRows(columns, rows...))
}

func TestNativeForumDetailPostPreservesNULLAndExtendedCells(t *testing.T) {
	for _, extended := range []bool{false, true} {
		t.Run(strconv.FormatBool(extended), func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumDetailGuard(t, mock, extended, false, false)
			columns, cells := nativeForumDetailFixture(extended)
			q := NativeForumPostQuery{SiteID: 1000, ClassID: 7, PostID: 12}
			nativeForumDetailExpectPost(mock, q, columns, cells)
			got, err := r.ReadPost(context.Background(), q)
			if err != nil || got == nil || got.Post.ID != 12 || got.Post.SiteID != 1000 || got.Post.ClassID != 7 || got.Post.Content.String != "[b]actual body[/b]" || got.Post.ViewType.Valid || got.Post.FreeRule.Valid || got.Post.Extended != extended || !slices.Equal(got.cells, cells) {
				t.Fatalf("snapshot=%+v err=%v", got, err)
			}
			if extended && (got.Post.Image.String != "cover.png" || got.Post.MarkSixBetID.Int64 != 2) {
				t.Fatal("extended cells were dropped")
			}
		})
	}
}

func TestNativeForumDetailPostMissingAndWrongScope(t *testing.T) {
	for _, kind := range []string{"missing", "wrong-site", "wrong-class", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumDetailGuard(t, mock, false, false, false)
			columns, cells := nativeForumDetailFixture(false)
			var rows [][]sql.NullString
			switch kind {
			case "wrong-site":
				cells[1].String = "2000"
				rows = append(rows, cells)
			case "wrong-class":
				cells[2].String = "8"
				rows = append(rows, cells)
			case "duplicate":
				rows = append(rows, cells, cells)
			}
			q := NativeForumPostQuery{1000, 7, 12}
			nativeForumDetailExpectPost(mock, q, columns, rows...)
			got, err := r.ReadPost(context.Background(), q)
			if kind == "missing" && (got != nil || err != nil) || kind != "missing" && (got != nil || err == nil) {
				t.Fatalf("kind=%s got=%+v err=%v", kind, got, err)
			}
		})
	}

}

func TestNativeForumDetailBindingMismatchStopsReads(t *testing.T) {
	r, mock := nativeForumDetailMock(t)
	nativeOnlineBinding(mock, "other-server")
	if _, err := r.ReadPost(context.Background(), NativeForumPostQuery{1000, 7, 12}); err == nil {
		t.Fatal("foreign binding admitted")
	}
}

func TestNativeForumDetailCurrentSchemaWitnessesReachPostSelect(t *testing.T) {
	for _, witness := range nativeForumCurrentSchemaWitnesses(t) {
		t.Run(witness.name, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumCurrentSchemaReadGuard(mock, witness)
			extended := onlineBBSViewDDLProven(witness.bbs)
			columns, cells := nativeForumDetailFixture(extended)
			q := NativeForumPostQuery{SiteID: 1000, ClassID: 7, PostID: 12}
			nativeForumDetailExpectPost(mock, q, columns, cells)
			got, err := r.ReadPost(context.Background(), q)
			if err != nil || got == nil || got.Post.ID != 12 || got.Post.SiteID != 1000 || got.Post.ClassID != 7 || got.Post.Extended != extended || !slices.Equal(got.cells, cells) || got.Post.ViewType.Valid {
				t.Fatalf("current schema snapshot=%+v err=%v", got, err)
			}
		})
	}
}

func TestNativeForumDetailCurrentSchemaViewOpenRetainsCompleteBBSWriteGuard(t *testing.T) {
	for _, witness := range nativeForumCurrentSchemaWitnesses(t) {
		t.Run(witness.name, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumCurrentSchemaReadGuard(mock, witness)
			nativeForumDetailCommandGuard(mock, witness.bbs)
			conn, _, columns, close, err := r.open(context.Background(), true, false)
			if err != nil || conn == nil {
				t.Fatalf("current class view open failed: %v", err)
			}
			if err := close(); err != nil {
				t.Fatal(err)
			}
			want, _ := nativeForumDetailFixture(onlineBBSViewDDLProven(witness.bbs))
			if !slices.Equal(columns, want) {
				t.Fatal("view open changed the complete bbs write fingerprint")
			}
		})
	}
}

func TestNativeForumDetailCurrentSchemaRefusesTypeIndexAndUnknownBeforeSelect(t *testing.T) {
	for _, witness := range nativeForumCurrentSchemaRejectedWitnesses(t) {
		for _, command := range []bool{false, true} {
			t.Run(witness.name+"/command="+strconv.FormatBool(command), func(t *testing.T) {
				r, mock := nativeForumDetailMock(t)
				nativeForumCurrentSchemaReadGuard(mock, witness)
				if command {
					conn, _, columns, _, err := r.open(context.Background(), true, false)
					if conn != nil || len(columns) != 0 || !errors.Is(err, ErrNativeForumDetail) || err.Error() != ErrNativeForumDetail.Error() {
						t.Fatalf("unwitnessed schema reached view command metadata: %v", err)
					}
					return
				}
				got, err := r.ReadPost(context.Background(), NativeForumPostQuery{SiteID: 1000, ClassID: 7, PostID: 12})
				// A refused guard returns only its sentinel. An unexpected mocked
				// SELECT also wraps that sentinel, so inspect the full error too.
				if got != nil || !errors.Is(err, ErrNativeForumDetail) || err.Error() != ErrNativeForumDetail.Error() {
					t.Fatalf("unwitnessed schema reached post SELECT: %+v err=%v", got, err)
				}
			})
		}
	}
}

func nativeForumDetailExpectNeighbor(mock sqlmock.Sqlmock, q NativeForumPostQuery, columns []string, lower bool, rows ...[]sql.NullString) {
	query, args := nativeForumNeighborSelect(q, columns, lower)
	values := make([]driver.Value, len(args))
	for n, value := range args {
		values[n] = value
	}
	mock.ExpectQuery(query).WithArgs(values...).WillReturnRows(nativeForumDetailRows(columns, rows...))
}

func TestNativeForumDetailNeighborsUseActualRowsAndReferenceOrder(t *testing.T) {
	for _, extended := range []bool{false, true} {
		t.Run(strconv.FormatBool(extended), func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumDetailGuard(t, mock, extended, false, false)
			columns, current := nativeForumDetailFixture(extended)
			q := NativeForumPostQuery{1000, 7, 12}
			nativeForumDetailExpectPost(mock, q, columns, current)
			next, previous := slices.Clone(current), slices.Clone(current)
			next[0].String, next[slices.Index(columns, "book_title")].String = "3", "actual lower-ID post"
			previous[0].String, previous[slices.Index(columns, "book_title")].String = "28", "actual higher-ID post"
			nativeForumDetailExpectNeighbor(mock, q, columns, true, next)
			nativeForumDetailExpectNeighbor(mock, q, columns, false, previous)
			lowerQuery, _ := nativeForumNeighborSelect(q, columns, true)
			higherQuery, _ := nativeForumNeighborSelect(q, columns, false)
			if !strings.Contains(lowerQuery, "`id`<? ORDER BY `book_top` ASC,`reDate` DESC LIMIT 1") || !strings.Contains(higherQuery, "`id`>? ORDER BY `book_top` ASC,`reDate` ASC LIMIT 1") || strings.Contains(lowerQuery, "COALESCE") {
				t.Fatal("neighbor query guessed ID adjacency or changed the original order")
			}
			got, err := r.ReadNeighbors(context.Background(), q)
			if err != nil || got.Next == nil || got.Previous == nil || got.Next.ID != 3 || got.Previous.ID != 28 || got.Next.FreeRule.Valid || got.Previous.Title.String != "actual higher-ID post" || got.Next.Extended != extended {
				t.Fatalf("neighbors=%+v err=%v", got, err)
			}
		})
	}
}

func TestNativeForumDetailNeighborsAllowEmptyRangesAndResolveActualClass(t *testing.T) {
	r, mock := nativeForumDetailMock(t)
	nativeForumDetailGuard(t, mock, false, false, false)
	columns, current := nativeForumDetailFixture(false)
	q := NativeForumPostQuery{1000, 0, 12}
	nativeForumDetailExpectPost(mock, q, columns, current)
	nativeForumDetailExpectNeighbor(mock, NativeForumPostQuery{1000, 7, 12}, columns, true)
	nativeForumDetailExpectNeighbor(mock, NativeForumPostQuery{1000, 7, 12}, columns, false)
	got, err := r.ReadNeighbors(context.Background(), q)
	if err != nil || got.Next != nil || got.Previous != nil {
		t.Fatalf("empty neighbors=%+v err=%v", got, err)
	}
}

func TestNativeForumDetailNeighborsRejectForeignOrUnconfirmedRows(t *testing.T) {
	for _, kind := range []string{"foreign-site", "foreign-class", "wrong-direction", "unapproved", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			nativeForumDetailGuard(t, mock, false, false, false)
			columns, current := nativeForumDetailFixture(false)
			q := NativeForumPostQuery{1000, 7, 12}
			nativeForumDetailExpectPost(mock, q, columns, current)
			neighbor := slices.Clone(current)
			neighbor[0].String = "3"
			rows := [][]sql.NullString{neighbor}
			switch kind {
			case "foreign-site":
				neighbor[1].String = "2000"
			case "foreign-class":
				neighbor[2].String = "8"
			case "wrong-direction":
				neighbor[0].String = "28"
			case "unapproved":
				neighbor[slices.Index(columns, "isCheck")].String = "1"
			case "duplicate":
				rows = append(rows, neighbor)
			}
			nativeForumDetailExpectNeighbor(mock, q, columns, true, rows...)
			got, err := r.ReadNeighbors(context.Background(), q)
			if err == nil || got.Next != nil || got.Previous != nil {
				t.Fatal("unconfirmed neighbor row was admitted")
			}
		})
	}
}

func nativeForumReplyFixture() []sql.NullString {
	values := []string{"41", "1000", "1001", "reply author", "7", "12", "actual reply", "2026-11-16 00:00:01.000000", "0", "0", "0", "0", "0", "0"}
	cells := make([]sql.NullString, len(values))
	for n, value := range values {
		cells[n] = sql.NullString{String: value, Valid: true}
	}
	cells[8] = sql.NullString{}
	return cells
}

func TestNativeForumDetailRepliesObserveCountAndClampPage(t *testing.T) {
	r, mock := nativeForumDetailMock(t)
	nativeForumDetailGuard(t, mock, false, true, false)
	columns, cells := nativeForumDetailFixture(false)
	q := NativeForumReplyQuery{SiteID: 1000, ClassID: 7, PostID: 12, Page: 99, Size: 10, Descending: true}
	nativeForumDetailExpectPost(mock, NativeForumPostQuery{1000, 7, 12}, columns, cells)
	where, args := nativeForumReplyPredicate(q)
	// The stored-key validator contains a literal '?' inside its regex. Count
	// SQL parameters by the actual predicate shape and bound argument values.
	wantWhere := "`bookid`=? AND " + vcountVisitStoredKeySQL("`devid`") + "=CAST(? AS BINARY) AND `isCheck`=0 AND `book_top`=?"
	if where != wantWhere || !slices.Equal(args, []any{int64(12), "1000", int64(0)}) {
		t.Fatal("reply scope was not parameterized")
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_bbsre` WHERE "+where).WithArgs(int64(12), "1000", int64(0)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(21))
	query := "SELECT " + nativeForumDetailProjection(nativeForumDetailReplyColumns, map[string]bool{"redate": true}) + " FROM `wap_bbsre` WHERE " + where + " ORDER BY `id` DESC,`HangBiaoShi` ASC LIMIT ? OFFSET ?"
	mock.ExpectQuery(query).WithArgs(int64(12), "1000", int64(0), int64(10), int64(20)).WillReturnRows(nativeForumDetailRows(nativeForumDetailReplyColumns, nativeForumReplyFixture()))
	got, err := r.ReadReplies(context.Background(), q)
	if err != nil || got.Total != 21 || got.Page != 3 || got.Pages != 3 || len(got.Replies) != 1 || got.Replies[0].Content.String != "actual reply" || got.Replies[0].Reward.Valid {
		t.Fatalf("reply page=%+v err=%v", got, err)
	}
}

func TestNativeForumDetailReplyPreservesMovedClassAndRejectsForeignFilter(t *testing.T) {
	q := NativeForumReplyQuery{SiteID: 1000, ClassID: 7, PostID: 12, Page: 1, Size: 10}
	cells := nativeForumReplyFixture()
	cells[4].String = "8"
	if reply, err := nativeForumMapReply(nativeCommonRow{columns: nativeForumDetailReplyColumns, values: cells}, q); err != nil || reply.ClassID.Int64 != 8 {
		t.Fatal("historical moved reply class was rejected")
	}
	cells[4] = sql.NullString{}
	if reply, err := nativeForumMapReply(nativeCommonRow{columns: nativeForumDetailReplyColumns, values: cells}, q); err != nil || reply.ClassID.Valid {
		t.Fatal("optional reply class lost SQL NULL")
	}
	author := int64(1002)
	q.AuthorID = &author
	cells = nativeForumReplyFixture()
	if _, err := nativeForumMapReply(nativeCommonRow{columns: nativeForumDetailReplyColumns, values: cells}, q); err == nil {
		t.Fatal("foreign reply author admitted")
	}
	q.AuthorID, q.Pinned = nil, true
	if _, err := nativeForumMapReply(nativeCommonRow{columns: nativeForumDetailReplyColumns, values: cells}, q); err == nil {
		t.Fatal("ordinary reply admitted into pinned list")
	}
}

func TestNativeForumDetailReplyRejectsForeignPostSiteAndInvalidDate(t *testing.T) {
	q := NativeForumReplyQuery{SiteID: 1000, ClassID: 7, PostID: 12, Page: 1, Size: 10}
	for _, kind := range []string{"foreign-site", "foreign-post", "unapproved", "invalid-date"} {
		t.Run(kind, func(t *testing.T) {
			cells := nativeForumReplyFixture()
			switch kind {
			case "foreign-site":
				cells[1].String = "2000"
			case "foreign-post":
				cells[5].String = "13"
			case "unapproved":
				cells[10].String = "1"
			case "invalid-date":
				cells[7].String = "not a date"
			}
			if _, err := nativeForumMapReply(nativeCommonRow{columns: nativeForumDetailReplyColumns, values: cells}, q); err == nil {
				t.Fatal("invalid reply was admitted")
			}
		})
	}
}

func nativeForumDetailSnapshot(t *testing.T, binding NativeMemberCommonEffectsBinding, nullView bool) NativeForumPostSnapshot {
	t.Helper()
	columns, cells := nativeForumDetailFixture(false)
	if nullView {
		cells[slices.Index(columns, "book_click")] = sql.NullString{}
	}
	post, err := nativeForumDetailMap(nativeCommonRow{columns: columns, values: cells}, binding)
	if err != nil {
		t.Fatal(err)
	}
	return post
}

func TestNativeForumDetailViewRequiresAdmissionAndPreflight(t *testing.T) {
	r, _ := nativeForumDetailMock(t)
	post := nativeForumDetailSnapshot(t, r.Binding, false)
	authorization := NativeForumViewAuthorization{SiteID: 1000, ClassID: 7, PostID: 12, AdmissionConfirmed: true, ResponsePreflightConfirmed: true, Increment: true}
	for _, kind := range []string{"no-admission", "no-preflight", "foreign-site", "forged-snapshot"} {
		t.Run(kind, func(t *testing.T) {
			a, snapshot := authorization, post
			switch kind {
			case "no-admission":
				a.AdmissionConfirmed = false
			case "no-preflight":
				a.ResponsePreflightConfirmed = false
			case "foreign-site":
				a.SiteID = 2000
			case "forged-snapshot":
				snapshot.Post.Content.String = "changed by caller"
			}
			got, err := r.RecordView(context.Background(), a, snapshot)
			if err == nil || got.Receipt.Attempted {
				t.Fatal("unconfirmed input reached mutation")
			}
		})
	}
	authorization.Increment = false
	got, err := r.RecordView(context.Background(), authorization, post)
	if err != nil || !got.Receipt.Confirmed || got.Receipt.Attempted || got.Post.Post != post.Post {
		t.Fatal("no-counter branch opened storage")
	}
}

func TestNativeForumDetailViewCASAndFullReadback(t *testing.T) {
	for _, kind := range []string{"increment", "sql-null", "cas-miss", "concurrent-increment", "content-drift", "execution-error", "readback-error", "affected-error"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			before := nativeForumDetailSnapshot(t, r.Binding, kind == "sql-null")
			nativeForumDetailGuard(t, mock, false, false, true)
			args := make([]driver.Value, len(before.cells)+1)
			args[0] = int64(1)
			for n, cell := range before.cells {
				if cell.Valid {
					args[n+1] = cell.String
				}
			}
			query := "UPDATE `wap_bbs` SET `book_click`=`book_click`+? WHERE " + nativeCountCAS(before.columns, nativeForumDetailDates)
			if strings.Count(query, "?") != len(before.columns)+1 || !strings.Contains(query, "BINARY `book_content` <=> BINARY ?") || !strings.Contains(query, "DATE_FORMAT(`reDate`") {
				t.Fatal("counter update lost full snapshot CAS")
			}
			execution := mock.ExpectExec(query).WithArgs(args...)
			if kind == "execution-error" {
				execution.WillReturnError(errors.New("owned write fault"))
			} else if kind == "affected-error" {
				execution.WillReturnResult(sqlmock.NewErrorResult(errors.New("owned affected fault")))
			} else {
				affected := int64(1)
				fresh := slices.Clone(before.cells)
				if kind == "increment" || kind == "concurrent-increment" || kind == "content-drift" || kind == "readback-error" {
					fresh[slices.Index(before.columns, "book_click")].String = "10"
				} else {
					affected = 0
				}
				if kind == "concurrent-increment" {
					affected = 0
				}
				if kind == "content-drift" {
					fresh[slices.Index(before.columns, "book_content")].String = "concurrent edit"
				}
				execution.WillReturnResult(sqlmock.NewResult(0, affected))
				if kind == "readback-error" {
					query, args := nativeForumPostSelect(NativeForumPostQuery{1000, 7, 12}, before.columns)
					values := make([]driver.Value, len(args))
					for n, value := range args {
						values[n] = value
					}
					mock.ExpectQuery(query).WithArgs(values...).WillReturnError(errors.New("owned readback fault"))
				} else {
					nativeForumDetailExpectPost(mock, NativeForumPostQuery{1000, 7, 12}, before.columns, fresh)
				}
			}
			got, err := r.RecordView(context.Background(), NativeForumViewAuthorization{SiteID: 1000, ClassID: 7, PostID: 12, AdmissionConfirmed: true, ResponsePreflightConfirmed: true, Increment: true}, before)
			failed := kind != "increment" && kind != "sql-null"
			if failed && (err == nil || !got.Receipt.Attempted || got.Receipt.Confirmed || !got.RetryForbidden) || !failed && (err != nil || !got.Receipt.Confirmed || got.RetryForbidden) {
				t.Fatalf("kind=%s result=%+v err=%v", kind, got, err)
			}
			if kind == "increment" && got.Post.Post.Views.Int64 != 10 || kind == "sql-null" && got.Post.Post.Views.Valid {
				t.Fatal("SQL NULL/counter arithmetic changed")
			}
		})
	}
}

func TestNativeForumDetailViewUsesAuthorizedSignedDelta(t *testing.T) {
	for _, tc := range []struct {
		text  string
		delta int64
	}{{"", 1}, {"00", 0}, {"0", 0}, {"-2", -2}, {"+03", 3}} {
		t.Run("delta="+tc.text, func(t *testing.T) {
			r, mock := nativeForumDetailMock(t)
			before := nativeForumDetailSnapshot(t, r.Binding, false)
			nativeForumDetailGuard(t, mock, false, false, true)
			args := make([]driver.Value, len(before.cells)+1)
			args[0] = tc.delta
			for n, cell := range before.cells {
				if cell.Valid {
					args[n+1] = cell.String
				}
			}
			query := "UPDATE `wap_bbs` SET `book_click`=`book_click`+? WHERE " + nativeCountCAS(before.columns, nativeForumDetailDates)
			affected := int64(1)
			if tc.delta == 0 {
				affected = 0
			}
			mock.ExpectExec(query).WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, affected))
			fresh := slices.Clone(before.cells)
			fresh[slices.Index(before.columns, "book_click")].String = strconv.FormatInt(9+tc.delta, 10)
			nativeForumDetailExpectPost(mock, NativeForumPostQuery{1000, 7, 12}, before.columns, fresh)
			got, err := r.RecordView(context.Background(), NativeForumViewAuthorization{SiteID: 1000, ClassID: 7, PostID: 12, AdmissionConfirmed: true, ResponsePreflightConfirmed: true, Increment: true, DeltaText: tc.text}, before)
			if err != nil || !got.Receipt.Confirmed || got.Post.Post.Views.Int64 != 9+tc.delta {
				t.Fatalf("delta=%q result=%+v err=%v", tc.text, got, err)
			}
		})
	}
}

func TestNativeForumDetailViewRejectsMalformedOrOverflowDelta(t *testing.T) {
	for _, text := range []string{"1;DROP TABLE wap_bbs", " 1", "1 ", "+", "--2", "1.5", "9223372036854775808"} {
		if _, err := nativeForumViewDelta(text); err == nil {
			t.Fatalf("invalid delta %q accepted", text)
		}
	}
	r, _ := nativeForumDetailMock(t)
	for _, tc := range []struct {
		views int64
		delta string
	}{{math.MaxInt64, "1"}, {math.MinInt64, "-1"}} {
		before := nativeForumDetailSnapshot(t, r.Binding, false)
		before.cells[slices.Index(before.columns, "book_click")].String = strconv.FormatInt(tc.views, 10)
		before.Post.Views.Int64 = tc.views
		got, err := r.RecordView(context.Background(), NativeForumViewAuthorization{SiteID: 1000, ClassID: 7, PostID: 12, AdmissionConfirmed: true, ResponsePreflightConfirmed: true, Increment: true, DeltaText: tc.delta}, before)
		if err == nil || got.Receipt.Attempted {
			t.Fatal("overflow delta reached mutation")
		}
	}
}
