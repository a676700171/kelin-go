package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func newWAPBookViewBodyTestState(t *testing.T) *WAPBookViewState {
	t.Helper()
	s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("0"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWAPBookViewPurchaseCommandsAndFailureOrder(t *testing.T) {
	for _, rmb := range []bool{false, true} {
		for _, hidden := range []bool{false, true} {
			for fail := 0; fail <= 5; fail++ {
				s := newWAPBookViewBodyTestState(t)
				s.SiteID, s.UserID, s.ID = legacy.TextFromString("1000"), legacy.TextFromString("23"), legacy.TextFromString("101")
				s.Book = NewWAPBBSModel()
				s.Book.ID, s.Book.ViewMoney, s.Book.BookPub = 901, 5, legacy.TextFromString("99")
				buyer := NewWAPUserModel()
				buyer.UserID, buyer.Nickname = 23, legacy.TextFromString("buyer")
				s.User, s.BLL = buyer, &struct{}{}
				writes, completions, resumed, clocks := []string{}, []int64{}, 0, 0
				failure := errors.New("controlled purchase failure")
				p := WAPBookViewPurchaseSteps{
					UpdateSQL: func(main any, sql legacy.Text) (int64, error) {
						if main != s.BLL {
							t.Fatal("lost original main receiver")
						}
						writes = append(writes, sql.String())
						if fail != 0 && len(writes) == fail {
							return 0, failure
						}
						return 0, nil // Original ignores zero affected rows.
					},
					FormatNow: func(format legacy.Text) (legacy.Text, error) {
						clocks++
						if !textEqual(format, "yyyyMMddhhmmss") || len(writes) != 3 {
							t.Fatal("clock moved before three original commands")
						}
						return legacy.TextFromString("20261101120102"), nil
					},
				}
				p.Charge.AfterOperation = func(e *WAPBookViewEvent) error {
					if e.Stage == "write-sql" {
						completions = append(completions, e.Value.(int64))
					}
					return nil
				}
				next := WAPBookViewPurchaseContinuation{
					FirstSQL: legacy.TextFromString("first-fcount"), FirstBLL: s.BLL, TextPrice: legacy.TextFromString("05"), RMB: rmb, Hidden: hidden,
					CompleteFirst: func(rows int64) error { completions = append(completions, rows); return nil },
					Resume:        func() error { resumed++; return nil },
				}
				err := LoadWAPBookViewPurchase(s, nil, nil, next, p)
				wantWrites, wantCompletions := 5, 5
				if fail != 0 {
					wantWrites, wantCompletions = fail, fail-1
					if !errors.Is(err, failure) || resumed != 0 {
						t.Fatal("failure resumed or rolled through later commands", rmb, hidden, fail, err)
					}
				} else if err != nil || resumed != 1 {
					t.Fatal("complete purchase did not resume once", err)
				}
				if len(writes) != wantWrites || len(completions) != wantCompletions {
					t.Fatal("independent write failure/completion order changed", fail, writes, completions)
				}
				if clocks != 0 && (!rmb || fail > 0 && fail <= 3) || rmb && (fail == 0 || fail >= 4) && clocks != 1 {
					t.Fatal("original clock invocation count changed", clocks)
				}
				if len(writes) >= 2 {
					price := "5"
					if hidden {
						price = "05"
					}
					if !strings.Contains(writes[1], "-"+price+" where userid=23") {
						t.Fatal("price text or buyer ID was normalized differently", writes[1])
					}
				}
				if rmb && len(writes) == 5 {
					if !strings.Contains(writes[3], "20261101120102-23") || !strings.Contains(writes[4], "20261101120102-23") || !strings.Contains(writes[4], "ID901") {
						t.Fatal("RMB order identity used route ID or a second clock")
					}
					sign := "-5"
					if hidden {
						sign = "05"
					}
					if !strings.Contains(writes[4], "',"+sign+",") {
						t.Fatal("whole/hidden RMB income sign was unified", writes[4])
					}
				}
			}
		}
	}
}

func TestWAPBookViewPurchaseMissingDependenciesNeverWrites(t *testing.T) {
	s := newWAPBookViewBodyTestState(t)
	writes := 0
	base := WAPBookViewPurchaseSteps{UpdateSQL: func(any, legacy.Text) (int64, error) { writes++; return 1, nil }}
	for _, next := range []WAPBookViewPurchaseContinuation{
		{FirstBLL: &struct{}{}, Resume: func() error { return nil }},
		{FirstBLL: &struct{}{}, CompleteFirst: func(int64) error { return nil }},
		{FirstBLL: &struct{}{}, RMB: true, CompleteFirst: func(int64) error { return nil }, Resume: func() error { return nil }},
	} {
		if err := LoadWAPBookViewPurchase(s, nil, nil, next, base); !errors.Is(err, ErrWAPBookViewPending) {
			t.Fatal("missing purchase dependency not explicit pending", err)
		}
	}
	if writes != 0 {
		t.Fatal("missing later dependency partially wrote fcount")
	}
}

func TestWAPBookViewPurchaseReceiverLoadedBeforeSQLGetters(t *testing.T) {
	s := newWAPBookViewBodyTestState(t)
	s.User = NewWAPUserModel()
	s.Book = NewWAPBBSModel()
	first, second := &struct{ Name string }{"first"}, &struct{ Name string }{"second"}
	s.BLL = first
	receivers := []any{}
	p := WAPBookViewPurchaseSteps{UpdateSQL: func(main any, _ legacy.Text) (int64, error) { receivers = append(receivers, main); return 1, nil }}
	p.Charge.BookNumber = func(*WAPBBSModel, string) (int64, error) { s.BLL = second; return 5, nil }
	next := WAPBookViewPurchaseContinuation{FirstBLL: first, CompleteFirst: func(int64) error { return nil }, Resume: func() error { return nil }}
	if err := LoadWAPBookViewPurchase(s, nil, nil, next, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(receivers, []any{first, first, second, second, second}) {
		t.Fatal("receiver was reread after original SQL getter effects", receivers)
	}
}
