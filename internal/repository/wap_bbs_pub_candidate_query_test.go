package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func pubCandidateTestPage(where string) WAPBBSPageQuery {
	return WAPBBSPageQuery{Fields: legacy.TextFromString("id,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(where), TotalCount: 3, PageSize: 2, PageIndex: 2}
}

func pubCandidateTestMock(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return conn, mock
}

func pubCandidateTestQuery(mock sqlmock.Sqlmock, plan wapBBSListPlan) *sqlmock.ExpectedQuery {
	args := make([]driver.Value, len(plan.args))
	for i, arg := range plan.args {
		args[i] = arg
	}
	return mock.ExpectQuery(plan.query).WithArgs(args...)
}

func pubCandidateTestIDs(t *testing.T, data *auth.WAPCounterDataset) []int64 {
	t.Helper()
	if data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil {
		t.Fatal("candidate dataset shape", data)
	}
	ids := make([]int64, 0, len(data.Tables.Values[0].Rows.Values))
	for _, row := range data.Tables.Values[0].Rows.Values {
		id, ok := row.Cells["id"].(*auth.WAPCountInt64)
		if !ok || id == nil {
			t.Fatal("candidate id boxing", row)
		}
		ids = append(ids, id.Value)
	}
	return ids
}

func TestNewWAPBBSPubCandidateDefaultAndMissingResource(t *testing.T) {
	count, err := planWAPBBSListCountWithPub(legacy.TextFromString("select count(id) from wap_bbs where userid=+0007"), nil)
	if err != nil || count.pub != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE `userid`=CAST(? AS DECIMAL(38,0))" || !reflect.DeepEqual(count.args, []any{"7"}) {
		t.Fatal("default count contract changed", count, err)
	}
	topSource := legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where userid=7 order by book_top desc")
	top, err := planWAPBBSListTopWithPub(topSource, nil)
	if err != nil || top.pub != nil || !strings.Contains(top.query, "COUNT(*) OVER (PARTITION BY `book_top`) AS `_bbs_tie_count`") || !strings.HasSuffix(top.query, "ORDER BY `book_top` DESC") || !reflect.DeepEqual(top.args, []any{"7"}) {
		t.Fatal("default pinned contract changed", top, err)
	}
	page, err := planWAPBBSListPageWithPub(pubCandidateTestPage("userid=7"), nil)
	if err != nil || page.pub != nil || !strings.Contains(page.query, "LIMIT ?) AS `_bbs_first`") || !reflect.DeepEqual(page.args, []any{"7", int32(4), int32(1)}) {
		t.Fatal("default nested TOP/stale total contract changed", page, err)
	}
	input := pubCandidateTestPage("book_pub='12'")
	input.PageSize = 0
	for _, makePlan := range []func() (wapBBSListPlan, error){
		func() (wapBBSListPlan, error) {
			return planWAPBBSListCountWithPub(legacy.TextFromString("select count(id) from wap_bbs where book_pub='12'"), nil)
		},
		func() (wapBBSListPlan, error) {
			return planWAPBBSListTopWithPub(legacy.TextFromString("select "+wapBBSListTopColumns+" from wap_bbs where book_pub='12' order by book_top desc"), nil)
		},
		func() (wapBBSListPlan, error) { return planWAPBBSListPageWithPub(input, nil) },
	} {
		if _, err := makePlan(); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("nil resource admitted pub, including zero TOP", err)
		}
	}
	input.TotalCount = math.MaxInt32 + 1
	input.Fields = nil
	_, err = planWAPBBSListPageWithPub(input, nil)
	var parameter *WAPBBSListParameterError
	if !errors.As(err, &parameter) || parameter.Parameter != "@TotalCount" || !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("Open/parameter collection failure order changed", err)
	}
	if _, err := queryWAPBBSPubCount(context.Background(), nil, wapBBSListPlan{}); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("incomplete count candidate accepted", err)
	}
	if _, err := queryWAPBBSPubDataset(context.Background(), nil, wapBBSListPlan{}); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("incomplete dataset candidate accepted", err)
	}
}

func TestNewWAPBBSPubCandidateSavedBundlePipeline(t *testing.T) {
	path := os.Getenv("KELIN_SQL80_CANDIDATE_BUNDLE")
	if path == "" {
		t.Skip("explicit saved scalar bundle not supplied for new candidate query pipeline")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("explicit absolute candidate bundle path required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := sql80resources.LoadBundle(raw, bbsPubScalarBundleSHA256)
	if err != nil {
		t.Fatal(err)
	}
	countPlan := func(t *testing.T, where string) wapBBSListPlan {
		t.Helper()
		plan, err := planWAPBBSListCountWithPub(legacy.TextFromString("select count(id) from wap_bbs where "+where), bundle)
		if err != nil || plan.pub == nil {
			t.Fatal("explicit count candidate", plan, err)
		}
		return plan
	}
	pagePlan := func(t *testing.T, input WAPBBSPageQuery) wapBBSListPlan {
		t.Helper()
		plan, err := planWAPBBSListPageWithPub(input, bundle)
		if err != nil || plan.pub == nil {
			t.Fatal("explicit page candidate", plan, err)
		}
		return plan
	}
	t.Run("single-select-args-or-and-three-values", func(t *testing.T) {
		plan := countPlan(t, "userid=7 and (book_pub='12' or id=99)")
		wantSQL := "SELECT `id` AS `id`,`book_pub` AS `_bbs_pub`,(`userid`=CAST(? AS DECIMAL(38,0))) AS `_bbs_predicate_0`,(`id`=CAST(? AS DECIMAL(38,0))) AS `_bbs_predicate_1` FROM `wap_bbs` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
		if plan.query != wantSQL || !reflect.DeepEqual(plan.args, []any{"7", "99", "7"}) || !plan.pub.count || plan.dateClock {
			t.Fatal("single SELECT necessary WHERE/projection occurrence order", plan)
		}
		conn, mock := pubCandidateTestMock(t)
		rows := sqlmock.NewRows([]string{"id", "_bbs_pub", "_bbs_predicate_0", "_bbs_predicate_1"}).
			AddRow(1, "12", 1, 0).
			AddRow(2, "13", 1, 1).
			AddRow(3, nil, 1, 1).
			AddRow(4, "12", 0, 1).
			AddRow(5, "12", nil, 1).
			AddRow(6, nil, 1, 0).
			AddRow(7, "13", 1, nil).
			AddRow(nil, "12", 1, 0)
		pubCandidateTestQuery(mock, plan).WillReturnRows(rows).RowsWillBeClosed()
		got, err := queryWAPBBSPubCount(context.Background(), conn, plan)
		if err != nil || got != 3 {
			t.Fatal("full SQL truth/OR sibling/NULL COUNT(id) differs", got, err)
		}
	})
	t.Run("or-sibling-does-not-become-where", func(t *testing.T) {
		plan := countPlan(t, "book_pub='12' or userid=7")
		if strings.Contains(plan.query, " WHERE ") || !reflect.DeepEqual(plan.args, []any{"7"}) {
			t.Fatal("OR sibling borrowed as mandatory WHERE", plan)
		}
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub", "_bbs_predicate_0"}).AddRow(1, "12", 0).AddRow(2, "13", 1)).RowsWillBeClosed()
		if got, err := queryWAPBBSPubCount(context.Background(), conn, plan); err != nil || got != 2 {
			t.Fatal("OR branch lost candidate", got, err)
		}
	})
	t.Run("raw-utf16-null-empty-nul", func(t *testing.T) {
		// Expectations reuse saved sequence facts; this does not collect native SQL.
		plan := countPlan(t, "book_pub='12'")
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub"}).
			AddRow(1, "12").AddRow(2, "\uff11\uff12").AddRow(3, "1\u0e4c2").AddRow(4, "\U0001f60012").
			AddRow(5, "1\x00\u0e4c2").AddRow(6, "").AddRow(7, nil)).RowsWillBeClosed()
		if got, err := queryWAPBBSPubCount(context.Background(), conn, plan); err != nil || got != 4 {
			t.Fatal("raw stored UTF16/surrogate/NUL mapping changed", got, err)
		}
		empty := countPlan(t, "book_pub=''")
		pubCandidateTestQuery(mock, empty).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub"}).AddRow(8, "").AddRow(9, nil).AddRow(10, "12")).RowsWillBeClosed()
		if got, err := queryWAPBBSPubCount(context.Background(), conn, empty); err != nil || got != 1 {
			t.Fatal("NULL and empty conflated", got, err)
		}
	})
	t.Run("filter-before-window-stale-total", func(t *testing.T) {
		input := pubCandidateTestPage("book_pub='12'")
		before := input
		plan := pagePlan(t, input)
		if !reflect.DeepEqual(input, before) || plan.pub.first != 4 || plan.pub.last != 1 || len(plan.args) != 0 || strings.Contains(plan.query, " LIMIT ") || strings.Contains(plan.query, "_bbs_tie_count") || !strings.HasSuffix(plan.query, "ORDER BY `id` ASC,`hangbiaoshi` ASC") {
			t.Fatal("pre-filter SQL pagination or total repaired", plan)
		}
		conn, mock := pubCandidateTestMock(t)
		rows := sqlmock.NewRows([]string{"id", "hangbiaoshi", "_bbs_pub", "_bbs_pub_order_0", "_bbs_pub_order_1"})
		for id := int64(1); id <= 9; id++ {
			pub := "12"
			if id%2 == 0 {
				pub = "13"
			}
			rows.AddRow(id, 0, pub, id, 0)
		}
		pubCandidateTestQuery(mock, plan).WillReturnRows(rows).RowsWillBeClosed()
		data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
		if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{7}) {
			t.Fatal("filter must precede inner/reverse TOP; stale total preserved", data, err)
		}
	})
	t.Run("complete-filtered-order-ties", func(t *testing.T) {
		input := pubCandidateTestPage("book_pub='12'")
		input.Fields = legacy.TextFromString("id,book_click,hangbiaoshi")
		input.OrderField = legacy.TextFromString("book_click")
		input.TotalCount, input.PageSize, input.PageIndex = 1, 1, 1
		plan := pagePlan(t, input)
		if !slices.Equal(plan.pub.order, []string{"book_click", "hangbiaoshi"}) || !strings.HasSuffix(plan.query, "ORDER BY `book_click` ASC,`hangbiaoshi` ASC") {
			t.Fatal("added id tie-breaker", plan)
		}
		columns := []string{"id", "book_click", "hangbiaoshi", "_bbs_pub", "_bbs_pub_order_0", "_bbs_pub_order_1"}
		for _, tc := range []struct {
			name, secondPub string
			pending         bool
		}{{"discarded-tie", "13", false}, {"qualified-tie-outside-window", "12", true}} {
			t.Run(tc.name, func(t *testing.T) {
				conn, mock := pubCandidateTestMock(t)
				pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows(columns).AddRow(1, 8, 0, "12", 8, 0).AddRow(2, 8, 0, tc.secondPub, 8, 0)).RowsWillBeClosed()
				data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
				if tc.pending {
					if !errors.Is(err, ErrWAPBBSListStoragePending) || data != nil {
						t.Fatal("complete selected tie accepted", data, err)
					}
				} else if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1}) {
					t.Fatal("discarded pub contaminated tie", data, err)
				}
			})
		}
	})
	t.Run("unselected-tie-does-not-poison-page", func(t *testing.T) {
		input := pubCandidateTestPage("book_pub='12'")
		input.Fields, input.OrderField = legacy.TextFromString("id,book_click,hangbiaoshi"), legacy.TextFromString("book_click")
		input.TotalCount, input.PageSize, input.PageIndex = 3, 1, 1
		plan := pagePlan(t, input)
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "book_click", "hangbiaoshi", "_bbs_pub", "_bbs_pub_order_0", "_bbs_pub_order_1"}).AddRow(1, 1, 0, "12", 1, 0).AddRow(2, 2, 0, "12", 2, 0).AddRow(3, 2, 0, "12", 2, 0)).RowsWillBeClosed()
		data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
		if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1}) {
			t.Fatal("unselected complete tie polluted output", data, err)
		}
	})
	t.Run("zero-top-still-binds-select", func(t *testing.T) {
		input := pubCandidateTestPage("book_pub='12' and userid=7")
		input.PageSize = 0
		plan := pagePlan(t, input)
		if !strings.HasSuffix(plan.query, "ORDER BY `id` ASC,`hangbiaoshi` ASC LIMIT 0") || !reflect.DeepEqual(plan.args, []any{"7", "7"}) {
			t.Fatal("zero TOP bypassed original SELECT or parameter binding", plan)
		}
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "hangbiaoshi", "_bbs_pub", "_bbs_predicate_0", "_bbs_pub_order_0", "_bbs_pub_order_1"})).RowsWillBeClosed()
		data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
		if err != nil || len(pubCandidateTestIDs(t, data)) != 0 {
			t.Fatal("zero TOP empty typed dataset", data, err)
		}
	})
	t.Run("strict-projection-and-truth", func(t *testing.T) {
		plan := countPlan(t, "book_pub='12' and userid=7")
		for _, tc := range []struct {
			name    string
			columns []string
			values  []driver.Value
		}{
			{"missing-truth", []string{"id", "_bbs_pub"}, []driver.Value{int64(1), "12"}},
			{"extra-column", []string{"id", "_bbs_pub", "_bbs_predicate_0", "extra"}, []driver.Value{int64(1), "12", int64(1), int64(0)}},
			{"renamed-truth", []string{"id", "_bbs_pub", "_bbs_predicate_1"}, []driver.Value{int64(1), "12", int64(1)}},
			{"non-binary", []string{"id", "_bbs_pub", "_bbs_predicate_0"}, []driver.Value{int64(1), "12", int64(2)}},
			{"noncanonical", []string{"id", "_bbs_pub", "_bbs_predicate_0"}, []driver.Value{int64(1), "12", "01"}},
			{"invalid-pub-utf8", []string{"id", "_bbs_pub", "_bbs_predicate_0"}, []driver.Value{int64(1), string([]byte{0xff}), int64(1)}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				conn, mock := pubCandidateTestMock(t)
				pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows(tc.columns).AddRow(tc.values...)).RowsWillBeClosed()
				if _, err := queryWAPBBSPubCount(context.Background(), conn, plan); !errors.Is(err, ErrWAPBBSListStoragePending) {
					t.Fatal("unverified result admitted", err)
				}
			})
		}
	})
	t.Run("scalar-error-cause-not-short-circuited", func(t *testing.T) {
		plan := countPlan(t, "userid=7 and (book_pub='12' or id=99)")
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub", "_bbs_predicate_0", "_bbs_predicate_1"}).AddRow(1, strings.Repeat("1", 51), 0, 1)).RowsWillBeClosed()
		_, err := queryWAPBBSPubCount(context.Background(), conn, plan)
		var invocation *sql80resources.InvocationError
		if !errors.Is(err, ErrWAPBBSListStoragePending) || !errors.As(err, &invocation) || invocation.Stage != "input" {
			t.Fatal("original scalar error lost or ordinary branch hid failure", err)
		}
	})
	t.Run("query-rows-and-close-errors", func(t *testing.T) {
		plan := countPlan(t, "book_pub='12'")
		for _, stage := range []string{"query", "rows", "close"} {
			t.Run(stage, func(t *testing.T) {
				cause := fmt.Errorf("candidate %s failure", stage)
				conn, mock := pubCandidateTestMock(t)
				expect := pubCandidateTestQuery(mock, plan)
				if stage == "query" {
					expect.WillReturnError(cause)
				} else {
					rows := sqlmock.NewRows([]string{"id", "_bbs_pub"})
					if stage == "rows" {
						rows.AddRow(1, "12").RowError(0, cause)
					} else {
						rows.CloseError(cause)
					}
					expect.WillReturnRows(rows).RowsWillBeClosed()
				}
				if _, err := queryWAPBBSPubCount(context.Background(), conn, plan); !errors.Is(err, cause) {
					t.Fatal("database failure cause lost", err)
				}
			})
		}
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnError(&mysql.MySQLError{Number: 1054})
		_, err := queryWAPBBSPubCount(context.Background(), conn, plan)
		var sqlError *WAPBBSListSQLError
		if !errors.As(err, &sqlError) || sqlError.Number != 207 {
			t.Fatal("original SQL unknown-column mapping changed", err)
		}
	})
	t.Run("pinned-single-select-filtered-ties", func(t *testing.T) {
		plan, err := planWAPBBSListTopWithPub(legacy.TextFromString("select "+wapBBSListTopColumns+" from wap_bbs where book_pub='12' order by book_top desc"), bundle)
		if err != nil || plan.pub == nil || !slices.Equal(plan.pub.order, []string{"book_top"}) || strings.Contains(plan.query, "_bbs_tie_count") || !strings.HasSuffix(plan.query, "ORDER BY `book_top` DESC") {
			t.Fatal("pinned original order changed", plan, err)
		}
		columns := append(strings.Split(strings.ToLower(wapBBSListTopColumns), ","), "_bbs_pub", "_bbs_pub_order_0")
		row := func(id int64, pub string) []driver.Value {
			return []driver.Value{int64(23), id, "title", "2026-01-02 03:04:00", int64(1), int64(2), "author", pub, int64(8), int64(3), int64(0), int64(0), int64(0), int64(0), int64(0), "2026-01-03 04:05:06.003", int64(0), int64(0), int64(0), int64(0), "rule", pub, int64(8)}
		}
		for _, tc := range []struct {
			name, pub string
			pending   bool
		}{{"discarded", "13", false}, {"qualified", "12", true}} {
			t.Run(tc.name, func(t *testing.T) {
				conn, mock := pubCandidateTestMock(t)
				pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows(columns).AddRow(row(1, "12")...).AddRow(row(2, tc.pub)...)).RowsWillBeClosed()
				data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
				if tc.pending {
					if !errors.Is(err, ErrWAPBBSListStoragePending) || data != nil {
						t.Fatal("pinned complete tie accepted", data, err)
					}
				} else if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1}) {
					t.Fatal("pinned discarded tie polluted output", data, err)
				}
			})
		}
	})
	t.Run("ordinary-plan-with-bundle-remains-original", func(t *testing.T) {
		input := pubCandidateTestPage("userid=7")
		plain, err := planWAPBBSListPage(input)
		if err != nil {
			t.Fatal(err)
		}
		explicit, err := planWAPBBSListPageWithPub(input, bundle)
		if err != nil || !reflect.DeepEqual(plain, explicit) {
			t.Fatal("resource presence activated non-pub candidate", explicit, err)
		}
	})
	t.Run("clock-profile-once-then-single-data-select", func(t *testing.T) {
		plan := countPlan(t, "datediff(dd,book_date,getdate())<5 and book_pub='12'")
		if !plan.dateClock || !reflect.DeepEqual(plan.args, []any{"5", "5"}) {
			t.Fatal("date clock/parameter occurrence lost", plan)
		}
		conn, mock := pubCandidateTestMock(t)
		mock.ExpectQuery(bbsSearchDaysClockProfileSQL).WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("+08:00", "2026-11-06 01:02:03.004005", 28800)).RowsWillBeClosed()
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub", "_bbs_predicate_0"}).AddRow(1, "12", 1)).RowsWillBeClosed()
		if got, err := queryWAPBBSPubCount(context.Background(), conn, plan); err != nil || got != 1 {
			t.Fatal("clock profile repeated or business SELECT duplicated", got, err)
		}
	})
	t.Run("classname-helper-column-order", func(t *testing.T) {
		input := pubCandidateTestPage("book_pub='12'")
		input.Fields = legacy.TextFromString("id,hangbiaoshi,classname")
		input.TotalCount, input.PageSize, input.PageIndex = 1, 1, 1
		plan := pagePlan(t, input)
		conn, mock := pubCandidateTestMock(t)
		pubCandidateTestQuery(mock, plan).WillReturnRows(sqlmock.NewRows([]string{"id", "hangbiaoshi", "classname", "__title_source_classid", "__title_missing_classname", "_bbs_pub", "_bbs_pub_order_0", "_bbs_pub_order_1"}).AddRow(1, 0, "class", 23, 0, "12", 1, 0)).RowsWillBeClosed()
		data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
		if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1}) {
			t.Fatal("view helper projected after pub or leaked to dataset", data, err)
		}
		row := data.Tables.Values[0].Rows.Values[0]
		if len(row.Cells) != 3 {
			t.Fatal("candidate helper leaked into dataset", row.Cells)
		}
	})
	t.Log("new candidate query pipeline only; saved bundle/sequence expectations; no native SQL, real DB, HTTP, old scalar matrix or CPU gate")
}

func pubCandidateSupplementBundle(t *testing.T) *sql80resources.Bundle {
	t.Helper()
	path := os.Getenv("KELIN_SQL80_CANDIDATE_BUNDLE")
	if path == "" {
		t.Skip("explicit saved scalar bundle not supplied for new candidate provider/window boundaries")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("explicit absolute candidate bundle path required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := sql80resources.LoadBundle(raw, bbsPubScalarBundleSHA256)
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func pubCandidateSupplementProvider(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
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
	return &WAPBLLConnection{CommandDB: db}, mock
}

func TestNewWAPBBSPubCandidateSavedProviderBoundaries(t *testing.T) {
	bundle := pubCandidateSupplementBundle(t)
	countSource := legacy.TextFromString("select count(id) from wap_bbs where book_pub='12'")
	topSource := legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where book_pub='12' order by book_top desc")
	pageInput := pubCandidateTestPage("book_pub='12'")
	privateCalls := []struct {
		name string
		call func(context.Context, *WAPBLLConnection) error
	}{
		{"count", func(ctx context.Context, c *WAPBLLConnection) error {
			_, err := c.queryWAPBBSListCountWithPub(ctx, countSource, bundle)
			return err
		}},
		{"top", func(ctx context.Context, c *WAPBLLConnection) error {
			_, err := c.queryWAPBBSListTopWithPub(ctx, topSource, bundle)
			return err
		}},
		{"page", func(ctx context.Context, c *WAPBLLConnection) error {
			_, err := c.queryWAPBBSListPageWithPub(ctx, pageInput, bundle)
			return err
		}},
	}
	for _, tc := range privateCalls {
		t.Run(tc.name, func(t *testing.T) {
			for _, c := range []*WAPBLLConnection{nil, {}} {
				err := tc.call(context.Background(), c)
				if !errors.Is(err, ErrWAPBBSListStoragePending) || err.Error() != "original forum list storage adapter pending: saved forum DAL provider" {
					t.Fatal("provider error did not precede valid pub plan", err)
				}
			}
			c, _ := pubCandidateSupplementProvider(t)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := tc.call(ctx, c); !errors.Is(err, context.Canceled) {
				t.Fatal("Open failure replaced by pub evaluation or query failure", err)
			}
			c.CommandDB.Close()
			if err := tc.call(context.Background(), c); err == nil || err.Error() != "sql: database is closed" {
				t.Fatal("closed provider Open failure lost", err)
			}
		})
	}
	// Public entries now load the pinned embedded resource (covered by the
	// public-resource tests). Explicit private nil resources still stay Pending.
	t.Run("explicit-missing-bundle-keeps-private-entries-pending", func(t *testing.T) {
		c, _ := pubCandidateSupplementProvider(t)
		for _, tc := range []struct {
			call  func() error
			stage string
		}{
			{func() error {
				_, err := c.queryWAPBBSListCountWithPub(context.Background(), countSource, nil)
				return err
			}, "SQL80 pub sequence comparator"},
			{func() error { _, err := c.queryWAPBBSListTopWithPub(context.Background(), topSource, nil); return err }, "SQL80 pub sequence comparator"},
			{func() error { _, err := c.queryWAPBBSListPageWithPub(context.Background(), pageInput, nil); return err }, "complete forum predicate"},
		} {
			if err := tc.call(); !errors.Is(err, ErrWAPBBSListStoragePending) || err.Error() != "original forum list storage adapter pending: "+tc.stage {
				t.Fatal("explicit missing resource enabled candidate or queried before pending", err)
			}
		}
	})
	t.Run("page-parameters-follow-open", func(t *testing.T) {
		input := pageInput
		input.TotalCount, input.Fields = math.MaxInt32+1, nil
		c, _ := pubCandidateSupplementProvider(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := c.queryWAPBBSListPageWithPub(ctx, input, bundle); !errors.Is(err, context.Canceled) {
			t.Fatal("parameter coercion preceded Open", err)
		}
		_, err := c.queryWAPBBSListPageWithPub(context.Background(), input, bundle)
		var parameter *WAPBBSListParameterError
		if !errors.As(err, &parameter) || parameter.Parameter != "@TotalCount" || !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("successful Open did not reach original first parameter conversion", err)
		}
	})
	t.Run("private-candidate-count-top-page-use-one-select", func(t *testing.T) {
		c, mock := pubCandidateSupplementProvider(t)
		count, err := planWAPBBSListCountWithPub(countSource, bundle)
		if err != nil {
			t.Fatal(err)
		}
		pubCandidateTestQuery(mock, count).WillReturnRows(sqlmock.NewRows([]string{"id", "_bbs_pub"}).AddRow(1, "12")).RowsWillBeClosed()
		if got, err := c.queryWAPBBSListCountWithPub(context.Background(), countSource, bundle); err != nil || got != 1 {
			t.Fatal("private Count did not dispatch candidate", got, err)
		}
		top, err := planWAPBBSListTopWithPub(topSource, bundle)
		if err != nil {
			t.Fatal(err)
		}
		columns := append(strings.Split(strings.ToLower(wapBBSListTopColumns), ","), "_bbs_pub", "_bbs_pub_order_0")
		pubCandidateTestQuery(mock, top).WillReturnRows(sqlmock.NewRows(columns)).RowsWillBeClosed()
		data, err := c.queryWAPBBSListTopWithPub(context.Background(), topSource, bundle)
		if err != nil || len(pubCandidateTestIDs(t, data)) != 0 {
			t.Fatal("private Top did not dispatch candidate", data, err)
		}
		page, err := planWAPBBSListPageWithPub(pageInput, bundle)
		if err != nil {
			t.Fatal(err)
		}
		pubCandidateTestQuery(mock, page).WillReturnRows(sqlmock.NewRows([]string{"id", "hangbiaoshi", "_bbs_pub", "_bbs_pub_order_0", "_bbs_pub_order_1"}).AddRow(1, 0, "12", 1, 0)).RowsWillBeClosed()
		data, err = c.queryWAPBBSListPageWithPub(context.Background(), pageInput, bundle)
		if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1}) {
			t.Fatal("private Page did not dispatch candidate", data, err)
		}
	})
}

func TestNewWAPBBSPubCandidateDescendingWindow(t *testing.T) {
	bundle := pubCandidateSupplementBundle(t)
	for _, order := range []string{"id", "hangbiaoshi"} {
		t.Run(order, func(t *testing.T) {
			input := pubCandidateTestPage("book_pub='12'")
			input.OrderField, input.OrderType = legacy.TextFromString(order), 1
			plan, err := planWAPBBSListPageWithPub(input, bundle)
			if err != nil || plan.pub == nil || plan.pub.first != 4 || plan.pub.last != 1 || strings.Contains(plan.query, " LIMIT ") {
				t.Fatal("descending candidate/window plan", plan, err)
			}
			columns := []string{"id", "hangbiaoshi", "_bbs_pub", "_bbs_pub_order_0"}
			if order == "hangbiaoshi" {
				if !slices.Equal(plan.pub.order, []string{"hangbiaoshi"}) || strings.Contains(plan.query, "_bbs_pub_order_1") || !strings.HasSuffix(plan.query, "ORDER BY `hangbiaoshi` DESC") {
					t.Fatal("single hangbiaoshi order gained id/duplicate key", plan)
				}
			} else {
				columns = append(columns, "_bbs_pub_order_1")
				if !slices.Equal(plan.pub.order, []string{"id", "hangbiaoshi"}) || !strings.HasSuffix(plan.query, "ORDER BY `id` DESC,`hangbiaoshi` ASC") {
					t.Fatal("secondary order direction reversed", plan)
				}
			}
			rows := sqlmock.NewRows(columns)
			for id := int64(9); id >= 1; id-- {
				pub := "12"
				if id%2 == 0 {
					pub = "13"
				}
				if order == "hangbiaoshi" {
					rows.AddRow(id, id, pub, id)
				} else {
					rows.AddRow(id, 0, pub, id, 0)
				}
			}
			conn, mock := pubCandidateTestMock(t)
			pubCandidateTestQuery(mock, plan).WillReturnRows(rows).RowsWillBeClosed()
			data, err := queryWAPBBSPubDataset(context.Background(), conn, plan)
			if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{3}) {
				t.Fatal("descending filter/first/reverse/restore window differs", data, err)
			}
		})
	}
}
