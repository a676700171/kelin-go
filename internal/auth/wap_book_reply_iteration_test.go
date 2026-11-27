package auth

import (
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOrdinaryReplyOriginalDailyLimitAndParentIdentity(t *testing.T) {
	for _, current := range []int32{299, 300, 301} {
		t.Run(fmt.Sprint(current), func(t *testing.T) {
			s, p, probe := replyAddContractFixture(t)
			s.CheckBBSReCount = legacy.TextFromString("300")
			mapper := WAPCounterDatasetSteps(WAPCounterFormattingZhCN())
			owner := &struct{}{}
			queries := 0
			guard := WAPReplyGuardSteps{
				Connection: func() (any, error) { return owner, nil },
				ExecuteDataset: func(saved any, command int32, source legacy.Text) (*WAPCounterDataset, error) {
					queries++
					want := "select count(id) as n from [wap_bbsre] where devid='1000' and userid=7 and   DATEDIFF(dd, redate, GETDATE()) <1"
					if saved != owner || command != 1 || source.String() != want {
						t.Fatal("daily reply query owner/predicate changed", source.String())
					}
					return NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"n": &WAPCounterInt32{Value: current}}}}), nil
				},
				Tables: mapper.Tables, Table: mapper.Table, Rows: mapper.Rows,
				Count: mapper.Count, Row: mapper.Row, ToString: mapper.ToString,
				Cell: func(value any, name legacy.Text) (any, error) {
					if name.String() != "n" {
						t.Fatal("daily count read a different column", name.String())
					}
					return value.(*WAPCounterRow).Cells["n"], nil
				},
			}
			p.DailyCount = func(site, user, limit, kind legacy.Text) (bool, error) {
				probe.order = append(probe.order, "daily")
				if limit.String() != "300" || kind.String() != "bbsre" {
					t.Fatal("original limit/type bypassed", limit.String(), kind.String())
				}
				return CheckWAPUserBBSCount(site, user, limit, kind, guard)
			}
			lock := p.LockUser
			p.LockUser = func(site, user, class legacy.Text) (int64, error) {
				probe.order = append(probe.order, "lock")
				return lock(site, user, class)
			}
			add := p.Add
			p.Add = func(saved any, model *WAPBBSReplyModel) (int64, error) {
				_, err := add(saved, model)
				return 987654, err
			}
			if err := LoadWAPBookReplyAdd(s, p); err != nil {
				t.Fatal(err)
			}
			if queries != 1 || s.ID.String() != "101" || len(s.ERROR) != 0 {
				t.Fatal("daily query repeated or child identity replaced parent", queries, s.ID, s.ERROR)
			}
			if current >= 300 {
				if s.INFO.String() != "MAX" || probe.model != nil || probe.session != nil || s.Book.BookRe != 1 ||
					!reflect.DeepEqual(probe.order, []string{"daily", "visit", "showclass"}) {
					t.Fatal("daily limit bypassed or rejected reply wrote state", probe.order, s.INFO, s.Book.BookRe)
				}
				return
			}
			if s.INFO.String() != "OK" || probe.model == nil || probe.model.BookID != 101 || s.Book.BookRe != 2 ||
				!reflect.DeepEqual(probe.order, []string{"daily", "lock", "insert", "post", "user", "cache", "visit", "showclass"}) {
				t.Fatal("allowed ordinary reply sequence/parent changed", probe.order, s.INFO, s.Book.BookRe)
			}
		})
	}
}
