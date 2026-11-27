package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const predicateTestProjection = "`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`"

func predicateTestCompile(t *testing.T, source legacy.Text, subject bool) (favoritesPredicate, error) {
	t.Helper()
	before := slices.Clone(source)
	plan, err := compileFavoritesPredicate(source, subject)
	if !reflect.DeepEqual(before, source) {
		t.Fatal("compiler changed the original WHERE units")
	}
	return plan, err
}

func predicateTestPlan() favoritesPredicate {
	return favoritesPredicate{patterns: []sql80resources.SQLText{{Units: []uint16{'x'}}}}
}

func predicateTestRow(id int, title string) []sql.NullString {
	// Other cells deliberately cannot be mapped to a numeric/date DAL model.
	return favoriteCells(strconv.Itoa(id), "bad-site", "bad-user", "bad-category", title, "url", "bad-date", "bad-hang")
}

func predicateTestIDs(rows [][]sql.NullString) []string {
	var ids []string
	for _, row := range rows {
		ids = append(ids, row[0].String)
	}
	return ids
}

func predicateTestConn(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := favoritesMock(t)
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, mock
}

func TestWAPFavoritesPredicateCompilerLiteralAndNumericScope(t *testing.T) {
	for _, row := range []struct {
		name, source, pattern string
	}{
		{"empty", "title like ''", ""},
		{"spaces", "title like '  x  '", "  x  "},
		{"wildcards", "title like '%_[][^a-c]\\%'", "%_[][^a-c]\\%"},
		{"escaped_quote", "title like 'a''b%'", "a'b%"},
		{"literal_and", "title like '%and%'", "%and%"},
		{"bracketed_column", "[TiTlE] LIKE 'x'", "x"},
		{"embedded_nul", "title like 'a\x00b'", "a\x00b"},
	} {
		t.Run(row.name, func(t *testing.T) {
			plan, err := predicateTestCompile(t, legacy.TextFromString(row.source), false)
			if err != nil || plan.clause != "" || len(plan.args) != 0 || len(plan.patterns) != 1 || plan.patterns[0].Null || !slices.Equal(plan.patterns[0].Units, []uint16(legacy.TextFromString(row.pattern))) {
				t.Fatalf("literal changed or escaped into numeric SQL: %+v %v", plan, err)
			}
		})
	}
	plan, err := predicateTestCompile(t, legacy.TextFromString("siteid=001000 and title like '%x%' and [userid]=-00042 and title like 'y'"), false)
	want := " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
	if err != nil || plan.clause != want || !reflect.DeepEqual(plan.args, []any{"1000", "-42"}) || len(plan.patterns) != 2 || predicateTestUnitsString(plan.patterns[0].Units) != "%x%" || predicateTestUnitsString(plan.patterns[1].Units) != "y" {
		t.Fatalf("interleaved typed predicates: %+v %v", plan, err)
	}
}

func predicateTestUnitsString(units []uint16) string { return legacy.Text(units).String() }

func TestWAPFavoritesPredicateNumericDomainUnchanged(t *testing.T) {
	for _, row := range []struct {
		name, source, column, number string
	}{
		{"signed_zero", "id=-0", "id", "-0"},
		{"leading_zero", "[userid]=+00042", "userid", "42"},
		{"beyond_int64", "favtypeid=9223372036854775808", "favtypeid", "9223372036854775808"},
		{"decimal38", "siteid=" + strings.Repeat("9", 38), "siteid", strings.Repeat("9", 38)},
	} {
		t.Run(row.name, func(t *testing.T) {
			plan, err := predicateTestCompile(t, legacy.TextFromString(row.source), false)
			want := " WHERE `" + row.column + "`=CAST(? AS DECIMAL(38,0))"
			if err != nil || plan.clause != want || !reflect.DeepEqual(plan.args, []any{row.number}) || len(plan.patterns) != 0 {
				t.Fatal(plan, err)
			}
		})
	}
	for _, row := range []struct{ name, source string }{
		{"decimal39", "id=" + strings.Repeat("9", 39)}, {"fraction", "id=1.5"},
		{"exponent", "id=1e2"}, {"double_sign", "id=--1"}, {"inequality", "id<1"},
		{"quoted_number", "id='1'"}, {"unknown_column", "other=1"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := predicateTestCompile(t, legacy.TextFromString(row.source), false)
			if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatalf("numeric domain widened: %v", err)
			}
		})
	}
}

func TestWAPFavoritesPredicateRejectsUnsupportedSQLAndSubjectTitle(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"N_literal", "title like N'%x%'"}, {"null_pattern", "title like NULL"},
		{"escape", "title like '%x%' ESCAPE '\\'"}, {"equality", "title='x'"},
		{"or", "title like 'x' or id=1"}, {"parentheses", "(title like 'x')"},
		{"statement", "title like 'x'; delete from favdetail"},
		{"unclosed_literal", "title like 'x"}, {"trailing_and", "title like 'x' and"},
		{"leading_and", "and title like 'x'"}, {"empty_term", "id=1 and and title like 'x'"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := predicateTestCompile(t, legacy.TextFromString(row.source), false)
			if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal("unsupported SQL admitted", err)
			}
		})
	}
	for _, source := range []legacy.Text{nil, legacy.TextFromString("\t")} {
		if _, err := predicateTestCompile(t, source, false); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal("procedure NULL/whitespace silently collapsed", err)
		}
	}
	if _, err := predicateTestCompile(t, legacy.TextFromString("title like '%x%'"), true); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal("subject path gained a title predicate", err)
	}
	plan, err := predicateTestCompile(t, legacy.TextFromString("id=7"), true)
	if err != nil || plan.clause != " WHERE `id`=CAST(? AS DECIMAL(38,0))" || !reflect.DeepEqual(plan.args, []any{"7"}) || len(plan.patterns) != 0 {
		t.Fatal("subject numeric path changed", plan, err)
	}
}

func TestWAPFavoritesPredicateCountUnicodeAndListVarCharBoundaries(t *testing.T) {
	// Verified CP936 is unit-wise: the surrogate pair becomes TWO question marks.
	plan, err := predicateTestCompile(t, legacy.TextFromString("title like '%\u00e9\U0001f600%'"), false)
	if err != nil || len(plan.patterns) != 1 || !slices.Equal(plan.patterns[0].Units, []uint16{'%', 0x00e9, '?', '?', '%'}) {
		t.Fatal("non-N literal conversion changed", plan, err)
	}
	long := "title like '" + strings.Repeat("x", 1001) + "'"
	plan, err = predicateTestCompile(t, legacy.TextFromString(long), false)
	if err != nil || len(plan.patterns[0].Units) != 1001 {
		t.Fatal("Count gained the whole-WHERE varchar1000 bound", err)
	}
	q := favoriteQuery()
	q.Where = legacy.TextFromString(long)
	assertTruncated := func(literal string) {
		t.Helper()
		plan, err := planFavoritesList(q, false)
		e, ok := err.(*auth.WAPFavoritesListSQLFillError)
		if !ok || errors.Is(err, ErrWAPFavoritesStoragePending) || e.ClientConnectionID != "" || len(e.Messages) != 2 || plan.query != "" || len(plan.predicate.patterns) != 0 {
			t.Fatal("qualified truncation must return messages without evaluating rows or fabricating an identity", err)
		}
		const suffix = "  order by id DESC,hangbiaoshi asc) as favdetail  order by id ASC,hangbiaoshi desc) as favdetail  order by id DESC,hangbiaoshi asc"
		want := []string{"Unclosed quotation mark after the character string '" + literal + suffix + "'.", "Incorrect syntax near '" + legacy.TextFromString(literal)[:129].String() + "'."}
		for i, number := range []int{105, 102} {
			m := e.Messages[i]
			if m.Number != number || m.State != 1 || m.Class != 15 || m.Message.String() != want[i] {
				t.Fatalf("truncation diagnostic %d differs", i)
			}
		}
	}
	assertTruncated(strings.Repeat("x", 988))
	// 13 ASCII SQL bytes + 493 two-byte units + one ASCII unit = 1000 bytes.
	atLimit := "title like '" + strings.Repeat("\u4e2d", 493) + "a'"
	q.Where = legacy.TextFromString(atLimit)
	list, err := planFavoritesList(q, false)
	if err != nil || len(list.predicate.patterns) != 1 || len(list.predicate.patterns[0].Units) != 494 {
		t.Fatal("1000 wire bytes rejected as 1000 units", err)
	}
	q.Where = legacy.TextFromString(strings.TrimSuffix(atLimit, "'") + "b'")
	assertTruncated(strings.Repeat("\u4e2d", 493) + "ab")
	badSyntax := long + " and @"
	if _, err := predicateTestCompile(t, legacy.TextFromString(badSyntax), false); err == nil || !strings.Contains(err.Error(), "WHERE token domain") {
		t.Fatal("Count must lex Unicode before literal conversion", err)
	}
	q.Where = legacy.TextFromString(badSyntax)
	if _, err := planFavoritesList(q, false); err == nil || !strings.Contains(err.Error(), "WHERE token domain") {
		t.Fatal("List must lex the truncated, now-unclosed literal", err)
	}
	// Unlike Count, List discards bytes after the procedure receiver's limit.
	complete := "title like '%abc%'"
	q.Where = legacy.TextFromString(complete + strings.Repeat(" ", 1000-len(complete)) + "@")
	if _, err := predicateTestCompile(t, q.Where, false); err == nil {
		t.Fatal("Count unexpectedly discarded the trailing token")
	}
	if plan, err := planFavoritesList(q, false); err != nil || len(plan.predicate.patterns) != 1 || !slices.Equal(plan.predicate.patterns[0].Units, []uint16{'%', 'a', 'b', 'c', '%'}) {
		t.Fatal("List did not apply the receiver before lexing", err)
	}
}

func TestWAPFavoritesPredicateCandidatePlansAndZeroLimits(t *testing.T) {
	for _, row := range []struct {
		name        string
		order       int64
		index       int64
		total       int64
		first, last int32
		direction   string
		zero        bool
	}{
		{"ASC", 0, 2, 13, 20, 3, "ASC", false},
		{"DESC", 1, 2, 13, 20, 3, "DESC", false},
		{"zero_first", 1, 0, 13, 0, 10, "DESC", true},
		{"zero_last", 1, 2, 10, 20, 0, "DESC", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			q := favoriteQuery()
			q.OrderType, q.PageIndex, q.TotalCount = row.order, row.index, row.total
			q.Where = legacy.TextFromString("siteid=1000 and title like '%x%' and userid=42")
			plan, err := planFavoritesList(q, false)
			want := "SELECT " + predicateTestProjection + " FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) ORDER BY `id` " + row.direction + ",`HangBiaoShi` ASC"
			if row.zero {
				want += " LIMIT 0"
			}
			if err != nil || plan.query != want || !reflect.DeepEqual(plan.args, []any{"1000", "42"}) || plan.first != row.first || plan.last != row.last || len(plan.predicate.patterns) != 1 {
				t.Fatalf("candidate LIMIT/title binding/two-key order changed: %+v %v", plan, err)
			}
		})
	}
}

func TestWAPFavoritesPredicateRawTitleTruthAndDomain(t *testing.T) {
	for _, row := range []struct {
		name    string
		cell    sql.NullString
		truth   sql80resources.SQLTruth
		want    bool
		pending bool
		calls   int
	}{
		{"empty", sql.NullString{Valid: true}, sql80resources.SQLTrue, true, false, 1},
		{"NULL", sql.NullString{String: "ignored", Valid: false}, sql80resources.SQLUnknown, false, false, 1},
		{"false", sql.NullString{String: "x", Valid: true}, sql80resources.SQLFalse, false, false, 1},
		{"unknown", sql.NullString{String: "x", Valid: true}, sql80resources.SQLUnknown, false, false, 1},
		{"wrong_truth", sql.NullString{String: "x", Valid: true}, sql80resources.SQLTruth(77), false, true, 1},
		{"units255", sql.NullString{String: strings.Repeat("a", 255), Valid: true}, sql80resources.SQLTrue, true, false, 1},
		{"units256", sql.NullString{String: strings.Repeat("a", 256), Valid: true}, sql80resources.SQLTrue, false, true, 0},
		{"supplementary256units", sql.NullString{String: strings.Repeat("\U0001f600", 128), Valid: true}, sql80resources.SQLTrue, false, true, 0},
		{"invalid_UTF8", sql.NullString{String: string([]byte{0xff}), Valid: true}, sql80resources.SQLTrue, false, true, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			calls := 0
			like := func(subject, pattern sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				calls++
				if subject.Null != !row.cell.Valid || !slices.Equal(pattern.Units, []uint16{'x'}) || pattern.Null {
					t.Fatal("matcher argument direction/NULL changed")
				}
				if subject.Null && len(subject.Units) != 0 {
					t.Fatal("NULL title became a value")
				}
				return row.truth, nil
			}
			got, err := favoritesTitleMatches(context.Background(), row.cell, predicateTestPlan().patterns, like)
			if got != row.want || calls != row.calls || (err != nil) != row.pending || row.pending && !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal(got, calls, err)
			}
		})
	}
	for _, cell := range []sql.NullString{{String: string([]byte{0xff}), Valid: true}, {String: strings.Repeat("x", 1025), Valid: true}, {}} {
		if got, err := favoritesTitleMatches(context.Background(), cell, nil, nil); err != nil || !got {
			t.Fatal("no predicate validated an unrelated title", got, err)
		}
	}
	if _, err := favoritesTitleMatches(context.Background(), sql.NullString{}, predicateTestPlan().patterns, nil); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal("missing matcher admitted", err)
	}
}

func TestWAPFavoritesPredicateStoredNVarcharNotCP936(t *testing.T) {
	cell := sql.NullString{String: " \U0001f600\u00e9 ", Valid: true}
	pattern := sql80resources.SQLText{Units: []uint16{' ', '%', ' '}}
	got, err := favoritesTitleMatches(context.Background(), cell, []sql80resources.SQLText{pattern}, func(subject, actualPattern sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		if subject.Null || !slices.Equal(subject.Units, []uint16{' ', 0xd83d, 0xde00, 0x00e9, ' '}) || !reflect.DeepEqual(pattern, actualPattern) {
			t.Fatal("stored title CP936-converted/trimmed or pattern changed", subject, actualPattern)
		}
		return sql80resources.SQLTrue, nil
	})
	if err != nil || !got {
		t.Fatal(got, err)
	}
}

func TestWAPFavoritesPredicateConjunctionAndExecutionErrors(t *testing.T) {
	marker := errors.New("injected unknown-execution failure")
	for _, row := range []struct {
		name    string
		first   sql80resources.SQLTruth
		errLast bool
		want    bool
	}{
		{"both_true", sql80resources.SQLTrue, false, true},
		{"unknown_is_excluded", sql80resources.SQLUnknown, false, false},
		{"false_does_not_hide_error", sql80resources.SQLFalse, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			patterns := []sql80resources.SQLText{{Units: []uint16{'a'}}, {Units: []uint16{'b'}}}
			calls := 0
			got, err := favoritesTitleMatches(context.Background(), sql.NullString{String: "x", Valid: true}, patterns, func(_, pattern sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				if !slices.Equal(pattern.Units, []uint16{uint16('a' + calls)}) {
					t.Fatal("predicate evaluation order changed")
				}
				calls++
				if calls == 1 {
					return row.first, nil
				}
				if row.errLast {
					return sql80resources.SQLFalse, marker
				}
				return sql80resources.SQLTrue, nil
			})
			if got != row.want || calls != 2 || row.errLast && (!errors.Is(err, marker) || !errors.Is(err, ErrWAPFavoritesStoragePending)) || !row.errLast && err != nil {
				t.Fatal(got, calls, err)
			}
		})
	}
}

func TestWAPFavoritesPredicateFilterBeforeBothTOP(t *testing.T) {
	var rows [][]sql.NullString
	for i, title := range []string{"miss", "miss", "hit", "miss", "hit", "hit", "miss", "hit"} {
		rows = append(rows, predicateTestRow(i+1, title))
	}
	calls := 0
	selected, err := filterFavoritesPage(context.Background(), rows, predicateTestPlan(), 3, 2, func(subject, _ sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		if predicateTestUnitsString(subject.Units) == "hit" {
			return sql80resources.SQLTrue, nil
		}
		return sql80resources.SQLFalse, nil
	})
	if err != nil || !reflect.DeepEqual(predicateTestIDs(selected), []string{"5", "6"}) || calls != 6 {
		t.Fatal("filtered after numeric page or lost reverse-TOP tail", predicateTestIDs(selected), calls, err)
	}
}

func TestWAPFavoritesPredicateStaleTotalWindows(t *testing.T) {
	for _, row := range []struct {
		name        string
		total, page int64
		count       int
		first, last int32
		ids         []string
	}{
		{"underreported", 12, 2, 25, 20, 2, []string{"19", "20"}},
		{"overreported_backfill", 100, 3, 12, 30, 10, []string{"3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			q := favoriteQuery()
			q.OrderType, q.TotalCount, q.PageIndex = 0, row.total, row.page
			q.Where = legacy.TextFromString("title like '%x%'")
			plan, err := planFavoritesList(q, false)
			if err != nil || plan.first != row.first || plan.last != row.last {
				t.Fatal("caller total repaired", plan, err)
			}
			var candidates [][]sql.NullString
			for i := 1; i <= row.count; i++ {
				candidates = append(candidates, predicateTestRow(i, "hit"))
			}
			selected, err := filterFavoritesPage(context.Background(), candidates, plan.predicate, plan.first, plan.last, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				return sql80resources.SQLTrue, nil
			})
			if err != nil || !reflect.DeepEqual(predicateTestIDs(selected), row.ids) {
				t.Fatal("stale total became ordinary OFFSET paging", predicateTestIDs(selected), err)
			}
		})
	}
}

func TestWAPFavoritesPredicatePreservesProvidedCandidateOrder(t *testing.T) {
	for _, row := range []struct {
		name string
		ids  []int
		want []string
	}{
		{"ASC", []int{1, 2, 3, 4, 5}, []string{"3", "4"}},
		{"DESC", []int{5, 4, 3, 2, 1}, []string{"3", "2"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			var rows [][]sql.NullString
			for _, id := range row.ids {
				rows = append(rows, predicateTestRow(id, "hit"))
			}
			before := make([][]sql.NullString, len(rows))
			for i := range rows {
				before[i] = slices.Clone(rows[i])
			}
			selected, err := filterFavoritesPage(context.Background(), rows, predicateTestPlan(), 4, 2, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				return sql80resources.SQLTrue, nil
			})
			if err != nil || !reflect.DeepEqual(predicateTestIDs(selected), row.want) || !reflect.DeepEqual(before, rows) {
				t.Fatal("Go reordered or rewrote SQL candidates", selected, err)
			}
		})
	}
	// Synthetic only: equal-key extensions are supplied, not native tie evidence.
	rows := [][]sql.NullString{predicateTestRow(7, "z"), predicateTestRow(7, "a"), predicateTestRow(7, "m")}
	for i := range rows {
		rows[i][7] = sql.NullString{}
	}
	selected, err := filterFavoritesPage(context.Background(), rows, predicateTestPlan(), 2, 2, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		return sql80resources.SQLTrue, nil
	})
	if err != nil || len(selected) != 2 || selected[0][4].String != "z" || selected[1][4].String != "a" {
		t.Fatal("new tie-break imposed on supplied rows", selected, err)
	}
}

func TestWAPFavoritesPredicateZeroTOPAndCanceledContext(t *testing.T) {
	for _, row := range []struct {
		name        string
		first, last int32
	}{
		{"first_zero", 0, 10}, {"last_zero", 10, 0}, {"both_zero", 0, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			selected, err := filterFavoritesPage(context.Background(), [][]sql.NullString{nil}, predicateTestPlan(), row.first, row.last, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				t.Fatal("zero TOP evaluated a matcher")
				return sql80resources.SQLTruth(77), errors.New("must not execute")
			})
			if err != nil || selected != nil {
				t.Fatal("zero TOP evaluated bad rows", selected, err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := filterFavoritesPage(ctx, nil, predicateTestPlan(), row.first, row.last, nil); !errors.Is(err, context.Canceled) {
				t.Fatal("zero TOP hid canceled context", err)
			}
		})
	}
	for _, limits := range [][2]int32{{-1, 0}, {0, -1}} {
		_, err := filterFavoritesPage(context.Background(), nil, predicateTestPlan(), limits[0], limits[1], nil)
		var sqlErr *WAPFavoritesSQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 102 {
			t.Fatal("zero TOP hid negative SQL TOP", err)
		}
	}
}

func TestWAPFavoritesPredicateStopsMatchingAfterFirst(t *testing.T) {
	rows := [][]sql.NullString{predicateTestRow(1, "hit"), predicateTestRow(2, "hit"), nil, predicateTestRow(3, string([]byte{0xff}))}
	calls := 0
	selected, err := filterFavoritesPage(context.Background(), rows, predicateTestPlan(), 2, 1, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		if calls > 2 {
			t.Fatal("predicate continued after first TOP was full")
		}
		return sql80resources.SQLTrue, nil
	})
	if err != nil || calls != 2 || !reflect.DeepEqual(predicateTestIDs(selected), []string{"2"}) {
		t.Fatal(selected, calls, err)
	}
	marker := errors.New("needed prefix execution error")
	if _, err := filterFavoritesPage(context.Background(), rows[:2], predicateTestPlan(), 2, 1, func(subject, _ sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		if predicateTestUnitsString(subject.Units) == "hit" {
			return sql80resources.SQLFalse, marker
		}
		return sql80resources.SQLTrue, nil
	}); !errors.Is(err, marker) || !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal("required-prefix error hidden as false/empty success", err)
	}
	if _, err := filterFavoritesPage(context.Background(), [][]sql.NullString{nil}, predicateTestPlan(), 1, 1, nil); !errors.Is(err, ErrWAPFavoritesStoragePending) {
		t.Fatal("required-prefix row-width error ignored", err)
	}
}

func TestWAPFavoritesPredicateCancellationBetweenCandidates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	_, err := filterFavoritesPage(ctx, [][]sql.NullString{predicateTestRow(1, "hit"), predicateTestRow(2, "hit")}, predicateTestPlan(), 2, 2, func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		cancel()
		return sql80resources.SQLTrue, nil
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("cancellation ignored before the next required row", calls, err)
	}
}

func TestWAPFavoritesPredicateCountRawProjectionAndTruth(t *testing.T) {
	conn, mock := predicateTestConn(t)
	plan := predicateTestPlan()
	plan.clause, plan.args = " WHERE `siteid`=CAST(? AS DECIMAL(38,0))", []any{"1000"}
	mock.ExpectQuery("SELECT `title` FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow(nil).AddRow("").AddRow("hit").AddRow("miss")).RowsWillBeClosed()
	calls := 0
	count, err := countFavoritesTitles(context.Background(), conn, plan, func(subject, _ sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		calls++
		if subject.Null {
			return sql80resources.SQLUnknown, nil
		}
		if len(subject.Units) == 0 || predicateTestUnitsString(subject.Units) == "hit" {
			return sql80resources.SQLTrue, nil
		}
		return sql80resources.SQLFalse, nil
	})
	if err != nil || count != 2 || calls != 4 {
		t.Fatal("count confused NULL/empty, fetched model fields, or counted nontrue", count, calls, err)
	}
}

func TestWAPFavoritesPredicateCountReaderAndMatcherErrors(t *testing.T) {
	for _, name := range []string{"query", "projection", "reader", "close", "matcher", "raw_UTF8"} {
		t.Run(name, func(t *testing.T) {
			conn, mock := predicateTestConn(t)
			marker := errors.New("injected " + name)
			query := mock.ExpectQuery("SELECT `title` FROM `favdetail`")
			calls := 0
			switch name {
			case "query":
				query.WillReturnError(marker)
			case "projection":
				query.WillReturnRows(sqlmock.NewRows([]string{"other"})).RowsWillBeClosed()
			case "reader":
				query.WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("hit").AddRow("next").RowError(1, marker)).RowsWillBeClosed()
			case "close":
				query.WillReturnRows(sqlmock.NewRows([]string{"title"}).CloseError(marker)).RowsWillBeClosed()
			case "matcher":
				query.WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("hit")).RowsWillBeClosed()
			case "raw_UTF8":
				query.WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow([]byte{0xff})).RowsWillBeClosed()
			}
			count, err := countFavoritesTitles(context.Background(), conn, predicateTestPlan(), func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
				calls++
				if name == "matcher" {
					return sql80resources.SQLFalse, marker
				}
				return sql80resources.SQLTrue, nil
			})
			if count != 0 || err == nil {
				t.Fatal("partial count/error became success", count, err)
			}
			if name == "projection" || name == "raw_UTF8" {
				if !errors.Is(err, ErrWAPFavoritesStoragePending) || calls != 0 {
					t.Fatal("invalid raw/projection reached matcher", calls, err)
				}
			} else if !errors.Is(err, marker) {
				t.Fatal("underlying execution/reader error lost", err)
			}
			if name == "matcher" && !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal("matcher error no longer pending", err)
			}
		})
	}
}

func TestWAPFavoritesPredicateCountUsesProvidedConnectionsWithoutCache(t *testing.T) {
	first, m1 := predicateTestConn(t)
	second, m2 := predicateTestConn(t)
	plan := predicateTestPlan()
	like := func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error) {
		return sql80resources.SQLTrue, nil
	}
	m1.ExpectQuery("SELECT `title` FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("one").AddRow("two")).RowsWillBeClosed()
	m2.ExpectQuery("SELECT `title` FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"title"}).AddRow("other owner")).RowsWillBeClosed()
	m1.ExpectQuery("SELECT `title` FROM `favdetail`").WillReturnRows(sqlmock.NewRows([]string{"title"})).RowsWillBeClosed()
	for _, row := range []struct {
		conn *sql.Conn
		want int32
	}{{first, 2}, {second, 1}, {first, 0}} {
		count, err := countFavoritesTitles(context.Background(), row.conn, plan, like)
		if err != nil || count != row.want {
			t.Fatal("provided owner/snapshot was reused from another call", count, err)
		}
	}
}
