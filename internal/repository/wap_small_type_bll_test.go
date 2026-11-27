package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPSmallTypeListBLLSavedProvider(t *testing.T) {
	first, second := &WAPBLLConnection{Identity: legacy.TextFromString("first")}, &WAPBLLConnection{Identity: legacy.TextFromString("second")}
	resolved := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolved++
		if instance.String() == "first" {
			return first, nil
		}
		return second, nil
	}}
	b, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil || resolved != 1 {
		t.Fatal(b, err, resolved)
	}
	if _, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("second")); err != nil {
		t.Fatal(err)
	}
	if r.LastSmallTypeInstance().String() != "second" || r.LastBBSReplyInstance().String() != "" || r.LastInstance().String() != "" {
		t.Fatal("independent original static changed")
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved provider re-resolved"); return nil, nil }
	queries := 0
	list, err := b.GetListVoControlled(100, 1, legacy.TextFromString("siteid=1000 and systype='card'"), legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 0, auth.WAPSmallTypeDALListSteps{
		Connection: func() (any, error) { t.Fatal("caller overrode saved DAL"); return nil, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
			queries++
			if saved != first || command != 1 || source.String() != auth.WAPSmallTypeListCommand || len(parameters) != 10 {
				t.Fatal("saved original command differs")
			}
			return auth.NewWAPCounterDataset(nil), nil
		},
	})
	if err != nil || list != nil || queries != 1 || resolved != 2 {
		t.Fatal(list, err, queries, resolved)
	}
}

func TestWAPSmallTypeListBLLFailureAndPending(t *testing.T) {
	failure := errors.New("resolve failure")
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return nil, failure }}
	if b, err := r.NewSmallTypeBLL(context.Background(), nil); b != nil || err != failure || r.LastSmallTypeInstance() != nil {
		t.Fatal("static must store before failed constructor")
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, nil }
	b, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("pending"))
	if err != nil {
		t.Fatal(err)
	}
	var stages []string
	list, err := b.GetListVoControlled(100, 1, nil, nil, nil, 100, 0, auth.WAPSmallTypeDALListSteps{Observe: func(e *auth.WAPSmallTypeListEvent) error { stages = append(stages, e.Stage); return nil }})
	if list != nil || !errors.Is(err, auth.ErrWAPSmallTypeListPending) || !reflect.DeepEqual(stages[len(stages)-3:], []string{"connection", "builder-to-string", "query"}) {
		t.Fatal("unverified native pager must remain explicit pending", list, err, stages)
	}
	var absent *WAPSmallTypeBLL
	if _, err := absent.GetListVo(0, 0, nil, nil, nil, 0, 0); err != legacy.ErrCLRNullString {
		t.Fatal(err)
	}
}
