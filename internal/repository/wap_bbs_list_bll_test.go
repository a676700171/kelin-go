package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSListBLLRetainsIndependentStaticAndSavedProvider(t *testing.T) {
	first, second := &WAPBLLConnection{}, &WAPBLLConnection{}
	var calls []legacy.Text
	failure := errors.New("provider failure")
	r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		calls = append(calls, name)
		if len(calls) == 1 {
			return first, nil
		}
		if len(calls) == 2 {
			return second, nil
		}
		return nil, failure
	}}
	r.last.Store(ptrBBSText(legacy.TextFromString("user")))
	r.templateLast.Store(ptrBBSText(legacy.TextFromString("template")))
	b1, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("one"))
	if err != nil || b1.dal.connection != first {
		t.Fatal(b1, err)
	}
	b2, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("two"))
	if err != nil || b2.dal.connection != second || b1.dal.connection != first || !slices.Equal(r.LastBBSListInstance(), legacy.TextFromString("two")) {
		t.Fatal(b1, b2, err)
	}
	b3, err := r.NewBBSListBLL(context.Background(), nil)
	if b3 != nil || !errors.Is(err, failure) || r.LastBBSListInstance() != nil || len(calls) != 3 || !slices.Equal(r.LastInstance(), legacy.TextFromString("user")) || !slices.Equal(*r.templateLast.Load(), legacy.TextFromString("template")) {
		t.Fatal(b3, err)
	}
}

func ptrBBSText(text legacy.Text) *legacy.Text { return &text }

func TestBBSListSavedOpenFailurePrecedesSQLAndParameterFailures(t *testing.T) {
	db, err := sql.Open("mysql", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}, ctx: context.Background()}
	if _, err := b.GetListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("strWhere.Trim must precede Open", err)
	}
	for _, run := range []func() error{
		func() error { _, e := b.GetListCount(legacy.TextFromString("bad")); return e },
		func() error { _, e := b.GetListVoTop(nil); return e },
		func() error {
			_, e := b.GetListVo(1<<40, 1, nil, nil, nil, 1<<40, 1)
			return e
		},
	} {
		if e := run(); e == nil || e.Error() != "sql: database is closed" {
			t.Fatal("saved Open failure was replaced", e)
		}
	}
}
