package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferencePageModelCacheMissOrderAndNilStorage(t *testing.T) {
	x := legacy.TextFromString
	for _, rows := range [][]*WAPReferencePageModel{nil, {}, {referencePageModeRow("1", "2", "", "", "top")}} {
		var trace []string
		owner := new(int)
		p := WAPReferencePageModelCacheSteps{
			ApplicationGet: func(key legacy.Text) (any, error) {
				if key.String() != "PM +01000 " {
					t.Fatal(key)
				}
				trace = append(trace, "get")
				return nil, nil
			},
			Instance: func() (legacy.Text, error) { trace = append(trace, "instance"); return x("saved"), nil },
			NewBLL: func(instance legacy.Text) (any, error) {
				if instance.String() != "saved" {
					t.Fatal(instance)
				}
				trace = append(trace, "new")
				return owner, nil
			},
			GetList: func(saved any, where legacy.Text) ([]*WAPReferencePageModel, error) {
				if saved != owner || where.String() != "siteid=1000 and ishidden=1 and issystem= 0 order by rank asc" {
					t.Fatal(saved, where)
				}
				trace = append(trace, "query")
				return rows, nil
			},
			ApplicationSet: func(key legacy.Text, value any) error {
				if key.String() != "PM +01000 " || rows == nil && value != nil || rows != nil && value == nil {
					t.Fatal(key, value)
				}
				trace = append(trace, "set")
				return nil
			},
		}
		got, err := LoadWAPReferencePageModels(x(" +01000 "), p)
		if err != nil || !reflect.DeepEqual(got, rows) || !reflect.DeepEqual(trace, []string{"get", "instance", "new", "query", "set"}) {
			t.Fatal(got, err, trace)
		}
	}
}

func TestWAPReferencePageModelCacheSecondReadIsAuthoritative(t *testing.T) {
	x := legacy.TextFromString
	rowA, rowB := referencePageModeRow("1", "2", "", "", "A"), referencePageModeRow("1", "2", "", "", "B")
	for _, second := range []any{nil, []*WAPReferencePageModel{rowB, rowA}, "wrong cast"} {
		gets := 0
		got, err := LoadWAPReferencePageModels(x("bad-but-cached"), WAPReferencePageModelCacheSteps{ApplicationGet: func(legacy.Text) (any, error) {
			gets++
			if gets == 1 {
				return []*WAPReferencePageModel{rowA}, nil
			}
			return second, nil
		}})
		if gets != 2 {
			t.Fatal(gets)
		}
		switch second.(type) {
		case nil:
			if err != nil || got != nil {
				t.Fatal(got, err)
			}
		case string:
			if !errors.Is(err, ErrWAPReferencePageModePending) {
				t.Fatal(err)
			}
		default:
			if err != nil || len(got) != 2 || got[0] != rowB || got[1] != rowA {
				t.Fatal("cache sorted or copied models", got, err)
			}
		}
	}
}

func TestWAPReferencePageModelCacheConstructsBeforeParseAndPreservesErrors(t *testing.T) {
	x := legacy.TextFromString
	constructed, queried, stored := 0, 0, 0
	p := WAPReferencePageModelCacheSteps{
		ApplicationGet: func(legacy.Text) (any, error) { return nil, nil },
		Instance:       func() (legacy.Text, error) { return x("I"), nil },
		NewBLL:         func(legacy.Text) (any, error) { constructed++; return new(int), nil },
		GetList:        func(any, legacy.Text) ([]*WAPReferencePageModel, error) { queried++; return nil, nil },
		ApplicationSet: func(legacy.Text, any) error { stored++; return nil },
	}
	if _, err := LoadWAPReferencePageModels(x("bad"), p); !errors.Is(err, legacy.ErrCLRFormat) || constructed != 1 || queried != 0 || stored != 0 {
		t.Fatal(err, constructed, queried, stored)
	}
	stop := errors.New("query failed")
	p.GetList = func(any, legacy.Text) ([]*WAPReferencePageModel, error) { return nil, stop }
	if _, err := LoadWAPReferencePageModels(x("1000"), p); err != stop || stored != 0 {
		t.Fatal(err, stored)
	}
}
