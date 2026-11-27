package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPBookModAddDefaultUpdateSavedWriter20261107(t *testing.T) {
	s, err := auth.NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("saved"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{
		Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			t.Fatal("Update resolved a replacement/default BLL")
			return nil, nil
		},
	}}
	p := flow.bindBookModAddPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookModAddPageSteps{})
	if !bookModAddNormalFlowVerified {
		t.Fatal("normal full-model edit default remains disconnected")
	}
	for _, owner := range []any{nil, struct{}{}, &repository.WAPUserBLL{}} {
		if err := p.Update(owner, s.Book); !errors.Is(err, repository.ErrWAPBBSUpdateStoragePending) {
			t.Fatal("wrong owner must remain pending", owner, err)
		}
	}
	var typedNil *repository.WAPBBSListBLL
	for _, owner := range []*repository.WAPBBSListBLL{typedNil, {}} {
		if err := p.Update(owner, s.Book); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("real Update null receiver precedence", err)
		}
	}

	// The closed command pool is a no-I/O boundary marker, not an UPDATE proof.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	resolves := 0
	runtime := &repository.WAPBLLRuntime{
		Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			if instance.String() == "saved" {
				return &repository.WAPBLLConnection{CommandDB: db}, nil
			}
			if instance.String() == "later-decoy" {
				return &repository.WAPBLLConnection{}, nil
			}
			t.Fatal("unexpected saved instance", instance)
			return nil, nil
		},
	}
	saved, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("later-decoy")); err != nil {
		t.Fatal(err)
	}
	if err := p.Update(saved, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("model snapshot must precede command-pool Open", err)
	}
	// Invalid zero dates cannot mask the original Open-before-provider ordering.
	err = p.Update(saved, &auth.WAPBBSModel{})
	if err == nil || !strings.Contains(err.Error(), "sql: database is closed") ||
		errors.Is(err, auth.ErrWAPBookModAddPending) || errors.Is(err, repository.ErrWAPBBSUpdateStoragePending) ||
		resolves != 2 {
		t.Fatal("did not use saved BBS command pool", err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
