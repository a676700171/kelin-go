package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func bbsPageClassnameQueryInput20261108(where string) WAPBBSPageQuery {
	return WAPBBSPageQuery{
		Fields:     legacy.TextFromString("id,hangbiaoshi,classname,ischeck,book_click"),
		OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(where),
		TotalCount: 4, PageSize: 2, PageIndex: 2,
	}
}

func bbsPageClassnameQueryCell20261108(id int64) map[string]driver.Value {
	return map[string]driver.Value{
		"id": id, "hangbiaoshi": id, "classname": "safe", "ischeck": int64(0), "book_click": id,
		"__title_source_classid": int64(1), "__title_missing_classname": int64(0),
		"_bbs_tie_count": int64(1), "_bbs_pub": "12",
	}
}

func bbsPageClassnameQueryFixture20261108() []map[string]driver.Value {
	return []map[string]driver.Value{
		bbsPageClassnameQueryCell20261108(101), bbsPageClassnameQueryCell20261108(102),
		bbsPageClassnameQueryCell20261108(103), bbsPageClassnameQueryCell20261108(104),
	}
}

func bbsPageClassnameQueryPlan20261108(t *testing.T, input WAPBBSPageQuery) wapBBSListPlan {
	t.Helper()
	plan, err := planWAPBBSListPage(input)
	if err != nil || plan.pub != nil || plan.classPage == nil ||
		strings.Count(plan.query, "LIMIT ?") != 1 || strings.Count(plan.query, "ORDER BY") != 1 ||
		strings.Contains(plan.query, "OFFSET") || !strings.Contains(plan.query, "COUNT(*) OVER (PARTITION BY") {
		t.Fatal("ordinary classname page must fetch one ordered inner window with complete tie census", plan, err)
	}
	return plan
}

func bbsPageClassnameQueryValues20261108(t *testing.T, plan wapBBSListPlan, names []string, rows []map[string]driver.Value) [][]driver.Value {
	t.Helper()
	values := make([][]driver.Value, len(rows))
	for i, cells := range rows {
		values[i] = make([]driver.Value, len(names))
		for j, name := range names {
			key := name
			if plan.pub != nil && strings.HasPrefix(name, "_bbs_pub_order_") {
				found := false
				for n, order := range plan.pub.order {
					if name == "_bbs_pub_order_"+strconv.Itoa(n) {
						key, found = order, true
						break
					}
				}
				if !found {
					t.Fatal("unexpected pub order helper", name)
				}
			}
			value, ok := cells[key]
			if !ok {
				t.Fatal("controlled row lacks explicit column value", key)
			}
			values[i][j] = value
		}
	}
	return values
}

func bbsPageClassnameQueryTransport20261108(t *testing.T, x, foreign *publicResourceConnector) {
	t.Helper()
	if !slices.Equal(x.events, []string{"saved Open", "actual SELECT"}) || len(foreign.events) != 0 || x.closedRows != 1 {
		t.Fatal("public page must use saved CommandDB, one SELECT and row closure", x.events, foreign.events, x.closedRows)
	}
}

func bbsPageClassnameQueryIDs20261108(t *testing.T, data *auth.WAPCounterDataset, want []int64, columns int) {
	t.Helper()
	if !slices.Equal(pubCandidateTestIDs(t, data), want) {
		t.Fatal("original forward final-page IDs differ", data, want)
	}
	for _, row := range data.Tables.Values[0].Rows.Values {
		if len(row.Cells) != columns {
			t.Fatal("internal class/tie/pub helpers leaked to original DataSet", row.Cells)
		}
	}
}

// Controlled transport proves the actual public planner/query/mapper path,
// not MySQL sorting or SQL semantics. Those require the separate live oracle.
func TestBBSPageClassnamePublicQueryNativeScope20261108(t *testing.T) {
	for _, scenario := range []string{"A", "C"} {
		for _, name := range []string{"", "present"} {
			t.Run(scenario+"/matched-"+name, func(t *testing.T) {
				input := bbsPageClassnameQueryInput20261108("userid=7")
				plan := bbsPageClassnameQueryPlan20261108(t, input)
				if !reflect.DeepEqual(plan.args, []any{"7", int32(4)}) || plan.classPage.first != 4 || plan.classPage.last != 2 {
					t.Fatal("inner LIMIT/caller windows changed", plan)
				}
				connection, x, foreign := publicResourceConnection(t, plan, false)
				rows := bbsPageClassnameQueryFixture20261108()
				bad := 1
				if scenario == "C" {
					bad = 2
				}
				rows[bad]["__title_source_classid"] = int64(10000000000000000)
				rows[bad]["classname"] = name
				x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
				data, err := connection.QueryWAPBBSListPage(context.Background(), input)
				var native *WAPBBSListSQLError
				if !errors.As(err, &native) || native.Number != 8115 || data != nil || x.delivered != bad+1 {
					t.Fatal("matched inner overflow must fail before returning final rows", data, x.delivered, err)
				}
				bbsPageClassnameQueryTransport20261108(t, x, foreign)
			})
		}
	}
	t.Run("NULL-class-ID", func(t *testing.T) {
		input := bbsPageClassnameQueryInput20261108("userid=7")
		plan := bbsPageClassnameQueryPlan20261108(t, input)
		connection, x, foreign := publicResourceConnection(t, plan, false)
		rows := bbsPageClassnameQueryFixture20261108()
		for _, row := range rows {
			row["__title_source_classid"], row["classname"] = nil, nil
			row["__title_missing_classname"] = int64(1)
		}
		x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
		data, err := connection.QueryWAPBBSListPage(context.Background(), input)
		if err != nil || x.delivered != 4 {
			t.Fatal("NULL CAST must remain NULL without error", data, err)
		}
		bbsPageClassnameQueryIDs20261108(t, data, []int64{103, 104}, len(plan.columns))
		for _, row := range data.Tables.Values[0].Rows.Values {
			if _, ok := row.Cells["classname"].(*auth.WAPCountDBNull); !ok {
				t.Fatal("NULL classname boxing changed", row.Cells["classname"])
			}
		}
		bbsPageClassnameQueryTransport20261108(t, x, foreign)
	})
}

func TestBBSPageClassnamePublicQueryFinalOnlyMapping20261108(t *testing.T) {
	for _, tc := range []struct {
		name, column string
		index        int
		value        driver.Value
		pending      bool
	}{
		{"discarded-invalid-mapper", "ischeck", 1, "not-an-int", false},
		{"discarded-complete-tie", "_bbs_tie_count", 1, int64(2), false},
		{"discarded-invalid-classname-mapper", "classname", 1, "\xff", false},
		{"selected-invalid-mapper", "ischeck", 2, "not-an-int", true},
		{"selected-complete-tie", "_bbs_tie_count", 2, int64(2), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bbsPageClassnameQueryInput20261108("userid=7")
			plan := bbsPageClassnameQueryPlan20261108(t, input)
			connection, x, foreign := publicResourceConnection(t, plan, false)
			rows := bbsPageClassnameQueryFixture20261108()
			rows[tc.index][tc.column] = tc.value
			x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
			data, err := connection.QueryWAPBBSListPage(context.Background(), input)
			if x.delivered != 4 {
				t.Fatal("inner rows must be consumed before final-only mapping", x.delivered)
			}
			if tc.pending {
				if !errors.Is(err, ErrWAPBBSListStoragePending) || data != nil {
					t.Fatal("selected mapper/tie admission must stay closed", data, err)
				}
			} else {
				if err != nil {
					t.Fatal("discarded row must not run final mapper/tie guard", err)
				}
				bbsPageClassnameQueryIDs20261108(t, data, []int64{103, 104}, len(plan.columns))
			}
			bbsPageClassnameQueryTransport20261108(t, x, foreign)
		})
	}
}

func TestBBSPageClassnamePublicQueryZeroTOP20261108(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, size, index int64
	}{
		{"inner-zero", 0, 2, 0}, {"middle-zero", 2, 2, 2}, {"both-zero", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bbsPageClassnameQueryInput20261108("userid=7")
			input.TotalCount, input.PageSize, input.PageIndex = tc.total, tc.size, tc.index
			plan := bbsPageClassnameQueryPlan20261108(t, input)
			if !reflect.DeepEqual(plan.args, []any{"7", int32(0)}) {
				t.Fatal("either TOP0 must bind the inner LIMIT as zero", plan.args)
			}
			connection, x, foreign := publicResourceConnection(t, plan, false)
			data, err := connection.QueryWAPBBSListPage(context.Background(), input)
			if err != nil || x.delivered != 0 {
				t.Fatal("TOP0 must return typed empty data after SELECT", data, err)
			}
			bbsPageClassnameQueryIDs20261108(t, data, nil, len(plan.columns))
			bbsPageClassnameQueryTransport20261108(t, x, foreign)
		})
	}
}

func TestBBSPageClassnamePublicQueryNoProjection20261108(t *testing.T) {
	input := bbsPageClassnameQueryInput20261108("userid=7")
	input.Fields = legacy.TextFromString("id,hangbiaoshi,ischeck")
	plan, err := planWAPBBSListPage(input)
	if err != nil || plan.classPage != nil || plan.pub != nil || strings.Count(plan.query, "LIMIT ?") != 2 ||
		strings.Count(plan.query, "ORDER BY") != 3 || strings.Contains(plan.query, "OFFSET") ||
		!reflect.DeepEqual(plan.args, []any{"7", int32(4), int32(2)}) {
		t.Fatal("unprojected classname must retain the original nested SQL plan", plan, err)
	}
	connection, x, foreign := publicResourceConnection(t, plan, false)
	rows := bbsPageClassnameQueryFixture20261108()[2:]
	for _, row := range rows {
		row["__title_source_classid"] = int64(10000000000000000)
	}
	x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
	data, err := connection.QueryWAPBBSListPage(context.Background(), input)
	if err != nil || x.delivered != 2 || slices.Contains(x.columns, "__title_source_classid") {
		t.Fatal("unprojected class must not introduce CAST or hidden columns", data, err)
	}
	bbsPageClassnameQueryIDs20261108(t, data, []int64{103, 104}, len(plan.columns))
	bbsPageClassnameQueryTransport20261108(t, x, foreign)
}

func TestBBSPageClassnamePublicQueryFailureOrder20261108(t *testing.T) {
	t.Run("saved-Open-before-parameter-conversion", func(t *testing.T) {
		input := bbsPageClassnameQueryInput20261108("userid=7")
		plan := bbsPageClassnameQueryPlan20261108(t, input)
		connection, x, foreign := publicResourceConnection(t, plan, false)
		cause := errors.New("controlled saved Open failed")
		x.openErr = cause
		input.TotalCount = 2147483648
		data, err := connection.QueryWAPBBSListPage(context.Background(), input)
		if !errors.Is(err, cause) || data != nil || !slices.Equal(x.events, []string{"saved Open"}) ||
			len(foreign.events) != 0 || x.closedRows != 0 {
			t.Fatal("page translation must not precede original saved Open", data, x.events, err)
		}
	})
	t.Run("SELECT-error-mapping", func(t *testing.T) {
		input := bbsPageClassnameQueryInput20261108("userid=7")
		plan := bbsPageClassnameQueryPlan20261108(t, input)
		connection, x, foreign := publicResourceConnection(t, plan, false)
		x.queryErr = &mysql.MySQLError{Number: 1054}
		data, err := connection.QueryWAPBBSListPage(context.Background(), input)
		var native *WAPBBSListSQLError
		if !errors.As(err, &native) || native.Number != 207 || data != nil ||
			!slices.Equal(x.events, []string{"saved Open", "actual SELECT"}) || len(foreign.events) != 0 || x.closedRows != 0 {
			t.Fatal("original SQL unknown-column mapping changed", data, x.events, err)
		}
	})
}

func bbsPageClassnamePubPlan20261108(t *testing.T, input WAPBBSPageQuery, bundle *sql80resources.Bundle) wapBBSListPlan {
	t.Helper()
	embedded, err := sql80resources.OriginalBundle()
	if err != nil || embedded.Digest() != bundle.Digest() {
		t.Fatal("explicit saved preflight and public embedded scalar digests differ", err)
	}
	plan, err := planWAPBBSListPageWithPub(input, bundle)
	if err != nil || plan.pub == nil || plan.classPage != nil || !plan.pub.page ||
		strings.Contains(plan.query, "LIMIT") || strings.Contains(plan.query, "OFFSET") {
		t.Fatal("pub must retain complete candidate predicate evaluation before windowing", plan, err)
	}
	return plan
}

func TestBBSPageClassnamePublicPubQueryScope20261108(t *testing.T) {
	bundle := pubCandidateSupplementBundle(t)
	for _, tc := range []struct {
		name         string
		badIndex     int
		badPub       string
		want         []int64
		overflow     bool
		noProjection bool
	}{
		{"predicate-excludes-bad-inner-row", 1, "13", []int64{103, 104}, false, false},
		{"bad-ID-outside-first", 4, "12", []int64{103, 104}, false, false},
		{"bad-inner-ID-discarded-by-last", 1, "12", nil, true, false},
		{"no-classname-projection", 1, "12", []int64{103, 104}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bbsPageClassnameQueryInput20261108("book_pub='12'")
			if tc.noProjection {
				input.Fields = legacy.TextFromString("id,hangbiaoshi,ischeck,book_click")
			}
			plan := bbsPageClassnamePubPlan20261108(t, input, bundle)
			connection, x, foreign := publicResourceConnection(t, plan, false)
			rows := bbsPageClassnameQueryFixture20261108()
			if tc.badIndex == 4 {
				rows = append(rows, bbsPageClassnameQueryCell20261108(105))
			}
			rows[tc.badIndex]["__title_source_classid"] = int64(10000000000000000)
			rows[tc.badIndex]["classname"] = ""
			rows[tc.badIndex]["_bbs_pub"] = tc.badPub
			x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
			// The explicit saved bundle is a preflight pin; the actual public
			// entry loads the same embedded digest, not a test-only query fallback.
			data, err := connection.QueryWAPBBSListPage(context.Background(), input)
			if x.delivered != len(rows) {
				t.Fatal("complete pub truth must precede CAST/window selection", x.delivered)
			}
			if tc.overflow {
				var native *WAPBBSListSQLError
				if !errors.As(err, &native) || native.Number != 8115 || data != nil {
					t.Fatal("pub-selected inner bad ID must fail before reverse TOP", data, err)
				}
			} else {
				if err != nil {
					t.Fatal("pub predicate/first exclusions must not evaluate bad IDs", err)
				}
				bbsPageClassnameQueryIDs20261108(t, data, tc.want, len(plan.columns))
			}
			bbsPageClassnameQueryTransport20261108(t, x, foreign)
		})
	}
}

func TestBBSPageClassnamePublicPubCompleteTruth20261108(t *testing.T) {
	bundle := pubCandidateSupplementBundle(t)
	input := bbsPageClassnameQueryInput20261108("book_pub='12'")
	plan := bbsPageClassnamePubPlan20261108(t, input, bundle)
	connection, x, foreign := publicResourceConnection(t, plan, false)
	rows := append(bbsPageClassnameQueryFixture20261108(), bbsPageClassnameQueryCell20261108(105))
	rows[4]["_bbs_pub"] = strings.Repeat("1", 51)
	x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
	data, err := connection.QueryWAPBBSListPage(context.Background(), input)
	var invocation *sql80resources.InvocationError
	if !errors.Is(err, ErrWAPBBSListStoragePending) || !errors.As(err, &invocation) || invocation.Stage != "input" ||
		data != nil || x.delivered != 5 {
		t.Fatal("first window must not hide later scalar input errors", data, x.delivered, err)
	}
	bbsPageClassnameQueryTransport20261108(t, x, foreign)
}

func TestBBSPageClassnamePublicPubCompleteTieCensus20261108(t *testing.T) {
	bundle := pubCandidateSupplementBundle(t)
	for _, pub := range []string{"12", "13"} {
		t.Run("outside-first-pub-"+pub, func(t *testing.T) {
			input := bbsPageClassnameQueryInput20261108("book_pub='12'")
			input.OrderField = legacy.TextFromString("book_click")
			input.TotalCount, input.PageIndex = 3, 1
			plan := bbsPageClassnamePubPlan20261108(t, input, bundle)
			connection, x, foreign := publicResourceConnection(t, plan, false)
			rows := bbsPageClassnameQueryFixture20261108()[:3]
			for _, row := range rows {
				row["hangbiaoshi"] = int64(0)
			}
			rows[0]["book_click"] = int64(1)
			rows[1]["book_click"], rows[2]["book_click"] = int64(2), int64(2)
			rows[2]["_bbs_pub"] = pub
			x.values = bbsPageClassnameQueryValues20261108(t, plan, x.columns, rows)
			data, err := connection.QueryWAPBBSListPage(context.Background(), input)
			if x.delivered != 3 {
				t.Fatal("complete accepted tie census must include outside-first candidates", x.delivered)
			}
			if pub == "12" {
				if !errors.Is(err, ErrWAPBBSListStoragePending) || data != nil {
					t.Fatal("outside-first accepted tie must protect final selected row", data, err)
				}
			} else {
				if err != nil {
					t.Fatal("predicate-rejected tie must not pollute final selected row", err)
				}
				bbsPageClassnameQueryIDs20261108(t, data, []int64{101, 102}, len(plan.columns))
			}
			bbsPageClassnameQueryTransport20261108(t, x, foreign)
		})
	}
}
