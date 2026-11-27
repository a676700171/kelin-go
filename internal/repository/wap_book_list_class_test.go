package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookListClassTopBindingKeepsSavedBLLContextAndProvider(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	probe := &smallTypeConnector{t: t, openError: errors.New("must not open after saved context cancellation")}
	db := sql.OpenDB(probe)
	defer db.Close()
	first := &WAPBLLConnection{CommandDB: db}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return first, nil }}
	b, err := r.NewBBSListBLL(ctx, legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	p := r.BindBookListClass(context.Background(), auth.WAPBookListClassSteps{})
	if resolves != 1 {
		t.Fatal("binding resolved another provider")
	}
	if rows, err := p.GetTop(b, legacy.TextFromString("bad SQL")); rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("saved BLL context replaced", rows, err)
	}
	if _, err := p.GetTop(&WAPUserBLL{}, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("user BLL substituted for forum BLL", err)
	}
	marker := errors.New("explicit adapter")
	p = r.BindBookListClass(context.Background(), auth.WAPBookListClassSteps{GetTop: func(any, legacy.Text) (*auth.WAPBBSList, error) { return nil, marker }})
	if _, err := p.GetTop(nil, nil); err != marker {
		t.Fatal("explicit top adapter replaced", err)
	}
}
