package repository

import (
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestBBSPageClassnameCast16NativeDomain20261108(t *testing.T) {
	for _, value := range []string{"0", "1", "-1", "9999999999999999", "-999999999999999"} {
		t.Run(value, func(t *testing.T) {
			if err := bbsListClassnameCast16(sql.NullString{String: value, Valid: true}); err != nil {
				t.Fatal("native CAST16 value rejected", value, err)
			}
		})
	}
	for _, value := range []string{"", "not-an-id", "9223372036854775808"} {
		t.Run("NULL-"+value, func(t *testing.T) {
			if err := bbsListClassnameCast16(sql.NullString{String: value}); err != nil {
				t.Fatal("NULL must not validate the ignored String", err)
			}
		})
	}
	for _, value := range []string{
		"10000000000000000", "-1000000000000000",
		"9223372036854775807", "-9223372036854775808",
	} {
		t.Run("overflow-"+value, func(t *testing.T) {
			err := bbsListClassnameCast16(sql.NullString{String: value, Valid: true})
			var native *WAPBBSListSQLError
			if !errors.As(err, &native) || native.Number != 8115 || errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("canonical BIGINT outside CAST16 must retain SQL 8115", value, err)
			}
		})
	}
}

func TestBBSPageClassnameCast16RejectsNoncanonicalBigint20261108(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"empty", ""}, {"leading-zero", "01"}, {"double-zero", "00"},
		{"negative-zero", "-0"}, {"negative-leading-zero", "-01"},
		{"positive-sign", "+1"}, {"positive-zero", "+0"}, {"negative-double-zero", "-00"},
		{"leading-space", " 1"}, {"trailing-space", "1 "}, {"tab", "\t1"},
		{"newline", "1\n"}, {"decimal", "1.0"}, {"exponent", "1e3"},
		{"hex", "0x10"}, {"grouping", "1,000"}, {"alphabetic", "id"},
		{"nul", "1\x00"}, {"non-ASCII", "\u4e2d"}, {"Unicode-digit", "\u0661"},
		{"invalid-UTF8", "\xff"}, {"above-BIGINT", "9223372036854775808"},
		{"below-BIGINT", "-9223372036854775809"},
		{"leading-zero-overflow", "010000000000000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bbsListClassnameCast16(sql.NullString{String: tc.value, Valid: true})
			var native *WAPBBSListSQLError
			if !errors.Is(err, ErrWAPBBSListStoragePending) || errors.As(err, &native) {
				t.Fatal("unverified storage text must stay Pending, not SQL overflow", tc.name, err)
			}
		})
	}
}

type bbsPageClassnameRow20261108 struct {
	rowID     int64
	classID   sql.NullString
	classname sql.NullString
}

func bbsPageClassnameFixture20261108() []bbsPageClassnameRow20261108 {
	return []bbsPageClassnameRow20261108{
		{101, sql.NullString{String: "1", Valid: true}, sql.NullString{String: "safe", Valid: true}},
		{102, sql.NullString{String: "1", Valid: true}, sql.NullString{String: "safe", Valid: true}},
		{103, sql.NullString{String: "2", Valid: true}, sql.NullString{String: "two", Valid: true}},
		{104, sql.NullString{String: "2", Valid: true}, sql.NullString{String: "two", Valid: true}},
	}
}

func bbsPageClassnameIDs20261108(rows []bbsPageClassnameRow20261108) []int64 {
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.rowID
	}
	return ids
}

// A and C reproduce native errors even with a matched empty class name.
// B's sole bad row is outside the original inner TOP4.
func TestBBSPageClassnameRowsNativePagingScope20261108(t *testing.T) {
	for _, scenario := range []string{"A", "B", "C"} {
		for _, name := range []string{"", "present"} {
			t.Run(scenario+"/matched-"+name, func(t *testing.T) {
				ordered := bbsPageClassnameFixture20261108()
				bad := bbsPageClassnameRow20261108{
					classID:   sql.NullString{String: "10000000000000000", Valid: true},
					classname: sql.NullString{String: name, Valid: true},
				}
				switch scenario {
				case "A":
					bad.rowID = 102
					ordered[1] = bad
				case "B":
					bad.rowID = 105
					ordered = append(ordered, bad)
				case "C":
					bad.rowID = 103
					ordered[2] = bad
				}
				before := slices.Clone(ordered)
				var visited []int64
				got, err := bbsListClassnamePageRows(ordered, 4, 2, func(row bbsPageClassnameRow20261108) sql.NullString {
					visited = append(visited, row.rowID)
					return row.classID
				})
				if !slices.Equal(ordered, before) {
					t.Fatal("page selection mutated forward input", ordered, before)
				}
				if scenario == "B" {
					if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), []int64{103, 104}) ||
						!slices.Equal(visited, []int64{101, 102, 103, 104}) {
						t.Fatal("outside-inner bad105 must not be checked", got, visited, err)
					}
					return
				}
				var native *WAPBBSListSQLError
				if !errors.As(err, &native) || native.Number != 8115 || len(got) != 0 {
					t.Fatal("inner bad ID must fail before final page is returned", got, err)
				}
				wantVisited := []int64{101, 102}
				if scenario == "C" {
					wantVisited = append(wantVisited, 103)
				}
				if !slices.Equal(visited, wantVisited) {
					t.Fatal("CAST must visit inner rows in forward order and stop at failure", visited, wantVisited)
				}
			})
		}
	}
}

func TestBBSPageClassnameRowsNullIDs20261108(t *testing.T) {
	ordered := bbsPageClassnameFixture20261108()
	for i := range ordered {
		ordered[i].classID = sql.NullString{String: "ignored-noncanonical"}
	}
	var visited []int64
	got, err := bbsListClassnamePageRows(ordered, 4, 2, func(row bbsPageClassnameRow20261108) sql.NullString {
		visited = append(visited, row.rowID)
		return row.classID
	})
	if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), []int64{103, 104}) ||
		!slices.Equal(visited, []int64{101, 102, 103, 104}) {
		t.Fatal("NULL IDs must not fail or suppress inner callbacks", got, visited, err)
	}
}

func TestBBSPageClassnameRowsNoProjection20261108(t *testing.T) {
	ordered := bbsPageClassnameFixture20261108()
	for i := range ordered {
		ordered[i].classID = sql.NullString{String: "10000000000000000", Valid: true}
	}
	before := slices.Clone(ordered)
	got, err := bbsListClassnamePageRows(ordered, 4, 2, nil)
	if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), []int64{103, 104}) || !slices.Equal(before, ordered) {
		t.Fatal("without classname projection there is no CAST16 evaluation", got, err)
	}
}

func TestBBSPageClassnameRowsZeroTOP20261108(t *testing.T) {
	for _, tc := range []struct {
		name        string
		first, last int32
	}{
		{"inner-zero", 0, 2}, {"middle-zero", 4, 0}, {"both-zero", 0, 0},
		{"inner-zero-large-last", 0, 2147483647},
		{"middle-zero-large-first", 2147483647, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ordered := bbsPageClassnameFixture20261108()
			ordered[0].classID = sql.NullString{String: "10000000000000000", Valid: true}
			calls := 0
			got, err := bbsListClassnamePageRows(ordered, tc.first, tc.last, func(row bbsPageClassnameRow20261108) sql.NullString {
				calls++
				return row.classID
			})
			if err != nil || len(got) != 0 || calls != 0 {
				t.Fatal("either TOP0 must have no CAST candidates", got, calls, err)
			}
		})
	}
}

func TestBBSPageClassnameRowsNegativeWindows20261108(t *testing.T) {
	for _, tc := range [][2]int32{{-1, 2}, {4, -1}, {-1, -1}, {-1, 0}, {0, -1}, {-2147483648, 1}} {
		for _, projected := range []bool{false, true} {
			calls := 0
			var callback func(bbsPageClassnameRow20261108) sql.NullString
			if projected {
				callback = func(row bbsPageClassnameRow20261108) sql.NullString {
					calls++
					return row.classID
				}
			}
			got, err := bbsListClassnamePageRows(bbsPageClassnameFixture20261108(), tc[0], tc[1], callback)
			if !errors.Is(err, ErrWAPBBSListStoragePending) || len(got) != 0 || calls != 0 {
				t.Fatal("negative inputs must stay Pending before zero/projection shortcuts", tc, projected, got, calls, err)
			}
		}
	}
}

func TestBBSPageClassnameRowsCallerWindows20261108(t *testing.T) {
	for _, tc := range []struct {
		name                string
		count               int
		first, last         int32
		wantRows, wantCalls []int64
	}{
		{"ordinary-second-page", 4, 4, 2, []int64{103, 104}, []int64{101, 102, 103, 104}},
		{"last-greater-than-first", 4, 2, 4, []int64{101, 102}, []int64{101, 102}},
		{"fewer-rows-than-first", 2, 4, 2, []int64{101, 102}, []int64{101, 102}},
		{"last-greater-than-available", 2, 4, 7, []int64{101, 102}, []int64{101, 102}},
		{"single-tail", 4, 4, 1, []int64{104}, []int64{101, 102, 103, 104}},
		{"empty-source", 0, 4, 2, nil, nil},
		{"maximum-checked-window", 4, 2147483647, 2147483647, []int64{101, 102, 103, 104}, []int64{101, 102, 103, 104}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ordered := bbsPageClassnameFixture20261108()[:tc.count]
			var visited []int64
			got, err := bbsListClassnamePageRows(ordered, tc.first, tc.last, func(row bbsPageClassnameRow20261108) sql.NullString {
				visited = append(visited, row.rowID)
				return row.classID
			})
			if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), tc.wantRows) || !slices.Equal(visited, tc.wantCalls) {
				t.Fatal("caller windows must not become OFFSET or a repaired total", got, visited, err)
			}
		})
	}
	for _, tc := range []struct {
		name                string
		total, size, index  int32
		wantFirst, wantLast int32
		wantRows            []int64
	}{
		{"stale-small-total", 3, 2, 2, 4, 1, []int64{104}},
		{"stale-large-total", 50, 2, 2, 4, 2, []int64{103, 104}},
		{"stale-total-one", 1, 10, 1, 10, 1, []int64{104}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, last, err := bbsListPageWindow(tc.total, tc.size, tc.index)
			if err != nil || first != tc.wantFirst || last != tc.wantLast {
				t.Fatal("original checked caller-total arithmetic changed", first, last, err)
			}
			got, err := bbsListClassnamePageRows(bbsPageClassnameFixture20261108(), first, last, nil)
			if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), tc.wantRows) {
				t.Fatal("actual rows must not repair stale supplied total", got, err)
			}
		})
	}
}

func TestBBSPageClassnameRowsInvalidInnerID20261108(t *testing.T) {
	for _, value := range []string{"", "01", "9223372036854775808"} {
		ordered := bbsPageClassnameFixture20261108()
		ordered[1].classID = sql.NullString{String: value, Valid: true}
		var visited []int64
		got, err := bbsListClassnamePageRows(ordered, 4, 2, func(row bbsPageClassnameRow20261108) sql.NullString {
			visited = append(visited, row.rowID)
			return row.classID
		})
		if !errors.Is(err, ErrWAPBBSListStoragePending) || len(got) != 0 || !slices.Equal(visited, []int64{101, 102}) {
			t.Fatal("invalid storage text in discarded inner row must remain Pending", value, got, visited, err)
		}
	}
	ordered := bbsPageClassnameFixture20261108()
	ordered = append(ordered, bbsPageClassnameRow20261108{rowID: 105, classID: sql.NullString{String: "invalid", Valid: true}})
	got, err := bbsListClassnamePageRows(ordered, 4, 2, func(row bbsPageClassnameRow20261108) sql.NullString {
		if row.rowID == 105 {
			t.Fatal("callback reached storage text outside inner TOP4")
		}
		return row.classID
	})
	if err != nil || !slices.Equal(bbsPageClassnameIDs20261108(got), []int64{103, 104}) {
		t.Fatal("invalid outside-inner storage must not pollute the selected page", got, err)
	}
}

func TestBBSPageClassnameRowsPreservesGenericForwardOrder20261108(t *testing.T) {
	ordered := []int{9, 7, 5, 3, 1}
	before := slices.Clone(ordered)
	var visited []int
	got, err := bbsListClassnamePageRows(ordered, 4, 2, func(row int) sql.NullString {
		visited = append(visited, row)
		return sql.NullString{String: "1", Valid: true}
	})
	if err != nil || !reflect.DeepEqual(got, []int{5, 3}) || !slices.Equal(visited, []int{9, 7, 5, 3}) || !slices.Equal(ordered, before) {
		t.Fatal("helper must preserve supplied forward sequence, not sort or reverse it", got, visited, err)
	}
}
