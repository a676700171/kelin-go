package repository

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSSearchFalseOriginalPlans(t *testing.T) {
	cases, _ := bbsSearchFalseOriginalFixture(t)
	matched, diagnostic := 0, 0
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Diagnostic && !bbsSearchFalseAdjacentANDCase(tc) {
				diagnostic++
				return
			}
			input := bbsOriginalQuery(t, tc.Input)
			var plan wapBBSListPlan
			var err error
			if tc.Kind == "count" {
				source := legacy.TextFromString("select count(id) FROM wap_bbs  where ")
				plan, err = planWAPBBSListCount(append(source, input.Where...))
			} else {
				plan, err = planWAPBBSListPage(input)
			}
			if errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("non-diagnostic original fixed-false case lost planner support", err)
			}
			if tc.Expected.SQLNumber != nil {
				var sqlErr *WAPBBSListSQLError
				if !errors.As(err, &sqlErr) || sqlErr.Number != *tc.Expected.SQLNumber {
					t.Fatal("original primary SQL number differs", err, *tc.Expected.SQLNumber)
				}
			} else if tc.Expected.Exception != nil {
				overflow := *tc.Expected.Exception == "System.OverflowException" || slices.Contains(tc.Expected.ExceptionChain, "System.OverflowException")
				if !overflow || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("original provider overflow classification differs", err)
				}
			} else {
				if err != nil || plan.query == "" {
					t.Fatal("original successful fixed-false case must retain a SQL plan", err)
				}
				if tc.Input.Where != nil && strings.Contains(*tc.Input.Where, "1=2") && !strings.Contains(plan.query, "1=2") {
					t.Fatal("fixed-false original predicate disappeared from actual SQL", plan.query)
				}
				if tc.Kind == "page" {
					limits, orders := 2, 3
					if slices.Contains(plan.columns, "classname") {
						limits, orders = 1, 1
						first, last, windowErr := bbsListPageWindow(int32(input.TotalCount), int32(input.PageSize), int32(input.PageIndex))
						if windowErr != nil || plan.classPage == nil || plan.classPage.first != first || plan.classPage.last != last {
							t.Fatal("classname client window lost original caller arithmetic", plan, windowErr)
						}
					}
					if strings.Count(plan.query, "LIMIT ?") != limits || strings.Count(plan.query, "ORDER BY") != orders {
						t.Fatal("false predicate lost the SQL/client page windows", plan.query)
					}
				}
			}
			matched++
		})
	}
	if matched != 103 || diagnostic != 8 {
		t.Fatal("independent original 111-case planner accounting changed", matched, diagnostic)
	}
}
