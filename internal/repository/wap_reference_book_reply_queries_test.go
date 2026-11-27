package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceBookReplyTopWhere = "devid='1000' and bookid=101 and ischeck=0 and book_top=1 "
const referenceBookReplyCountWhere = "devid='1000' and bookid=101 and ischeck=0 and book_top=0  and userid=23"
const referenceBookReplyCountSQL = "SELECT `id` AS `id`,`devid` AS `devid` FROM `wap_bbsre` WHERE `bookid`=? AND `ischeck`=? AND `book_top`=? AND `userid`=?"
const referenceBookReplyTopProjection = "`id` AS `id`,`devid` AS `devid`,`userid` AS `userid`,`nickname` AS `nickname`,`classid` AS `classid`,`bookid` AS `bookid`,`content` AS `content`,`redate` AS `redate`,`myGetMoney` AS `myGetMoney`,`book_top` AS `book_top`,`isCheck` AS `isCheck`,`HangBiaoShi` AS `HangBiaoShi`,`isdown` AS `isdown`,`reply` AS `reply`,`sex` AS `sex`,`city` AS `city`,`money` AS `money`,`expr` AS `expr`,`headimg` AS `headimg`,`idname` AS `idname`,`isonline` AS `isonline`"

func referenceBookReplyTopSQL(direction int32, user bool) string {
	query := "SELECT " + referenceBookReplyTopProjection + " FROM `wap_bbsre_view` WHERE `bookid`=? AND `ischeck`=? AND `book_top`=?"
	if user {
		query += " AND `userid`=?"
	}
	order := "ASC"
	if direction == 0 {
		order = "DESC"
	}
	return query + " ORDER BY `id` " + order
}

func referenceBookReplyQueryBLL(t *testing.T) (*WAPBBSReplyBLL, Users, sqlmock.Sqlmock) {
	t.Helper()
	repo, mock := testRepo(t)
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{Users: repo, CommandDB: repo.DB}, nil
	}}
	b, err := runtime.NewBBSReplyBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	return b, repo, mock
}

func referenceBookReplyTopRow(id int64, site driver.Value) []driver.Value {
	values := replyListTestRow(id, site)
	values[6], values[9] = "[prepared raw content]", int16(1)
	return append(values, int16(1), "city", int64(17), int64(19), "face.gif", "id.png#abc", "1")
}

func TestWAPReferenceBookReplyQueryCanonicalPlansAndDirections(t *testing.T) {
	for _, direction := range []int32{0, 1, -1, 2147483647} {
		for _, user := range []bool{false, true} {
			where := referenceBookReplyTopWhere
			args := []any{int64(101), int64(0), int64(1)}
			if user {
				where += " and userid=23"
				args = append(args, int64(23))
			}
			plan, err := planReferenceBookReplyQuery(legacy.TextFromString(where), direction, false)
			if err != nil || plan.query != referenceBookReplyTopSQL(direction, user) || !reflect.DeepEqual(plan.args, args) || !reflect.DeepEqual(plan.columns, wapReferenceReplyColumns()) {
				t.Fatalf("Top direction/filter plan changed: %+v %v", plan, err)
			}
			if strings.Contains(plan.query, "LIMIT") || strings.Contains(plan.query, "HangBiaoShi` ASC") || strings.Contains(plan.query, "`devid`=?") {
				t.Fatalf("Top gained paging/tie-order/native equality: %s", plan.query)
			}
		}
	}
	plan, err := planReferenceBookReplyQuery(legacy.TextFromString(referenceBookReplyCountWhere), 0, true)
	if err != nil || plan.query != referenceBookReplyCountSQL || !reflect.DeepEqual(plan.args, []any{int64(101), int64(0), int64(0), int64(23)}) || !reflect.DeepEqual(plan.columns, []string{"id", "devid"}) {
		t.Fatalf("base-table count(id) candidate plan changed: %+v %v", plan, err)
	}
	if _, err := planReferenceBookReplyQuery(legacy.TextFromString("devid='-9223372036854775808' and bookid=9223372036854775807 and ischeck=0 and book_top=1 and userid=9223372036854775807"), 0, false); err != nil {
		t.Fatalf("canonical Int64 boundary rejected: %v", err)
	}
	for _, where := range []string{
		"", "devid='01000' and bookid=101 and ischeck=0 and book_top=1",
		"devid='+1000' and bookid=101 and ischeck=0 and book_top=1",
		"devid='-0' and bookid=101 and ischeck=0 and book_top=1",
		"devid='1000' and bookid=0 and ischeck=0 and book_top=1",
		"devid='1000' and bookid=0101 and ischeck=0 and book_top=1",
		"devid='1000' and bookid=101 and ischeck=1 and book_top=1",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=2",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=1 and userid=0",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=1 and userid=023",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=1 and userid=+23",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=1 and userid=9223372036854775808",
		"devid='1000' and bookid=101 and ischeck=0 and book_top=1 OR 1=1",
	} {
		if _, err := planReferenceBookReplyQuery(legacy.TextFromString(where), 0, false); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
			t.Fatalf("unknown canonical condition escaped: %q %v", where, err)
		}
	}
}

func TestWAPReferenceBookReplyTopFullMappingNoTenRowLimit(t *testing.T) {
	for _, badEleventh := range []bool{false, true} {
		t.Run(strconv.FormatBool(badEleventh), func(t *testing.T) {
			b, _, mock := referenceBookReplyQueryBLL(t)
			rows := sqlmock.NewRows(wapReferenceReplyColumns())
			for i := 0; i < 12; i++ {
				values := referenceBookReplyTopRow(int64(12-i), "1000")
				if badEleventh && i == 10 {
					values[7] = nil
				}
				rows.AddRow(values...)
			}
			mock.ExpectQuery(referenceBookReplyTopSQL(0, false)).WithArgs(int64(101), int64(0), int64(1)).WillReturnRows(rows).RowsWillBeClosed()
			got, err := b.GetReferenceListTopVo(legacy.TextFromString(referenceBookReplyTopWhere), 0)
			if badEleventh {
				if got != nil || !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatalf("11th mapper failure skipped/partial list escaped: %#v %v", got, err)
				}
				return
			}
			if err != nil || got == nil || len(got.Rows) != 12 {
				t.Fatalf("Top was limited or failed: %#v %v", got, err)
			}
			for i, row := range got.Rows {
				if row.ID != int64(12-i) || row.Content.String() != "[prepared raw content]" || row.HangBiaoShi != 0 || row.MyGetMoney != 7 || row.Reference == nil || row.Reference.City.String() != "city" || row.Reference.Money != 17 || row.Reference.Expr != 19 || row.Reference.Sex.String() != "1" || row.Reference.HeadImg.String() != "face.gif" || row.Reference.IDName.String() != "id.png#abc" || row.Reference.IsOnline.String() != "1" {
					t.Fatalf("complete/raw reference mapping changed at %d: %#v", i, row)
				}
			}
		})
	}
}

func TestWAPReferenceBookReplyTopLegacyEqualityAndNullList(t *testing.T) {
	b, _, mock := referenceBookReplyQueryBLL(t)
	rows := sqlmock.NewRows(wapReferenceReplyColumns())
	for i, site := range []driver.Value{nil, "other", "01000", " 1000", "1000 ", "\uff11\uff10\uff10\uff10"} {
		values := referenceBookReplyTopRow(int64(i+1), site)
		if i < 4 {
			values[7] = nil // Unmatched rows are not mapped.
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(referenceBookReplyTopSQL(1, true)).WithArgs(int64(101), int64(0), int64(1), int64(23)).WillReturnRows(rows).RowsWillBeClosed()
	got, err := b.GetReferenceListTopVo(legacy.TextFromString(referenceBookReplyTopWhere+" and userid=23"), 1)
	if err != nil || got == nil || len(got.Rows) != 2 || got.Rows[0].ID != 5 || got.Rows[1].ID != 6 {
		t.Fatalf("legacy equality/native ascending row order changed: %#v %v", got, err)
	}
	for _, dataset := range []*auth.WAPCounterDataset{nil, {Tables: &auth.WAPCounterTables{}}, auth.NewWAPCounterDataset(nil)} {
		if got, err := auth.MapWAPReferenceBBSReplyListDataset(dataset, auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()}); got != nil || err != nil {
			t.Fatalf("nil/empty source dataset no longer returns null: %#v %v", got, err)
		}
	}
	b, _, mock = referenceBookReplyQueryBLL(t)
	mock.ExpectQuery(referenceBookReplyTopSQL(0, false)).WithArgs(int64(101), int64(0), int64(1)).WillReturnRows(sqlmock.NewRows(wapReferenceReplyColumns())).RowsWillBeClosed()
	if got, err := b.GetReferenceListTopVo(legacy.TextFromString(referenceBookReplyTopWhere), 0); got != nil || err != nil {
		t.Fatalf("empty query became nonnil list: %#v %v", got, err)
	}
}

func TestWAPReferenceBookReplyCountBaseSnapshotNullAndLegacyEquality(t *testing.T) {
	b, _, mock := referenceBookReplyQueryBLL(t)
	rows := sqlmock.NewRows([]string{"id", "devid"}).
		AddRow(1, "1000").AddRow(2, "1000 ").AddRow(3, "\uff11\uff10\uff10\uff10  ").
		AddRow(nil, "1000").AddRow(5, nil).AddRow(6, "01000").AddRow(7, " 1000").AddRow(8, "other")
	mock.ExpectQuery(referenceBookReplyCountSQL).WithArgs(int64(101), int64(0), int64(0), int64(23)).WillReturnRows(rows).RowsWillBeClosed()
	got, err := b.GetReferenceListCount(legacy.TextFromString(referenceBookReplyCountWhere))
	if err != nil || got != 3 {
		t.Fatalf("COUNT(id)/legacy equality changed: %d %v", got, err)
	}
	b, _, mock = referenceBookReplyQueryBLL(t)
	mock.ExpectQuery(referenceBookReplyCountSQL).WithArgs(int64(101), int64(0), int64(0), int64(23)).WillReturnRows(sqlmock.NewRows([]string{"id", "devid"})).RowsWillBeClosed()
	if got, err := b.GetReferenceListCount(legacy.TextFromString(referenceBookReplyCountWhere)); err != nil || got != 0 {
		t.Fatalf("empty COUNT(id) changed: %d %v", got, err)
	}
	for _, count := range []int64{0, 1, 2147483647} {
		got, err := referenceBookReplyCountInt32(count)
		if err != nil || int64(got) != count {
			t.Fatalf("valid Int32 COUNT changed: %d %v", got, err)
		}
	}
	if got, err := referenceBookReplyCountInt32(2147483648); got != 0 {
		t.Fatalf("overflow wrapped: %d %v", got, err)
	} else {
		var sqlErr *WAPBBSListSQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 8115 {
			t.Fatalf("COUNT Int32 overflow adapter changed: %v", err)
		}
	}
}

func TestWAPReferenceBookReplyCountCannotIgnoreUnresolvedCandidate(t *testing.T) {
	for _, site := range []string{"\u4e2d\u6587", string([]byte{0xff})} {
		b, _, mock := referenceBookReplyQueryBLL(t)
		mock.ExpectQuery(referenceBookReplyCountSQL).WithArgs(int64(101), int64(0), int64(0), int64(23)).WillReturnRows(sqlmock.NewRows([]string{"id", "devid"}).AddRow(1, "1000").AddRow(2, site)).RowsWillBeClosed()
		if got, err := b.GetReferenceListCount(legacy.TextFromString(referenceBookReplyCountWhere)); got != 0 || err == nil {
			t.Fatalf("existence shortcut returned an unqualified count: %d %v", got, err)
		}
	}
}

func TestWAPReferenceBookReplyQueriesSavedOwnerOpenAndDriverErrors(t *testing.T) {
	t.Run("saved-command-owner", func(t *testing.T) {
		users, _ := testRepo(t)
		commands, mock := testRepo(t)
		users.Timeout = time.Nanosecond
		resolves := 0
		runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			resolves++
			return &WAPBLLConnection{Users: users, CommandDB: commands.DB}, nil
		}}
		b, err := runtime.NewBBSReplyBLL(context.Background(), legacy.TextFromString("saved"))
		if err != nil {
			t.Fatal(err)
		}
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("re-resolved saved DAL"); return nil, nil }
		mock.ExpectQuery(referenceBookReplyTopSQL(0, false)).WithArgs(int64(101), int64(0), int64(1)).WillReturnRows(sqlmock.NewRows(wapReferenceReplyColumns())).RowsWillBeClosed()
		if _, err := b.GetReferenceListTopVo(legacy.TextFromString(referenceBookReplyTopWhere), 0); err != nil || resolves != 1 {
			t.Fatalf("saved CommandDB changed: resolves=%d err=%v", resolves, err)
		}
	})
	t.Run("count-null-Trim-before-Open", func(t *testing.T) {
		b := &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{}}
		if _, err := b.GetReferenceListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("nil strWhere.Trim did not precede missing pool: %v", err)
		}
	})
	t.Run("closed-pool-before-plan", func(t *testing.T) {
		b, repo, mock := referenceBookReplyQueryBLL(t)
		mock.ExpectClose()
		if err := repo.DB.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := b.GetReferenceListTopVo(nil, 0); err == nil || err.Error() != "sql: database is closed" {
			t.Fatalf("Top plan preceded failed Open: %v", err)
		}
		if _, err := b.GetReferenceListCount(legacy.TextFromString("bad")); err == nil || err.Error() != "sql: database is closed" {
			t.Fatalf("Count plan preceded failed Open: %v", err)
		}
	})
	failure := errors.New("reference-query-driver-error")
	for _, name := range []string{"query", "late-rows", "close", "projection"} {
		t.Run(name, func(t *testing.T) {
			b, _, mock := referenceBookReplyQueryBLL(t)
			expect := mock.ExpectQuery(referenceBookReplyTopSQL(0, false)).WithArgs(int64(101), int64(0), int64(1))
			want := failure
			rows := sqlmock.NewRows(wapReferenceReplyColumns()).AddRow(referenceBookReplyTopRow(3, "1000")...).AddRow(referenceBookReplyTopRow(2, "1000")...).AddRow(referenceBookReplyTopRow(1, "1000")...)
			switch name {
			case "query":
				expect.WillReturnError(failure)
			case "late-rows":
				expect.WillReturnRows(rows.RowError(1, failure)).RowsWillBeClosed()
			case "close":
				expect.WillReturnRows(rows.RowError(1, io.EOF).CloseError(failure)).RowsWillBeClosed()
			case "projection":
				want = ErrWAPBBSReplyStoragePending
				expect.WillReturnRows(sqlmock.NewRows([]string{"id", "devid"})).RowsWillBeClosed()
			}
			if got, err := b.GetReferenceListTopVo(legacy.TextFromString(referenceBookReplyTopWhere), 0); got != nil || !errors.Is(err, want) {
				t.Fatalf("driver %s error changed: %#v %v", name, got, err)
			}
		})
	}
}

func TestWAPReferenceBookReplyOrdinaryOptionalUserKeepsOldGate(t *testing.T) {
	text := legacy.TextFromString
	for _, user := range []string{"23", "9223372036854775807"} {
		parameters := replyListTestParameters(t, 12, 10, 1, 1, "1000")
		parameters[0].Value = text("wap_bbsre_VIEW")
		parameters[9].Value = text("devid='1000' and bookid=101 and ischeck=0 and book_top=0  and userid=" + user)
		plan, err := planWAPBBSReplyListProfile(1, text(auth.WAPBBSReplyListCommand), parameters, true)
		if err != nil || !strings.Contains(plan.query, " AND `userid`=CAST(? AS DECIMAL(38,0))") || !reflect.DeepEqual(plan.args, []any{"101", "0", "0", user}) {
			t.Fatalf("reference ordinary userid binding changed: %+v %v", plan, err)
		}
		parameters[0].Value = text("wap_bbsre")
		if _, err := planWAPBBSReplyListProfile(1, text(auth.WAPBBSReplyListCommand), parameters, false); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
			t.Fatalf("old ordinary gate accepted new userid filter: %v", err)
		}
	}
	for _, user := range []string{"0", "-23", "+23", "023", "9223372036854775808", "23 and userid=24"} {
		parameters := replyListTestParameters(t, 12, 10, 1, 1, "1000")
		parameters[0].Value = text("wap_bbsre_VIEW")
		parameters[9].Value = text("devid='1000' and bookid=101 and ischeck=0 and book_top=0 and userid=" + user)
		if _, err := planWAPBBSReplyListProfile(1, text(auth.WAPBBSReplyListCommand), parameters, true); !errors.Is(err, ErrWAPBBSReplyStoragePending) {
			t.Fatalf("noncanonical optional userid accepted: %q %v", user, err)
		}
	}
}
