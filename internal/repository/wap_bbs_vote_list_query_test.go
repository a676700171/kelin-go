package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func voteListTestParameters(t *testing.T, total int64, size, index int32, direction int32, where string) []*auth.WAPBBSVoteParameter {
	t.Helper()
	var parameters []*auth.WAPBBSVoteParameter
	text := legacy.TextFromString
	_, err := auth.WAPBBSVoteGetListVo(size, index, text(where), text("*"), text("vid"), total, direction, auth.WAPBBSVoteListSteps{
		Connection: func() (any, error) { return nil, nil },
		ExecuteDataset: func(_ any, command int32, source legacy.Text, p []*auth.WAPBBSVoteParameter) (*auth.WAPCounterDataset, error) {
			if command != 1 || source.String() != auth.WAPBBSVoteListCommand {
				t.Fatal("pure original vote command changed")
			}
			parameters = p
			return nil, nil
		},
	})
	if err != nil || len(parameters) != 10 {
		t.Fatal("original vote parameter construction failed", err)
	}
	return parameters
}

func voteListTestRow(vid int64) []driver.Value {
	return []driver.Value{vid, int64(1000), int64(101), "title <raw>", int64(7), int64(77), int32(-3), "ignored whoVote"}
}

func TestWAPBBSVoteListPlanOriginalWindowsAndBoxedTypes(t *testing.T) {
	for _, tc := range []struct {
		total                    int64
		size, index, first, last int32
	}{
		{100, 100, 1, 100, 100}, {3, 10, 1, 10, 3}, {100, 3, 2, 6, 3}, {4, 3, 2, 6, 1}, {0, 10, 1, 10, 0}, {0, 0, 1, 0, 0}, {10, 3, 0, 0, 3},
	} {
		for _, direction := range []int32{0, 1, -1, math.MaxInt32} {
			p := voteListTestParameters(t, tc.total, tc.size, tc.index, direction, " siteid=1000 and id=101")
			plan, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
			order := " ORDER BY `vid` ASC,`HangBiaoShi` ASC"
			if direction != 0 {
				order = " ORDER BY `vid` DESC,`HangBiaoShi` ASC"
			}
			if err != nil || plan.first != tc.first || plan.last != tc.last || plan.descending != (direction != 0) || !strings.HasSuffix(plan.query, order) || !reflect.DeepEqual(plan.args, []any{"1000", "101"}) {
				t.Fatal("vote original windows/order/binding changed", plan, err)
			}
			for _, forbidden := range []string{"LIMIT", "OFFSET", "COUNT(", "UPDATE", "INSERT"} {
				if strings.Contains(plan.query, forbidden) {
					t.Fatal("vote planner repaired total or added write", plan.query)
				}
			}
			if strings.Contains(plan.query, " AND 1=0") != (tc.first == 0 || tc.last == 0) {
				t.Fatal("TOP zero changed", plan.query)
			}
			if !strings.Contains(plan.query, "`whoVote` AS `whoVote`") {
				t.Fatal("original physical whoVote name lost", plan.query)
			}
		}
	}
	p := voteListTestParameters(t, 10, 10, 1, 0, " SiTeId=+01000 AND Id=-101 ")
	p[1].Value = legacy.Text{}
	plan, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
	if err != nil || !reflect.DeepEqual(plan.args, []any{"1000", "-101"}) {
		t.Fatal("original empty projection/signed numeric domain changed", plan, err)
	}
	for _, index := range []int{4, 5, 6} {
		p := voteListTestParameters(t, 10, 10, 1, 0, " siteid=1000 and id=101")
		if index == 4 {
			p[index].Value = int32(10)
		} else {
			p[index].Value = int64(10)
		}
		if _, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
			t.Fatal("vote boxed type was normalized", index, err)
		}
	}
}

func TestWAPBBSVoteListPlanExplicitUnsupportedDomainsAndArithmetic(t *testing.T) {
	for _, where := range []string{"siteid=1000", "siteid=1000 and id=101 OR 1=1", "siteid=1000 and id='101'", "siteid=1000 and id=9223372036854775808", "siteid=1000 and id=1.5", "siteid=1000 and id=101; SELECT 1"} {
		p := voteListTestParameters(t, 10, 10, 1, 0, where)
		if _, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
			t.Fatal("unwitnessed vote WHERE became a successful query", where, err)
		}
	}
	for _, tc := range []struct {
		index int
		value any
	}{{0, legacy.TextFromString("wap_bbs")}, {1, legacy.TextFromString("vid")}, {2, legacy.TextFromString("HangBiaoShi")}, {3, legacy.TextFromString("vid")}, {7, int32(1)}, {8, int64(0)}, {9, legacy.Text(nil)}, {9, legacy.TextFromString(strings.Repeat(" ", 1001))}} {
		p := voteListTestParameters(t, 10, 10, 1, 0, " siteid=1000 and id=101")
		p[tc.index].Value = tc.value
		if _, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
			t.Fatal("unwitnessed vote procedure domain accepted", tc.index, err)
		}
	}
	p := voteListTestParameters(t, math.MaxInt64, 1, 1, 0, " siteid=1000 and id=101")
	_, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
	var binding *WAPBBSListParameterError
	if !errors.As(err, &binding) || binding.Parameter != "@TotalCount" || !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("original TotalCount SQL Int conversion changed", err)
	}
	for _, tc := range []struct {
		total       int64
		size, index int32
		number      int
	}{{math.MaxInt32, math.MaxInt32, 2, 8115}, {-1, math.MaxInt32, 1, 8115}, {1, 1, 3, 102}} {
		p := voteListTestParameters(t, tc.total, tc.size, tc.index, 0, " siteid=1000 and id=101")
		_, err := planWAPBBSVoteList(1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
		var native *WAPBBSListSQLError
		if !errors.As(err, &native) || int(native.Number) != tc.number {
			t.Fatal("original checked procedure arithmetic changed", tc, err)
		}
	}
}

func TestWAPBBSVoteListQueryOriginalWindowsAndSelectedOnlyBoxing(t *testing.T) {
	for _, tc := range []struct {
		name        string
		total       int64
		size, index int32
		direction   int32
		want        []int64
	}{
		{"ascending-page2", 100, 3, 2, 0, []int64{4, 5, 6}},
		{"descending-page2", 100, 3, 2, 1, []int64{5, 4, 3}},
		{"stale-total-low", 4, 3, 2, 0, []int64{6}},
		{"stale-total-high-last-page", 100, 3, 3, 0, []int64{6, 7, 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := sqlmock.NewRows(wapBBSVoteColumns)
			for i := int64(1); i <= 8; i++ {
				vid := i
				if tc.direction != 0 {
					vid = 9 - i
				}
				row := voteListTestRow(vid)
				selected := false
				for _, want := range tc.want {
					selected = selected || want == vid
				}
				if !selected {
					row[4] = "bad-not-selected"
					row[6] = "2147483648"
				}
				rows.AddRow(row...)
			}
			mock.ExpectQuery("^SELECT .* FROM `wap_bbs_vote` WHERE").WithArgs("1000", "101").WillReturnRows(rows)
			c := &WAPBLLConnection{CommandDB: db}
			p := voteListTestParameters(t, tc.total, tc.size, tc.index, tc.direction, " siteid=1000 and id=101")
			data, err := c.QueryWAPBBSVoteList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
			if err != nil {
				t.Fatal(err)
			}
			models, err := auth.MapWAPBBSVoteListDataset(data, auth.WAPBBSVoteDatasetOptions{Formatting: auth.WAPBBSVoteFormattingZhCN()})
			if err != nil || models == nil || len(models.Rows) != len(tc.want) {
				t.Fatal("vote selection mapped unselected candidate", models, err)
			}
			for i, model := range models.Rows {
				if model.VID != tc.want[i] || model.VoteClick != 7 || model.VoteWho != 0 || model.HangBiaoShi != 0 || model.WhoVote != nil {
					t.Fatal("original vote mapped order/defaults changed", model)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPBBSVoteListQueryNativeNullAndMissingTableNeverBecomeEmptySuccess(t *testing.T) {
	for _, required := range []int{1, 2, 4} {
		t.Run(wapBBSVoteColumns[required], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			first, second := voteListTestRow(1), voteListTestRow(2)
			second[required] = nil
			mock.ExpectQuery("^SELECT ").WillReturnRows(sqlmock.NewRows(wapBBSVoteColumns).AddRow(first...).AddRow(second...))
			c := &WAPBLLConnection{CommandDB: db}
			p := voteListTestParameters(t, 100, 100, 1, 0, " siteid=1000 and id=101")
			data, err := c.QueryWAPBBSVoteList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
			if err != nil {
				t.Fatal(err)
			}
			var held *auth.WAPBBSVoteList
			var partial *auth.WAPBBSVoteModel
			list, err := auth.MapWAPBBSVoteListDataset(data, auth.WAPBBSVoteDatasetOptions{Formatting: auth.WAPBBSVoteFormattingZhCN(), Observe: func(e *auth.WAPBBSVoteEvent) error {
				if e.List != nil {
					held = e.List
				}
				if e.Model != nil {
					partial = e.Model
				}
				return nil
			}})
			if list != nil || !errors.Is(err, legacy.ErrCLRFormat) || held == nil || len(held.Rows) != 1 || partial == nil || partial.VID != 2 {
				t.Fatal("required DBNull lost original partial mapper failure", list, held, partial, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, code := range []uint16{1146, 1054} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		native := &mysql.MySQLError{Number: code, Message: "fixture missing import"}
		mock.ExpectQuery("^SELECT ").WillReturnError(native)
		c := &WAPBLLConnection{CommandDB: db}
		p := voteListTestParameters(t, 100, 100, 1, 0, " siteid=1000 and id=101")
		data, err := c.QueryWAPBBSVoteList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
		if data != nil || !errors.Is(err, ErrWAPBBSVoteStoragePending) || !errors.Is(err, native) {
			t.Fatal("missing import became original empty success or lost native cause", data, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestWAPBBSVoteListCellOriginalBoxedRangesAndUnicode(t *testing.T) {
	for _, column := range []string{"vid", "siteid", "id", "voteClick", "voteWho"} {
		cell, err := bbsVoteListCell(column, sql.NullString{String: "9223372036854775807", Valid: true})
		if err != nil || cell.(*auth.WAPCountInt64).Value != math.MaxInt64 {
			t.Fatal("original BIGINT box changed", column, cell, err)
		}
	}
	cell, err := bbsVoteListCell("HangBiaoShi", sql.NullString{String: "-2147483648", Valid: true})
	if err != nil || cell.(*auth.WAPCounterInt32).Value != math.MinInt32 {
		t.Fatal("original INT box changed", cell, err)
	}
	for _, column := range wapBBSVoteColumns {
		cell, err := bbsVoteListCell(column, sql.NullString{})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := cell.(*auth.WAPCountDBNull); !ok {
			t.Fatal("SQL NULL changed", column, cell)
		}
	}
	for _, tc := range []struct{ column, value string }{{"HangBiaoShi", "2147483648"}, {"vid", "9223372036854775808"}, {"id", "+1"}, {"voteClick", "01"}, {"voteTitle", string([]byte{0xff})}, {"whoVote", string([]byte{0xff})}, {"voteTitle", strings.Repeat("x", 2001)}} {
		if _, err := bbsVoteListCell(tc.column, sql.NullString{String: tc.value, Valid: true}); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
			t.Fatal("invalid local storage was normalized", tc.column, err)
		}
	}
	for _, column := range []string{"voteTitle", "whoVote"} {
		cell, err := bbsVoteListCell(column, sql.NullString{String: "<raw>\U0001f600\x00", Valid: true})
		if err != nil || !reflect.DeepEqual(cell.(*auth.WAPCountString).Value, legacy.TextFromString("<raw>\U0001f600\x00")) {
			t.Fatal("original UTF16 text changed", cell, err)
		}
	}
}

func TestWAPBBSVoteListQueryEmptyDriverFailureAndOpenOrdering(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	p := voteListTestParameters(t, 0, 100, 1, 0, " siteid=1000 and id=101")
	mock.ExpectQuery(" AND 1=0 ORDER BY").WillReturnRows(sqlmock.NewRows(wapBBSVoteColumns))
	data, err := c.QueryWAPBBSVoteList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p)
	if err != nil {
		t.Fatal(err)
	}
	list, err := auth.MapWAPBBSVoteListDataset(data, auth.WAPBBSVoteDatasetOptions{})
	if err != nil || list != nil {
		t.Fatal("true empty SELECT stopped being original null list", list, err)
	}
	stop := errors.New("dataset driver failure")
	mock.ExpectQuery("^SELECT ").WillReturnError(stop)
	if _, err := c.QueryWAPBBSVoteList(context.Background(), 1, legacy.TextFromString(auth.WAPBBSVoteListCommand), p); err != stop {
		t.Fatal("driver failure swallowed", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := c.QueryWAPBBSVoteList(context.Background(), 99, nil, nil); err == nil || errors.Is(err, ErrWAPBBSVoteStoragePending) {
		t.Fatal("planner validation preceded original Open error", err)
	}
	for _, cells := range [][][]sql.NullString{{{{String: "1", Valid: true}}}, {{{String: "2", Valid: true}, {}, {}, {}, {}, {}, {}, {}}, {{String: "1", Valid: true}, {}, {}, {}, {}, {}, {}, {}}}} {
		if _, err := bbsVoteSelectedDataset(wapBBSVoteListPlan{first: 100, last: 100}, cells); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
			t.Fatal("invalid projection/native unique vid order accepted", err)
		}
	}
}

func TestWAPBBSVoteListCandidateVIDWitnessAndMapperUnmappedNulls(t *testing.T) {
	row := func(vid string, valid bool) []sql.NullString {
		return []sql.NullString{{String: vid, Valid: valid}, {String: "1000", Valid: true}, {String: "101", Valid: true}, {}, {String: "7", Valid: true}, {}, {}, {}}
	}
	for _, tc := range []struct {
		name string
		desc bool
		rows [][]sql.NullString
	}{
		{"null-vid", false, [][]sql.NullString{row("", false)}},
		{"noncanonical-vid", false, [][]sql.NullString{row("01", true)}},
		{"vid-outside-bigint", false, [][]sql.NullString{row("9223372036854775808", true)}},
		{"duplicate-vid", false, [][]sql.NullString{row("1", true), row("1", true)}},
		{"wrong-ascending", false, [][]sql.NullString{row("2", true), row("1", true)}},
		{"wrong-descending", true, [][]sql.NullString{row("1", true), row("2", true)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := bbsVoteSelectedDataset(wapBBSVoteListPlan{first: 100, last: 100, descending: tc.desc}, tc.rows); !errors.Is(err, ErrWAPBBSVoteStoragePending) {
				t.Fatal("unwitnessed local primary-key ordering was normalized", err)
			}
		})
	}
	data, err := bbsVoteSelectedDataset(wapBBSVoteListPlan{first: 100, last: 100}, [][]sql.NullString{row("1", true)})
	if err != nil {
		t.Fatal(err)
	}
	models, err := auth.MapWAPBBSVoteListDataset(data, auth.WAPBBSVoteDatasetOptions{Formatting: auth.WAPBBSVoteFormattingZhCN()})
	if err != nil || models == nil || len(models.Rows) != 1 || models.Rows[0].VoteTitle == nil || len(models.Rows[0].VoteTitle) != 0 || models.Rows[0].VoteWho != 0 || models.Rows[0].HangBiaoShi != 0 || models.Rows[0].WhoVote != nil {
		t.Fatal("nullable title/unmapped numeric or whoVote columns changed original mapper", models, err)
	}
}
