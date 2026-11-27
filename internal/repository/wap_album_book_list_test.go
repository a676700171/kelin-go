package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const publicAlbumTestWhere = "ischeck=0 and ishidden=0 and userid=1000"
const publicAlbumTestClause = " WHERE `ischeck`=CAST(? AS DECIMAL(38,0)) AND `ishidden`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
const publicAlbumTestChild = " AND `book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))"
const publicAlbumTestClock = "TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s'))"
const publicAlbumTestClockQuery = "SELECT @@session.time_zone,UTC_TIMESTAMP(6),TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(6),CURRENT_TIMESTAMP(6))"

var publicAlbumTestColumns = []string{"userid", "book_classid", "classname", "id", "book_title", "book_author", "book_img", "book_file", "ischeck", "ishidden", "book_click", "book_date", "smalltype"}

type publicAlbumScanPoison struct{}

type publicAlbumTestConverter struct{}

func (publicAlbumTestConverter) ConvertValue(value any) (driver.Value, error) {
	if _, ok := value.(publicAlbumScanPoison); ok {
		return value, nil
	}
	return driver.DefaultParameterConverter.ConvertValue(value)
}

type publicAlbumStorageCase struct {
	name, where, clause, order, patternColumn string
	args                                      []any
	clock                                     bool
}

func publicAlbumStorageCases(reference bool) []publicAlbumStorageCase {
	base := []any{"0", "0", "1000"}
	child := "ischeck=0 and ishidden=0 and  userid=1000 and   book_classid in (select classid from [class] where childid=42 union select "
	if reference {
		child += "42) "
	} else {
		child += "'42') "
	}
	childArgs := []any{"0", "0", "1000", "42", "42"}
	return []publicAlbumStorageCase{
		{"class-all", publicAlbumTestWhere, publicAlbumTestClause, "id", "", base, false},
		{"class", publicAlbumTestWhere + " and book_classid=42", publicAlbumTestClause + " AND `book_classid`=CAST(? AS DECIMAL(38,0))", "id", "", []any{"0", "0", "1000", "42"}, false},
		{"new", child, publicAlbumTestClause + publicAlbumTestChild, "id", "", childArgs, false},
		{"hot", child, publicAlbumTestClause + publicAlbumTestChild, "book_click", "", childArgs, false},
		{"search-title", child + " and book_title like '%photo%' ", publicAlbumTestClause + publicAlbumTestChild, "id", "book_title", childArgs, false},
		{"search-author", child + " and book_author like '%author%' ", publicAlbumTestClause + publicAlbumTestChild, "id", "book_author", childArgs, false},
		{"search-days", child + " and  (DATEDIFF(dd, book_date, GETDATE()) < 1) ", publicAlbumTestClause + publicAlbumTestChild + " AND (DATEDIFF(" + publicAlbumTestClock + ",`book_date`) < CAST(? AS DECIMAL(38,0)))", "id", "", []any{"0", "0", "1000", "42", "42", "1"}, true},
	}
}

func publicAlbumTestQuery(reference bool, where, order string) auth.WAPMyAlbumQuery {
	return auth.WAPMyAlbumQuery{ReferenceTemplate: reference, PageSize: 10, PageIndex: 2, TotalCount: 12, OrderType: 1, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString(order), Where: legacy.TextFromString(where)}
}

func publicAlbumTestPageSQL(clause, order string, pattern bool) string {
	forward := "`" + order + "` DESC,`HangBiaoShi` ASC"
	if pattern {
		return "SELECT * FROM `wap_album_view`" + clause + " ORDER BY " + forward
	}
	return "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap_album_view`" + clause + " ORDER BY " + forward + " LIMIT ?) AS album_first ORDER BY `" + order + "` ASC,`HangBiaoShi` DESC LIMIT ?) AS album_last ORDER BY " + forward
}

func publicAlbumTestArgs(values []any) []driver.Value {
	args := make([]driver.Value, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}

func newPublicAlbumTestDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	matcher := sqlmock.QueryMatcherFunc(func(expected, actual string) error {
		if expected != actual {
			return fmt.Errorf("public album SQL: want %q, got %q", expected, actual)
		}
		return nil
	})
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher), sqlmock.ValueConverterOption(publicAlbumTestConverter{}))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return db, mock
}

func newPublicAlbumTestBLL(t *testing.T, db *sql.DB, reference bool) *WAPAlbumBookListBLL {
	t.Helper()
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	b, err := runtime.NewAlbumBookListBLL(legacy.TextFromString("saved-instance"), reference)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func publicAlbumTestRowValues(row referenceUserInfoRow, columns []string) []driver.Value {
	values := make([]driver.Value, len(columns))
	for i, name := range columns {
		if cell := row[name]; cell.Valid {
			values[i] = cell.String
		}
	}
	return values
}

func publicAlbumTestClockExpectation(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(publicAlbumTestClockQuery).WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("+08:00", "2026-11-10 00:00:00.123456", 28800)).RowsWillBeClosed()
}

func TestWAPAlbumBookListStorageFourActionPlans(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, tc := range publicAlbumStorageCases(reference) {
			t.Run(fmt.Sprintf("%t/%s", reference, tc.name), func(t *testing.T) {
				predicate, err := compilePublicAlbumPredicate(legacy.TextFromString(tc.where))
				if err != nil || predicate.clause != tc.clause || !reflect.DeepEqual(predicate.args, tc.args) || predicate.dateClock != tc.clock {
					t.Fatal("public/child predicate changed", predicate, tc, err)
				}
				if tc.patternColumn == "" && len(predicate.patterns) != 0 || tc.patternColumn != "" && (len(predicate.patterns) != 1 || predicate.patterns[0].column != tc.patternColumn) {
					t.Fatal("search selector changed", predicate)
				}
				q := publicAlbumTestQuery(reference, tc.where, tc.order)
				plan, err := planPublicAlbumList(q)
				args := slices.Clone(tc.args)
				if tc.patternColumn == "" {
					args = append(args, int32(20), int32(2))
				}
				if err != nil || plan.query != publicAlbumTestPageSQL(tc.clause, tc.order, tc.patternColumn != "") || !reflect.DeepEqual(plan.args, args) || plan.first != 20 || plan.last != 2 {
					t.Fatal("public view/window/two-key order changed", plan, err)
				}
				if strings.Contains(plan.query, "OFFSET") || strings.Contains(plan.query, "makerid") || strings.Contains(plan.query, "smalltype") || tc.order == "book_click" && strings.Contains(plan.query, "`id`") {
					t.Fatal("personal filter, OFFSET, or hot id tie-break was introduced", plan.query)
				}
			})
		}
	}
}

func TestWAPAlbumBookListStorageCountAndListAllActions(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, tc := range publicAlbumStorageCases(reference) {
			t.Run(fmt.Sprintf("%t/%s", reference, tc.name), func(t *testing.T) {
				db, mock := newPublicAlbumTestDB(t)
				b := newPublicAlbumTestBLL(t, db, reference)
				if tc.clock {
					publicAlbumTestClockExpectation(mock)
				}
				countSQL := "SELECT COUNT(*) FROM `wap_album`" + tc.clause
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
				if tc.patternColumn != "" {
					countSQL = "SELECT `" + tc.patternColumn + "` FROM `wap_album`" + tc.clause
					match := "PHOTO"
					if tc.patternColumn == "book_author" {
						match = "AUTHOR"
					}
					countRows = sqlmock.NewRows([]string{tc.patternColumn}).AddRow(match).AddRow(nil).AddRow("unrelated").AddRow(match)
				}
				mock.ExpectQuery(countSQL).WithArgs(publicAlbumTestArgs(tc.args)...).WillReturnRows(countRows).RowsWillBeClosed()
				if count, err := b.Count(context.Background(), legacy.TextFromString(tc.where)); err != nil || count != 2 {
					t.Fatal("Count must use the base table and original search truth", count, err)
				}
				if tc.clock {
					publicAlbumTestClockExpectation(mock)
				}
				q := publicAlbumTestQuery(reference, tc.where, tc.order)
				q.PageSize, q.PageIndex, q.TotalCount = 1, 2, 2
				rows := sqlmock.NewRows(publicAlbumTestColumns)
				if tc.patternColumn != "" {
					discarded := myAlbumRow()
					discarded["book_date"] = sql.NullString{String: "not mapped on previous page", Valid: true}
					rows.AddRow(publicAlbumTestRowValues(discarded, publicAlbumTestColumns)...)
				}
				last := myAlbumRow()
				last["id"] = sql.NullString{String: "7", Valid: true}
				rows.AddRow(publicAlbumTestRowValues(last, publicAlbumTestColumns)...)
				args := slices.Clone(tc.args)
				if tc.patternColumn == "" {
					args = append(args, int32(2), int32(1))
				}
				mock.ExpectQuery(publicAlbumTestPageSQL(tc.clause, tc.order, tc.patternColumn != "")).WithArgs(publicAlbumTestArgs(args)...).WillReturnRows(rows).RowsWillBeClosed()
				got, err := b.List(context.Background(), q)
				if err != nil || len(got) != 1 || got[0].ID != 7 || got[0].Content != nil || (got[0].File.String() == "file.zip") != reference {
					t.Fatal("List must use the full view mapper after both TOP windows", got, err)
				}
			})
		}
	}
}

func TestWAPAlbumBookListStoragePredicateBoundaries(t *testing.T) {
	for _, source := range []legacy.Text{
		nil, legacy.TextFromString(""), legacy.TextFromString("userid=1000 and makerid=42"),
		legacy.TextFromString("smalltype=20"), legacy.TextFromString("book_content like '%x%'"),
		legacy.TextFromString("userid=1 OR 1=1"), legacy.TextFromString("userid=1;DELETE FROM wap_album"),
		legacy.TextFromString("book_title like N'%x%'"), legacy.TextFromString("book_author like '%a'broken%'"),
		legacy.TextFromString("book_classid in (select classid from [class] where childid=42 and siteid=1000 union select 42)"),
		legacy.TextFromString("book_classid in (select classid from [class] where childid=42 union all select 42)"),
		legacy.TextFromString("book_classid in (select classid from [class] where childid=42)"),
		legacy.TextFromString("book_classid in (select classid from [class] where childid=42 union select '42x')"),
		legacy.TextFromString("(DATEDIFF(hh,book_date,GETDATE()) < 1)"),
		legacy.TextFromString("(DATEDIFF(dd,GETDATE(),book_date) < 1)"),
		legacy.TextFromString("(DATEDIFF(dd,book_date,GETDATE()) <= 1)"),
	} {
		if _, err := compilePublicAlbumPredicate(source); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
			t.Fatal("unsupported public predicate was widened", source, err)
		}
	}
	for _, own := range []string{"' +00042 '", "+00042"} {
		p, err := compilePublicAlbumPredicate(legacy.TextFromString("book_classid in (select classid from [class] where childid=+00042 union select " + own + ")"))
		if err != nil || p.clause != " WHERE"+publicAlbumTestChild[4:] || !reflect.DeepEqual(p.args, []any{"42", "42"}) {
			t.Fatal("F quoted and S numeric UNION must use bigint comparison", p, err)
		}
	}
}

func TestWAPAlbumBookListStorageCP936AndProcedureWidth(t *testing.T) {
	p, err := compilePublicAlbumPredicate(legacy.TextFromString("book_author like '%\u00e9\U0001f600%'"))
	if err != nil || len(p.patterns) != 1 || !slices.Equal(p.patterns[0].pattern.Units, []uint16{'%', 0x00e9, '?', '?', '%'}) {
		t.Fatal("non-N literal CP936 conversion must be per UTF16 unit", p, err)
	}
	long := "book_title like '" + strings.Repeat("x", 1001) + "'"
	p, err = compilePublicAlbumPredicate(legacy.TextFromString(long))
	if err != nil || len(p.patterns) != 1 || len(p.patterns[0].pattern.Units) != 1001 {
		t.Fatal("Count must retain the full command condition", p, err)
	}
	q := publicAlbumTestQuery(true, long, "id")
	if _, err := planPublicAlbumList(q); err == nil {
		t.Fatal("List failed to truncate the varchar(1000) receiver before parsing")
	}
	db, mock := newPublicAlbumTestDB(t)
	b := newPublicAlbumTestBLL(t, db, true)
	mock.ExpectQuery("SELECT `book_title` FROM `wap_album`").WillReturnRows(sqlmock.NewRows([]string{"book_title"})).RowsWillBeClosed()
	if n, err := b.Count(context.Background(), legacy.TextFromString(long)); n != 0 || err != nil {
		t.Fatal("Count unexpectedly inherited the procedure width", n, err)
	}
	if got, err := b.List(context.Background(), q); got != nil || err == nil {
		t.Fatal("truncated List condition reached the database", got, err)
	}
	// The two quotes/prefix use 18 bytes; 491 CP936 characters use 982.
	atLimit := "book_title like '" + strings.Repeat("\u4e2d", 491) + "'"
	q.Where = legacy.TextFromString(atLimit)
	plan, err := planPublicAlbumList(q)
	if err != nil || len(plan.predicate.patterns) != 1 || len(plan.predicate.patterns[0].pattern.Units) != 491 {
		t.Fatal("1000-byte CP936 condition was treated as 1000 characters", plan, err)
	}
	q.Where = legacy.TextFromString(strings.TrimSuffix(atLimit, "'") + "\u4e2d'")
	truncated, err := favoritesProcedureWhere(q.Where)
	if err != nil || truncated.String() != strings.TrimSuffix(atLimit, "'") {
		t.Fatal("split CP936 character was emitted instead of the 999-byte prefix", truncated, err)
	}
	if _, err := planPublicAlbumList(q); err == nil {
		t.Fatal("truncated unterminated LIKE literal was accepted")
	}
	complete := publicAlbumTestWhere
	q.Where = legacy.TextFromString(complete + strings.Repeat(" ", 1000-len(complete)) + "@")
	if _, err := compilePublicAlbumPredicate(q.Where); err == nil {
		t.Fatal("Count discarded an invalid token after byte 1000")
	}
	if p, err := planPublicAlbumList(q); err != nil || p.predicate.clause != publicAlbumTestClause {
		t.Fatal("List lexed bytes beyond its original procedure receiver", p, err)
	}
}

func TestWAPAlbumBookListStorageWindowArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name              string
		total, size, page int64
		first, last       int32
		sqlNumber         int
	}{
		{"last-page", 12, 10, 2, 20, 2, 0},
		{"stale-large-total", 1000000, 10, 1000, 10000, 10, 0},
		{"zero-first", 100, 10, 0, 0, 10, 0},
		{"zero-last", 10, 10, 2, 20, 0, 0},
		{"negative-last", 0, 10, 2, 0, 0, 102},
		{"negative-first", 100, -1, 1, 0, 0, 102},
		{"product-overflow", 100, math.MaxInt32, 2, 0, 0, 8115},
		{"delta-overflow", math.MinInt32, 0, 1, 0, 0, 8115},
	} {
		for _, pattern := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", tc.name, pattern), func(t *testing.T) {
				where := publicAlbumTestWhere
				if pattern {
					where += " and book_title like '%x%'"
				}
				q := publicAlbumTestQuery(true, where, "book_click")
				q.TotalCount, q.PageSize, q.PageIndex = tc.total, tc.size, tc.page
				p, err := planPublicAlbumList(q)
				if tc.sqlNumber != 0 {
					var sqlErr *WAPBBSListSQLError
					if !errors.As(err, &sqlErr) || sqlErr.Number != tc.sqlNumber {
						t.Fatal("original TOP/arithmetic error changed", p, err)
					}
					return
				}
				wantSQL := publicAlbumTestPageSQL(publicAlbumTestClause, "book_click", pattern)
				if pattern && (tc.first == 0 || tc.last == 0) {
					wantSQL += " LIMIT 0"
				}
				if err != nil || p.first != tc.first || p.last != tc.last || p.query != wantSQL {
					t.Fatal("window repaired total, added OFFSET, or changed hot ordering", p, err)
				}
			})
		}
	}
	for _, field := range []string{"total", "size", "page"} {
		for _, n := range []int64{math.MinInt32 - 1, math.MaxInt32 + 1} {
			q := publicAlbumTestQuery(true, "malformed", "id")
			switch field {
			case "total":
				q.TotalCount = n
			case "size":
				q.PageSize = n
			case "page":
				q.PageIndex = n
			}
			if _, err := planPublicAlbumList(q); !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("Int64-to-Int32 binding must precede predicate parsing", field, err)
			}
		}
	}
	for _, field := range []string{"fields", "order", "direction"} {
		q := publicAlbumTestQuery(true, publicAlbumTestWhere, "id")
		switch field {
		case "fields":
			q.Fields = legacy.TextFromString("id")
		case "order":
			q.OrderField = legacy.TextFromString("id,book_click")
		case "direction":
			q.OrderType = 0
		}
		if _, err := planPublicAlbumList(q); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
			t.Fatal("unimplemented stored-procedure arguments accepted", field, err)
		}
	}
}

func TestWAPAlbumBookListStorageFilteredPrefixTailAndStaleTotal(t *testing.T) {
	for _, tc := range []struct {
		name        string
		total, page int64
		count       int
		want        []string
	}{
		{"underreported", 12, 2, 25, []string{"7", "6"}},
		{"overreported", 100, 3, 12, []string{"10", "9", "8", "7", "6", "5", "4", "3", "2", "1"}},
		{"large-total-one-row", 1000000, 1000, 1, []string{"1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := publicAlbumTestQuery(true, "book_title like '%hit%'", "id")
			q.TotalCount, q.PageIndex = tc.total, tc.page
			p, err := planPublicAlbumList(q)
			if err != nil {
				t.Fatal(err)
			}
			var rows []referenceUserInfoRow
			for i := tc.count; i > 0; i-- {
				rows = append(rows, referenceUserInfoRow{"id": {String: strconv.Itoa(i), Valid: true}, "book_title": {String: "hit", Valid: true}})
			}
			got, err := filterPublicAlbumPage(context.Background(), rows, p, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				return sql80resources.SQLTrue, nil
			})
			var ids []string
			for _, row := range got {
				ids = append(ids, row["id"].String)
			}
			if err != nil || !slices.Equal(ids, tc.want) {
				t.Fatal("stale total became ordinary OFFSET", ids, err)
			}
		})
	}
	p := publicAlbumListPlan{first: 3, last: 2, predicate: publicAlbumPredicate{patterns: []publicAlbumLike{{column: "book_author"}}}}
	var rows []referenceUserInfoRow
	for i, author := range []string{"miss", "hit", "miss", "hit", "hit", "poison"} {
		rows = append(rows, referenceUserInfoRow{"id": {String: strconv.Itoa(i), Valid: true}, "book_author": {String: author, Valid: true}})
	}
	calls := 0
	got, err := filterPublicAlbumPage(context.Background(), rows, p, func(subject, _ sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		switch legacy.Text(subject.Units).String() {
		case "hit":
			return sql80resources.SQLTrue, nil
		case "poison":
			t.Fatal("matcher continued past first TOP")
		}
		return sql80resources.SQLFalse, nil
	})
	if err != nil || calls != 5 || len(got) != 2 || got[0]["id"].String != "3" || got[1]["id"].String != "4" {
		t.Fatal("LIKE must run before both TOP windows without reordering", got, calls, err)
	}
}

func TestWAPAlbumBookListStorageAuthorWidthAndSQLTruth(t *testing.T) {
	for _, tc := range []struct {
		column, value  string
		valid, pending bool
	}{
		{"book_author", strings.Repeat("x", 50), true, false},
		{"book_author", strings.Repeat("x", 51), true, true},
		{"book_author", strings.Repeat("\U0001f600", 25), true, false},
		{"book_author", strings.Repeat("\U0001f600", 26), true, true},
		{"book_title", strings.Repeat("x", 500), true, false},
		{"book_title", strings.Repeat("x", 501), true, true},
		{"book_author", "ignored DBNull contents", false, false},
		{"book_author", string([]byte{0xff}), true, true},
	} {
		calls := 0
		patterns := []publicAlbumLike{{column: tc.column, pattern: sql80resources.SQLText{Units: []uint16{'%'}}}}
		ok, err := publicAlbumMatches(context.Background(), referenceUserInfoRow{tc.column: {String: tc.value, Valid: tc.valid}}, patterns, func(subject, pattern sql80resources.SQLText) (sql80resources.SQLTruth, error) {
			calls++
			if subject.Null != !tc.valid || !slices.Equal(pattern.Units, []uint16{'%'}) {
				t.Fatal(subject, pattern)
			}
			if subject.Null {
				if subject.Units != nil {
					t.Fatal("DBNull became a text value", subject)
				}
				return sql80resources.SQLUnknown, nil
			}
			return sql80resources.SQLTrue, nil
		})
		if tc.pending {
			if !errors.Is(err, auth.ErrWAPAlbumBookListPending) || calls != 0 || ok {
				t.Fatal(tc, ok, calls, err)
			}
		} else if err != nil || calls != 1 || ok != tc.valid {
			t.Fatal(tc, ok, calls, err)
		}
	}
	p, err := compilePublicAlbumPredicate(legacy.TextFromString("book_author like '%a''b[_]%'"))
	if err != nil {
		t.Fatal(err)
	}
	like, err := publicAlbumMatcher(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value       string
		valid, want bool
	}{{"A'B_", true, true}, {"a'bZ", true, false}, {"", false, false}} {
		ok, err := publicAlbumMatches(context.Background(), referenceUserInfoRow{"book_author": {String: tc.value, Valid: tc.valid}}, p.patterns, like)
		if err != nil || ok != tc.want {
			t.Fatal("original SQL80 LIKE/UNKNOWN changed", tc, ok, err)
		}
	}
	stop := errors.New("later LIKE failure")
	patterns := []publicAlbumLike{{column: "book_title"}, {column: "book_author"}}
	calls := 0
	ok, err := publicAlbumMatches(context.Background(), myAlbumRow(), patterns, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		if calls == 1 {
			return sql80resources.SQLFalse, nil
		}
		return sql80resources.SQLUnknown, stop
	})
	if ok || calls != 2 || !errors.Is(err, stop) {
		t.Fatal("false predicate hid later original matching failure", ok, calls, err)
	}
	if _, err := publicAlbumMatches(context.Background(), myAlbumRow(), patterns[:1], func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		return sql80resources.SQLTruth(77), nil
	}); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal("invalid SQL truth accepted", err)
	}
}

func TestWAPAlbumBookListStorageDaysCommandClockGuard(t *testing.T) {
	where := publicAlbumTestWhere + " and (DATEDIFF(dd,book_date,GETDATE()) < -1)"
	for _, method := range []string{"Count", "List"} {
		for _, fault := range []string{"SYSTEM", "wrong-offset", "bad-utc", "query", "scan"} {
			t.Run(method+"/"+fault, func(t *testing.T) {
				db, mock := newPublicAlbumTestDB(t)
				b := newPublicAlbumTestBLL(t, db, true)
				stop := errors.New("clock query")
				query := mock.ExpectQuery(publicAlbumTestClockQuery)
				switch fault {
				case "SYSTEM":
					query.WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("SYSTEM", "2026-11-10 00:00:00", 28800))
				case "wrong-offset":
					query.WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("+08:00", "2026-11-10 00:00:00", 0))
				case "bad-utc":
					query.WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("+08:00", "invalid", 28800))
				case "query":
					query.WillReturnError(stop)
				case "scan":
					query.WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow("+08:00", "2026-11-10 00:00:00", "not-an-int"))
				}
				var err error
				if method == "Count" {
					_, err = b.Count(context.Background(), legacy.TextFromString(where))
				} else {
					_, err = b.List(context.Background(), publicAlbumTestQuery(true, where, "id"))
				}
				if err == nil || fault == "query" && err != stop || fault == "scan" && !strings.Contains(err.Error(), "Scan error") || fault != "query" && fault != "scan" && !errors.Is(err, ErrWAPBBSListStoragePending) {
					t.Fatal("business query escaped clock guard", err)
				}
			})
		}
	}
	db, _ := newPublicAlbumTestDB(t)
	b := newPublicAlbumTestBLL(t, db, true)
	q := publicAlbumTestQuery(true, where, "id")
	q.TotalCount = math.MaxInt32 + 1
	if _, err := b.List(context.Background(), q); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("clock ran before parameter binding", err)
	}
	q = publicAlbumTestQuery(true, "(DATEDIFF(dd,book_date,NOW()) < 1)", "id")
	if _, err := b.List(context.Background(), q); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal("clock ran before predicate parsing", err)
	}
	for _, key := range []string{"-1", "0", "1"} {
		p, err := compilePublicAlbumPredicate(legacy.TextFromString("(DATEDIFF(dd,book_date,GETDATE()) < " + key + ")"))
		want := " WHERE (DATEDIFF(" + publicAlbumTestClock + ",`book_date`) < CAST(? AS DECIMAL(38,0)))"
		if err != nil || !p.dateClock || p.clause != want || !reflect.DeepEqual(p.args, []any{key}) || strings.Contains(p.clause, "TIMESTAMPDIFF") || strings.Contains(p.clause, "INTERVAL 1 DAY") || strings.Contains(p.clause, "ABS(") {
			t.Fatal("days became elapsed 24-hour comparison or lost DATETIME rounding", p, err)
		}
	}
}

func TestWAPAlbumBookListStorageSavedOwnerAndOpenOrder(t *testing.T) {
	db, mock := newPublicAlbumTestDB(t)
	otherDB, _ := newPublicAlbumTestDB(t)
	x := legacy.TextFromString
	calls := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if !slices.Equal(instance, append(x(" instance "), 0xd800)) {
			t.Fatal("instance was normalized", instance)
		}
		return &WAPBLLConnection{CommandDB: db, Users: Users{DB: otherDB}}, nil
	}}
	b, err := runtime.NewAlbumBookListBLL(append(x(" instance "), 0xd800), true)
	if err != nil || calls != 1 {
		t.Fatal(b, err, calls)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("saved provider resolved again")
		return nil, nil
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_album`"+publicAlbumTestClause).WithArgs("0", "0", "1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	if n, err := b.Count(context.Background(), x(publicAlbumTestWhere)); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, openErr := db.Conn(context.Background())
	_, countErr := b.Count(context.Background(), x("malformed"))
	q := publicAlbumTestQuery(true, "malformed", "id")
	q.TotalCount = math.MaxInt32 + 1
	_, listErr := b.List(context.Background(), q)
	if openErr == nil || countErr == nil || listErr == nil || countErr.Error() != openErr.Error() || listErr.Error() != openErr.Error() {
		t.Fatal("parse or Int32 conversion preceded Open", openErr, countErr, listErr)
	}
	q.ReferenceTemplate = false
	if _, err := b.List(context.Background(), q); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal("mixed F/S owner accepted", err)
	}
	for _, runtime := range []*WAPBLLRuntime{nil, {}} {
		if b, err := runtime.NewAlbumBookListBLL(nil, false); b != nil || !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
			t.Fatal(b, err)
		}
	}
	stop := errors.New("public album Resolve")
	runtime = &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{}, stop }}
	if b, err := runtime.NewAlbumBookListBLL(nil, false); b != nil || err != stop {
		t.Fatal("constructor swallowed failure", b, err)
	}
}

func TestWAPAlbumBookListStorageCountBoundsAndFillFailures(t *testing.T) {
	for _, value := range []driver.Value{int64(0), int64(math.MaxInt32), int64(-1), int64(math.MaxInt32) + 1, nil, "bad"} {
		db, mock := newPublicAlbumTestDB(t)
		b := newPublicAlbumTestBLL(t, db, true)
		mock.ExpectQuery("SELECT COUNT(*) FROM `wap_album`"+publicAlbumTestClause).WithArgs("0", "0", "1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(value))
		n, err := b.Count(context.Background(), legacy.TextFromString(publicAlbumTestWhere))
		if v, ok := value.(int64); ok {
			if v < 0 || v > math.MaxInt32 {
				if !errors.Is(err, legacy.ErrCLROverflow) || n != 0 {
					t.Fatal(value, n, err)
				}
			} else if err != nil || n != int32(v) {
				t.Fatal(value, n, err)
			}
		} else if err == nil || n != 0 {
			t.Fatal("COUNT scan failure hidden", value, n, err)
		}
	}
	for _, method := range []string{"Count", "List"} {
		for _, fault := range []string{"query", "row-first", "row-late", "close-empty", "close-late", "scan-first", "scan-late"} {
			t.Run(method+"/"+fault, func(t *testing.T) {
				db, mock := newPublicAlbumTestDB(t)
				b := newPublicAlbumTestBLL(t, db, true)
				stop := errors.New("public album Fill " + fault)
				querySQL := publicAlbumTestPageSQL(publicAlbumTestClause, "id", false)
				args := []driver.Value{"0", "0", "1000", int32(20), int32(2)}
				rows := mock.NewRows(publicAlbumTestColumns)
				bad := myAlbumRow()
				bad["userid"] = sql.NullString{String: "mapper before Fill", Valid: true}
				values := publicAlbumTestRowValues(bad, publicAlbumTestColumns)
				if method == "Count" {
					querySQL, args = "SELECT `book_author` FROM `wap_album`"+publicAlbumTestClause, args[:3]
					rows, values = mock.NewRows([]string{"book_author"}), []driver.Value{strings.Repeat("x", 51)}
				}
				query := mock.ExpectQuery(querySQL).WithArgs(args...)
				switch fault {
				case "query":
					query.WillReturnError(stop)
				case "row-first":
					query.WillReturnRows(rows.AddRow(values...).RowError(0, stop)).RowsWillBeClosed()
				case "row-late":
					query.WillReturnRows(rows.AddRow(values...).AddRow(values...).RowError(1, stop)).RowsWillBeClosed()
				case "close-empty":
					query.WillReturnRows(rows.CloseError(stop)).RowsWillBeClosed()
				case "close-late":
					query.WillReturnRows(rows.AddRow(values...).CloseError(stop)).RowsWillBeClosed()
				case "scan-first", "scan-late":
					if fault == "scan-late" {
						rows.AddRow(values...)
					}
					poison := slices.Clone(values)
					poison[0] = publicAlbumScanPoison{}
					query.WillReturnRows(rows.AddRow(poison...).CloseError(stop)).RowsWillBeClosed()
				}
				var err error
				if method == "Count" {
					var n int32
					n, err = b.Count(context.Background(), legacy.TextFromString(publicAlbumTestWhere+" and book_author like '%'"))
					if n != 0 {
						t.Fatal("partial Count escaped Fill", n, err)
					}
				} else {
					var got []*auth.WAPAlbumBook
					got, err = b.List(context.Background(), publicAlbumTestQuery(true, publicAlbumTestWhere, "id"))
					if got != nil {
						t.Fatal("partial List escaped Fill", got, err)
					}
				}
				if strings.HasPrefix(fault, "scan-") {
					if err == nil || err == stop || !strings.Contains(err.Error(), "Scan error") {
						t.Fatal("scan failure lost to Close or mapper", err)
					}
				} else if err != stop {
					t.Fatal("matching or mapping ran before full Fill", err)
				}
			})
		}
	}
}

func TestWAPAlbumBookListStorageLongMapperAndProfile(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(strconv.FormatBool(reference), func(t *testing.T) {
			db, mock := newPublicAlbumTestDB(t)
			b := newPublicAlbumTestBLL(t, db, reference)
			row := myAlbumRow()
			row["classname"] = sql.NullString{String: "per-photo class", Valid: true}
			row["ishidden"], row["smalltype"] = sql.NullString{}, sql.NullString{Valid: true}
			row["book_content"] = sql.NullString{String: string([]byte{0xff}), Valid: true}
			columns := append(slices.Clone(publicAlbumTestColumns), "book_content")
			if !reference {
				row["book_file"] = sql.NullString{String: string([]byte{0xff}), Valid: true}
			}
			mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "id", false)).WithArgs("0", "0", "1000", int32(20), int32(2)).WillReturnRows(sqlmock.NewRows(columns).AddRow(publicAlbumTestRowValues(row, columns)...)).RowsWillBeClosed()
			got, err := b.List(context.Background(), publicAlbumTestQuery(reference, publicAlbumTestWhere, "id"))
			if err != nil || len(got) != 1 {
				t.Fatal(got, err)
			}
			p := got[0]
			date := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
			if p.UserID != 1000 || p.ClassID != 8 || p.ClassName.String() != "per-photo class" || p.ID != 3 || p.Title.String() != "photo" || p.Author.String() != "author" || p.Image.String() != "upload/test.jpg" || p.IsCheck != 1 || p.IsHidden != 0 || p.Clicks != 12 || p.Date.Ticks != (date.Unix()+62135596800)*10000000 || p.SmallType != 0 || p.Content != nil || p.MakerID != 0 || p.Replies != 0 || p.HangBiaoShi != 0 || p.Ext != nil || p.Size != nil || (p.File.String() == "file.zip") != reference || !reference && p.File != nil {
				t.Fatal("long DAL projection/defaults/profile changed", p)
			}
			for _, name := range []string{"classname", "book_title", "book_author", "book_img", "book_file"} {
				row[name] = sql.NullString{}
			}
			mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "id", false)).WithArgs("0", "0", "1000", int32(20), int32(2)).WillReturnRows(sqlmock.NewRows(columns).AddRow(publicAlbumTestRowValues(row, columns)...)).RowsWillBeClosed()
			got, err = b.List(context.Background(), publicAlbumTestQuery(reference, publicAlbumTestWhere, "id"))
			if err != nil || len(got) != 1 {
				t.Fatal("nullable text mapping", got, err)
			}
			p = got[0]
			for _, value := range []legacy.Text{p.ClassName, p.Title, p.Author, p.Image} {
				if value == nil || len(value) != 0 {
					t.Fatal("DBNull.ToString must be nonnil empty", p)
				}
			}
			if reference && (p.File == nil || len(p.File) != 0) || !reference && p.File != nil {
				t.Fatal("F/S file default changed", p.File)
			}
		})
	}
}

func TestWAPAlbumBookListStorageMapperFailureOrder(t *testing.T) {
	for _, reference := range []bool{false, true} {
		order := slices.Clone(publicAlbumTestColumns)
		if !reference {
			order = append(order[:7], order[8:]...)
		}
		for missing, field := range order {
			t.Run(fmt.Sprintf("%t/%s", reference, field), func(t *testing.T) {
				db, mock := newPublicAlbumTestDB(t)
				b := newPublicAlbumTestBLL(t, db, reference)
				var columns []string
				row := myAlbumRow()
				for i, name := range order {
					if i == missing {
						continue
					}
					columns = append(columns, name)
					if i > missing {
						row[name] = sql.NullString{String: string([]byte{0xff}), Valid: true}
					}
				}
				mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "id", false)).WithArgs("0", "0", "1000", int32(20), int32(2)).WillReturnRows(sqlmock.NewRows(columns).AddRow(publicAlbumTestRowValues(row, columns)...)).RowsWillBeClosed()
				got, err := b.List(context.Background(), publicAlbumTestQuery(reference, publicAlbumTestWhere, "id"))
				var column *auth.WAPCounterDataColumnError
				if got != nil || !errors.As(err, &column) || column.Name.String() != field {
					t.Fatal("long mapper evaluated a later field first", field, got, err)
				}
			})
		}
		for _, field := range []string{"userid", "book_classid", "id", "ischeck", "book_click", "book_date"} {
			t.Run(fmt.Sprintf("%t/NULL/%s", reference, field), func(t *testing.T) {
				db, mock := newPublicAlbumTestDB(t)
				b := newPublicAlbumTestBLL(t, db, reference)
				row := myAlbumRow()
				row[field] = sql.NullString{}
				rows := sqlmock.NewRows(publicAlbumTestColumns).AddRow(publicAlbumTestRowValues(myAlbumRow(), publicAlbumTestColumns)...).AddRow(publicAlbumTestRowValues(row, publicAlbumTestColumns)...)
				mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "id", false)).WithArgs("0", "0", "1000", int32(20), int32(2)).WillReturnRows(rows).RowsWillBeClosed()
				got, err := b.List(context.Background(), publicAlbumTestQuery(reference, publicAlbumTestWhere, "id"))
				if got != nil || !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal("required NULL or partial successful list escaped", field, got, err)
				}
			})
		}
	}
}

func TestWAPAlbumBookListStorageSelectedRowsOnlyAndNil(t *testing.T) {
	db, mock := newPublicAlbumTestDB(t)
	b := newPublicAlbumTestBLL(t, db, true)
	where := publicAlbumTestWhere + " and book_author like '%author%'"
	q := publicAlbumTestQuery(true, where, "book_click")
	q.PageSize, q.PageIndex, q.TotalCount = 1, 2, 2
	miss := myAlbumRow()
	miss["book_author"] = sql.NullString{}
	miss["userid"] = sql.NullString{String: "ignored nonmatch", Valid: true}
	previous := myAlbumRow()
	previous["book_date"] = sql.NullString{String: "ignored previous page", Valid: true}
	selected := myAlbumRow()
	selected["id"] = sql.NullString{String: "7", Valid: true}
	after := myAlbumRow()
	after["book_author"] = sql.NullString{String: strings.Repeat("x", 51), Valid: true}
	rows := sqlmock.NewRows(publicAlbumTestColumns)
	for _, row := range []referenceUserInfoRow{miss, previous, selected, after} {
		rows.AddRow(publicAlbumTestRowValues(row, publicAlbumTestColumns)...)
	}
	mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "book_click", true)).WithArgs("0", "0", "1000").WillReturnRows(rows).RowsWillBeClosed()
	got, err := b.List(context.Background(), q)
	if err != nil || len(got) != 1 || got[0].ID != 7 {
		t.Fatal("filter/window moved after mapping or evaluated past TOP", got, err)
	}
	for _, pattern := range []bool{false, true} {
		where := publicAlbumTestWhere
		args := []driver.Value{"0", "0", "1000", int32(20), int32(2)}
		if pattern {
			where += " and book_author like '%'"
			args = args[:3]
		}
		mock.ExpectQuery(publicAlbumTestPageSQL(publicAlbumTestClause, "id", pattern)).WithArgs(args...).WillReturnRows(sqlmock.NewRows([]string{"ignored"})).RowsWillBeClosed()
		if got, err := b.List(context.Background(), publicAlbumTestQuery(true, where, "id")); got != nil || err != nil {
			t.Fatal("empty list was mapped or allocated", got, err)
		}
	}
}
