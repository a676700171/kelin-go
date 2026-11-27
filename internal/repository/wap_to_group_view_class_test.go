package repository

import (
	"context"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func toGroupViewClassTestParameters(t *testing.T, size, page, total int64) []*auth.WAPToGroupViewClassParameter {
	t.Helper()
	var result []*auth.WAPToGroupViewClassParameter
	_, err := auth.WAPToGroupViewClassGetListVo(size, page, legacy.TextFromString(" userid=1000 and allowuser is not null and allowuser<>''  and '|'+allowuser+'|' like '%|7|%'"), legacy.TextFromString("*"), legacy.TextFromString("classid"), total, 1, auth.WAPToGroupViewClassDALSteps{
		Connection: func() (any, error) { return nil, nil },
		ExecuteDataset: func(_ any, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
			result = parameters
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestWAPToGroupViewClassSavedBLLAndControlledLeaves(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return c, nil }}
	b, err := r.NewClassBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return decoy, nil }
	_, _ = r.NewClassBLL(context.Background(), legacy.TextFromString("later"))
	where := legacy.TextFromString(" userid=1000 and allowuser is not null and allowuser<>'' ")
	count, err := b.ToGroupViewGetListCountControlled(where, auth.WAPToGroupViewClassDALSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		ExecuteScalar: func(owner any, command int32, source legacy.Text) (any, error) {
			if owner != c || command != 1 || source.String() != auth.WAPToGroupViewClassCountSQL+" where "+where.String() {
				t.Fatal(owner, command, source)
			}
			return &auth.WAPCounterInt32{Value: 4}, nil
		},
	})
	if err != nil || count != 4 || resolves != 1 || r.LastClassInstance().String() != "later" {
		t.Fatal(count, err, resolves)
	}
	list, err := b.ToGroupViewGetListVoControlled(10, 1, where, legacy.TextFromString("*"), legacy.TextFromString("classid"), 4, 1, auth.WAPToGroupViewClassDALSteps{
		ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
			if owner != c || parameters[0].Value.(legacy.Text).String() != "ClassSystypeView" {
				t.Fatal(owner, parameters)
			}
			return auth.NewWAPCounterDataset(nil), nil
		},
	})
	if err != nil || list != nil {
		t.Fatal(list, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPToGroupViewClassDefaultAdapterVerifiedReads(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	b := &WAPClassBLL{connection: c, ctx: context.Background()}
	where := legacy.TextFromString(" userid=1000 and allowuser is not null and allowuser<>'' ")
	toGroupViewExpectReadGuard(t, mock, false)
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassCountCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "allowUser"}).AddRow(int64(105), "7").AddRow(int64(104), "17"))
	if count, err := b.ToGroupViewGetListCount(where); count != 2 || err != nil {
		t.Fatal(count, err)
	}
	toGroupViewExpectReadGuard(t, mock, true)
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassListCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(toGroupViewClassColumns).AddRow(toGroupViewQueryRow(104, "17")...))
	if list, err := b.ToGroupViewGetListVo(10, 1, where, legacy.TextFromString("*"), legacy.TextFromString("classid"), 2, 1); err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].ClassID != 104 {
		t.Fatal(list, err)
	}
	toGroupViewExpectReadGuard(t, mock, false)
	mock.ExpectQuery(regexp.QuoteMeta(toGroupViewClassCountCandidatesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "allowUser"}).AddRow(int64(106), "unknown"))
	if count, err := b.ToGroupViewGetListCount(where); count != 0 || !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal("unknown storage must not become an empty result", count, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	unavailable := &WAPClassBLL{connection: &WAPBLLConnection{}, ctx: context.Background()}
	if _, err := unavailable.ToGroupViewGetListCount(where); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
		t.Fatal(err)
	}
	var nilBLL *WAPClassBLL
	if _, err := nilBLL.ToGroupViewGetListCount(where); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPToGroupViewClassProcedurePlanAndThreeTOP(t *testing.T) {
	parameters := toGroupViewClassTestParameters(t, 2, 2, 5)
	plan, err := planToGroupViewClassList(1, legacy.TextFromString(auth.WAPToGroupViewClassListSQL), parameters)
	if err != nil || plan.first != 4 || plan.last != 2 || plan.filter.site != 1000 || plan.filter.identity != "7" || plan.filter.all {
		t.Fatal(plan, err)
	}
	// class count includes an orphan: page two repeats the last joined rows instead of offsetting them away.
	if got := toGroupViewClassWindow([]int{30, 20, 10}, plan.first, plan.last); !slices.Equal(got, []int{20, 10}) {
		t.Fatal(got)
	}
	parameters = toGroupViewClassTestParameters(t, 2, 3, 5)
	plan, err = planToGroupViewClassList(1, legacy.TextFromString(auth.WAPToGroupViewClassListSQL), parameters)
	if err != nil || plan.last != 1 || !slices.Equal(toGroupViewClassWindow([]int{30, 20, 10}, plan.first, plan.last), []int{10}) {
		t.Fatal(plan, err)
	}
	parameters = toGroupViewClassTestParameters(t, 10, 0, 0)
	plan, err = planToGroupViewClassList(1, legacy.TextFromString(auth.WAPToGroupViewClassListSQL), parameters)
	if err != nil || len(toGroupViewClassWindow([]int{7}, plan.first, plan.last)) != 0 {
		t.Fatal(plan, err)
	}
	for _, values := range [][3]int64{{math.MaxInt32, 2, 0}, {10, -1, 10}, {10, 2, 1}, {math.MaxInt32 + 1, 1, 3}} {
		parameters := toGroupViewClassTestParameters(t, values[0], values[1], values[2])
		if _, err := planToGroupViewClassList(1, legacy.TextFromString(auth.WAPToGroupViewClassListSQL), parameters); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(values, err)
		}
	}
}

func TestWAPToGroupViewClassFiniteWhereAndAllowUserCandidate(t *testing.T) {
	base := " userid= +001000  and allowuser is not null and allowuser<>'' "
	filter, err := planToGroupViewClassWhere(legacy.TextFromString(base + " and '|'+allowuser+'|' like '%|-7|%'"))
	if err != nil || filter.site != 1000 || filter.identity != "-7" {
		t.Fatal(filter, err)
	}
	for value, want := range map[string]bool{"-7": true, "3|-7|4": true, " -7 ": false, "-07": false, "": false, "   ": false} {
		got, err := toGroupViewClassAllowUserCandidate(value, filter)
		if err != nil || got != want {
			t.Fatal(value, got, err)
		}
	}
	for _, value := range []string{"\uff17", "unknown", "7\n", strings.Repeat("7", 501)} {
		if _, err := toGroupViewClassAllowUserCandidate(value, filter); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(value, err)
		}
	}
	for _, where := range []string{base + " and '|'+allowuser+'|' like '%|+7|%'", base + " and '|'+allowuser+'|' like '%|007|%'", base + " OR 1=1", "userid=1000"} {
		if _, err := planToGroupViewClassWhere(legacy.TextFromString(where)); !errors.Is(err, auth.ErrWAPToGroupViewClassPending) {
			t.Fatal(where, err)
		}
	}
	if strings.Contains(toGroupViewClassCountCandidatesSQL, "JOIN") || !strings.Contains(toGroupViewClassListCandidatesSQL, "INNER JOIN systype") || !strings.Contains(toGroupViewClassListCandidatesSQL, "ORDER BY c.classid DESC,c.HangBiaoShi ASC") {
		t.Fatal("count/view/order shape changed")
	}
}
