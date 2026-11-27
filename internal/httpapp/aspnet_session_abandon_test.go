package httpapp

import (
	"testing"
	"time"

	"kelin-go/internal/auth"
)

func TestASPNETSessionAbandonInvalidatesEveryOldStateReference(t *testing.T) {
	store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	id := first.ID()
	other, emit, err := store.Open(&id)
	if err != nil || emit || !first.SetString("private", "old") || !first.SetAdminMenu(&auth.NativeAdminMenu{}) {
		t.Fatal("fixture did not share real state", err)
	}
	unlock := first.LockRequest()
	if !first.Abandon() {
		t.Fatal("live state was not abandoned")
	}
	unlock()
	fresh, emit, err := store.Open(&id)
	if err != nil || emit || fresh.ID() != id || fresh.entry == first.entry {
		t.Fatal("unknown valid ID did not receive new empty state", err)
	}
	if _, ok := fresh.GetString("private"); ok {
		t.Fatal("private state survived abandonment")
	}
	if !fresh.SetString("private", "new") {
		t.Fatal("fresh state is unwritable")
	}
	for _, stale := range []*ASPNETSession{first, other} {
		if _, ok := stale.GetString("private"); ok || stale.SetString("private", "stale") || stale.SetAdminMenu(&auth.NativeAdminMenu{}) || stale.Abandon() {
			t.Fatal("stale reference accessed, mutated or abandoned replacement state")
		}
		if _, ok := stale.GetAdminMenu(); ok {
			t.Fatal("stale reference retained menu")
		}
	}
	if value, _ := fresh.GetString("private"); value != "new" {
		t.Fatal("stale request contaminated fresh state")
	}
}

func TestASPNETSessionAbandonRejectsMissingState(t *testing.T) {
	for _, session := range []*ASPNETSession{nil, {}, {store: &ASPNETSessionStore{}}} {
		if session.Abandon() {
			t.Fatal("missing state was reported abandoned")
		}
	}
}
