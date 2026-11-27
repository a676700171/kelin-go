package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBBSReplyAddControlledSavedDAL(t *testing.T) {
	owner := &WAPBLLConnection{Identity: legacy.TextFromString("first"), CommandDB: &sql.DB{}}
	second := &WAPBLLConnection{Identity: legacy.TextFromString("second")}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if resolves == 1 {
			return owner, nil
		}
		return second, nil
	}}
	b, err := r.NewBBSReplyBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewBBSReplyBLL(context.Background(), legacy.TextFromString("second")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	id, err := b.AddControlled(auth.NewWAPBBSReplyModel(), auth.WAPBBSReplyAddSteps{
		Connection: func() (any, error) { t.Fatal("caller replaced saved DAL field"); return second, nil },
		ExecuteScalar: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
			calls++
			if saved != owner || command != 1 || source.String() != auth.WAPBBSReplyAddCommand || len(parameters) != 13 {
				t.Fatal("saved owner/original command changed")
			}
			if _, ok := parameters[10].Value.(int64); !ok || parameters[10].Type != 8 {
				t.Fatal("boxed Int64/Int parameter changed")
			}
			return nil, nil
		},
	})
	if err != nil || id != 1 || calls != 1 || resolves != 2 {
		t.Fatal(id, err, calls, resolves)
	}
	if _, err := b.Add(auth.NewWAPBBSReplyModel()); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
		t.Fatal("default model's unproved DateTime/INSERT failure domain reached storage", err)
	}
}

func TestWAPBBSReplyAddMissingSavedCommandDoesNotFallback(t *testing.T) {
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{Users: Users{DB: &sql.DB{}}}}}
	if _, err := b.Add(replyTypedModel()); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
		t.Fatal("saved CommandDB fallback reached unrelated Users.DB", err)
	}
}

func TestWAPBBSReplyAddNullBLL(t *testing.T) {
	for _, b := range []*WAPBBSReplyBLL{nil, {}} {
		if _, err := b.Add(auth.NewWAPBBSReplyModel()); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
