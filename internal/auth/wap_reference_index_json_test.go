package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceIndexJSONSelectionUsesExactFilteredValue(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}, legacy.TextFromString("JSON"), legacy.TextFromString(" json"), legacy.TextFromString("json "), legacy.TextFromString("json\x00")} {
		calls := 0
		handled, err := WriteWAPReferenceIndexJSON(nil, WAPReferenceIndexJSONSteps{RequestValue: func(name legacy.Text) (legacy.Text, error) {
			calls++
			if name.String() != "output" {
				t.Fatal(name)
			}
			return value, nil
		}})
		if handled || err != nil || calls != 1 {
			t.Fatal("non-JSON output touched the frame or rendering", handled, err, calls)
		}
	}
	want := errors.New("filter")
	if handled, err := WriteWAPReferenceIndexJSON(nil, WAPReferenceIndexJSONSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { return nil, want }}); handled || !errors.Is(err, want) {
		t.Fatal(handled, err)
	}
}

func TestWAPReferenceIndexJSONMutatesSharedRowsAndPreservesFailurePrefixes(t *testing.T) {
	x := legacy.TextFromString
	stages := []string{"request", "a-intro", "a-down", "a-row", "b-intro", "b-down", "b-row", "clear", "serialize", "write", "end"}
	for fail := -1; fail < len(stages); fail++ {
		t.Run(fmt.Sprintf("failure_%d", fail), func(t *testing.T) {
			a := &WAPClassModel{Introduce: x("a-intro"), DownTip: x("a-down"), RowRemark: x("a-row")}
			b := &WAPClassModel{Introduce: x("b-intro"), DownTip: x("b-down"), RowRemark: x("b-row")}
			rows := &WAPClassList{Rows: []*WAPClassModel{a, b}}
			s := &WAPLoadBodyState{Children: rows, WML: &WAPWMLContext{Ver: x("1")}}
			failure := errors.New("stage failure")
			var calls []string
			stage := func(name string) error {
				calls = append(calls, name)
				if len(calls)-1 == fail {
					return failure
				}
				return nil
			}
			p := WAPReferenceIndexJSONSteps{
				RequestValue: func(legacy.Text) (legacy.Text, error) { return x("json"), stage("request") },
				Convert: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					if w != s.WML {
						t.Fatal("copied WML")
					}
					return append(x("converted:"), v...), stage(v.String())
				},
				Clear: func() error { return stage("clear") },
				Serialize: func(got *WAPClassList) (legacy.Text, error) {
					if got != rows || got.Rows[0] != a || got.Rows[1] != b {
						t.Fatal("list or models were cloned")
					}
					return x("encoded"), stage("serialize")
				},
				Write: func(v legacy.Text) error {
					if v.String() != "encoded" {
						t.Fatal(v)
					}
					return stage("write")
				},
				End: func() error { return stage("end") },
			}
			handled, err := WriteWAPReferenceIndexJSON(s, p)
			count := len(stages)
			if fail >= 0 {
				count = fail + 1
			}
			if handled != (fail != 0) || !slices.Equal(calls, stages[:count]) || (fail >= 0 && !errors.Is(err, failure)) || (fail < 0 && err != nil) {
				t.Fatal(handled, err, calls)
			}
			for i, value := range []legacy.Text{a.Introduce, a.DownTip, a.RowRemark, b.Introduce, b.DownTip, b.RowRemark} {
				want := stages[i+1]
				if fail < 0 || fail > i+1 {
					want = "converted:" + want
				}
				if value.String() != want {
					t.Fatal("wrong completed mutation prefix", i, value, want)
				}
			}
		})
	}
}

func TestWAPReferenceIndexJSONRetainsSetterAcrossConvertButReloadsNextStatement(t *testing.T) {
	x := legacy.TextFromString
	old := &WAPClassModel{Introduce: x("old-intro"), DownTip: x("old-down"), RowRemark: x("old-row")}
	next := &WAPClassModel{Introduce: x("next-intro"), DownTip: x("next-down"), RowRemark: x("next-row")}
	rows := &WAPClassList{Rows: []*WAPClassModel{old}}
	s := &WAPLoadBodyState{Children: rows}
	var converted []string
	ending := errors.New("end")
	_, err := WriteWAPReferenceIndexJSON(s, WAPReferenceIndexJSONSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return x("json"), nil },
		Convert: func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) {
			converted = append(converted, v.String())
			rows.Rows[0] = next
			return append(x("C:"), v...), nil
		},
		Clear: func() error { s.Children = nil; return nil },
		Serialize: func(got *WAPClassList) (legacy.Text, error) {
			if got != nil {
				t.Fatal("serialization captured list before Clear")
			}
			return x("null"), nil
		},
		Write: func(legacy.Text) error { return nil }, End: func() error { return ending },
	})
	if !errors.Is(err, ending) || !slices.Equal(converted, []string{"old-intro", "next-down", "next-row"}) || old.Introduce.String() != "C:old-intro" || old.DownTip.String() != "old-down" || next.Introduce.String() != "next-intro" || next.DownTip.String() != "C:next-down" || next.RowRemark.String() != "C:next-row" {
		t.Fatal("setter receiver or list aliases changed", err, converted, old, next)
	}
}

func TestWAPReferenceIndexJSONNullEmptyAndNullRow(t *testing.T) {
	for _, rows := range []*WAPClassList{nil, {}, {Rows: []*WAPClassModel{nil}}} {
		clears, serializations, ends := 0, 0, 0
		handled, err := WriteWAPReferenceIndexJSON(&WAPLoadBodyState{Children: rows}, WAPReferenceIndexJSONSteps{
			RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("json"), nil },
			Convert: func(legacy.Text, *WAPWMLContext) (legacy.Text, error) {
				t.Fatal("null/empty list converted")
				return nil, nil
			},
			Clear: func() error { clears++; return nil },
			Serialize: func(got *WAPClassList) (legacy.Text, error) {
				serializations++
				if got != rows {
					t.Fatal("nil/empty identity changed")
				}
				return nil, nil
			},
			Write: func(legacy.Text) error { return nil }, End: func() error { ends++; return nil },
		})
		if !handled {
			t.Fatal("JSON branch not selected")
		}
		if rows != nil && len(rows.Rows) > 0 {
			if !errors.Is(err, legacy.ErrCLRNullString) || clears+serializations+ends != 0 {
				t.Fatal("nil row error occurred after response mutation", err)
			}
		} else if err != nil || clears != 1 || serializations != 1 || ends != 1 {
			t.Fatal("null list did not serialize and terminate", err)
		}
	}
}

func TestWAPReferenceIndexJSONLiveSeamFollowsCacheAndStopsBeforeCenterVisit(t *testing.T) {
	for _, cached := range []bool{false, true} {
		s, p, events, visits, rows := referenceIndexCenterFixture(t, legacy.TextFromString("CENTER"))
		if cached {
			p.OpenCache = func() (legacy.Text, error) { *events = append(*events, "open"); return legacy.TextFromString("1"), nil }
			p.Cache = func() (*WAPLiveIndexCache, error) {
				return &WAPLiveIndexCache{Get: func(_ legacy.Text, target **WAPClassList) error {
					*events = append(*events, "cache")
					*target = rows
					return nil
				}}, nil
			}
		}
		ending := errors.New("response ended")
		p.ReferenceOutput = func() (bool, error) {
			if s.Children != rows {
				t.Fatal("output ran before child/cache assignment")
			}
			*events = append(*events, "output")
			return true, ending
		}
		want := []string{"open", "children", "output"}
		if cached {
			want[1] = "cache"
		}
		if err := LoadWAPLiveIndex(s, *p); !errors.Is(err, ending) || !slices.Equal(*events, want) || *visits != 0 || s.Output.String() != "OLD-OUTPUT" {
			t.Fatal("JSON altered legacy lifecycle ordering", err, *events)
		}
	}
}
