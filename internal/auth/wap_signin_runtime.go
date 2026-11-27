package auth

import (
	"math"

	"kelin-go/internal/legacy"
)

// A Signin DAL inherits PageWap's constructor state, not WapIndex's fields.
// The original constructor subscribes Load; constructing this DAL does not
// raise that event or run any request, membership or visitor lifecycle.
func NewWAPSigninDALPageState() *WAPLoadBodyState { return newWAPBaseState() }

type wapSigninRowsEnumerator struct {
	rows  []*WAPCounterRow
	index int
}

func (e *wapSigninRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows), nil
}

func (e *wapSigninRowsEnumerator) Current() (any, error) {
	if e.index < 0 || e.index >= len(e.rows) {
		return nil, ErrWAPSigninListMapperPending
	}
	return e.rows[e.index], nil
}

// DataRowTreeEnumerator.Dispose has an empty body. The dataset has already
// been fully materialized and the normal mapper does not mutate its rows.
func (*wapSigninRowsEnumerator) Dispose() error { return nil }

// This is the explicitly selected zh-CN/CLR2 data profile, not ambient-culture
// inference or a replacement for the caller's original page dependencies.
func WAPSigninListOptionsZhCN() WAPSigninListQueryOptions {
	return WAPSigninListQueryOptions{
		TrimEmpty: WAPSigninCLR2TrimEmpty,
		TopText:   legacy.FormatCLRMembershipInt64ZhCN,
		ScalarText: func(value any) (legacy.Text, error) {
			box, ok := value.(*WAPCounterInt32)
			if !ok || box == nil {
				return nil, ErrWAPSigninListQueryPending
			}
			return legacy.FormatCLRVisitInt32ZhCN(box.Value)
		},
		ParseInt32: func(text legacy.Text) (int32, error) {
			value, err := legacy.ParseCLRInt64ZhCN(text)
			if err != nil {
				return 0, err
			}
			if value < math.MinInt32 || value > math.MaxInt32 {
				return 0, legacy.ErrCLROverflow
			}
			return int32(value), nil
		},
		Dataset: WAPSigninListDatasetOptions{
			Formatting: WAPCounterFormattingZhCN(),
			GetEnumerator: func(rows *WAPCounterRows) (WAPSigninListEnumerator, error) {
				if rows == nil {
					return nil, legacy.ErrCLRNullString
				}
				return &wapSigninRowsEnumerator{rows: rows.Values, index: -1}, nil
			},
		},
	}
}
