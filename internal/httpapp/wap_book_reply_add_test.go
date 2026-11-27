package httpapp

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPBookReplyAddBindingLazySavedSession(t *testing.T) {
	clockCalls, resolves, cacheReads := 0, 0, 0
	clock := time.Date(2026, 11, 1, 4, 34, 29, 123400000, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return clock }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("0"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("must remain lazy")
		}},
		WAPCache: &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { cacheReads++; return nil, errors.New("must remain lazy") }},
		Now:      func() time.Time { t.Fatal("binder borrowed a different clock"); return time.Time{} },
	}
	base := auth.WAPHomepageSteps{}
	base.Body.Clock = func() (time.Time, error) { clockCalls++; return clock, nil }
	p := f.bindBookReplyAdd(context.Background(), frame, nil, base, session, auth.WAPBookReplyAddSteps{})
	if resolves != 0 || cacheReads != 0 || clockCalls != 0 {
		t.Fatal("preparation executed a business dependency")
	}
	if p.IPTime == nil || p.HasReplyToday == nil || p.DailyCount == nil || p.LockUser == nil || p.NeedPassword == nil || p.IsLogin == nil || p.Add == nil || p.UpdateSQL == nil || p.ShowClass == nil || p.ClearCache == nil || p.ExceptionString == nil {
		t.Fatal("prepared callbacks or narrow native Exception.ToString missing")
	}
	if _, err := p.ExceptionString(errors.New("unknown exception")); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("narrow native captures implied complete exception capability", err)
	}
	owner, err := p.Session()
	if err != nil || owner != session {
		t.Fatal("reopened/replaced request session", owner, err)
	}
	if item, err := p.SessionGet(owner, legacy.TextFromString("content")); err != nil || item != nil {
		t.Fatal("missing session content fabricated", item, err)
	}
	value := legacy.Text{'a', 0xd800, 'b'}
	if err := p.SessionSet(owner, legacy.TextFromString("content"), value); err != nil {
		t.Fatal(err)
	}
	value[0] = 'x'
	item, err := p.SessionGet(owner, legacy.TextFromString("content"))
	if err != nil || !slices.Equal(item.(legacy.Text), legacy.Text{'a', 0xd800, 'b'}) {
		t.Fatal("immutable CLR session string lost", item, err)
	}
	item.(legacy.Text)[0] = 'y'
	stored, _ := session.GetText("content")
	if stored[0] != 'a' {
		t.Fatal("getter exposed mutable session storage")
	}
	date, err := p.Now()
	want, e := legacy.CLRBusinessDateTime(clock, 0)
	if err != nil || e != nil || date != want || clockCalls != 1 {
		t.Fatal("base Shanghai clock/ticks not retained", date, err)
	}
	if _, err := p.IPTime(0); err != nil || resolves != 0 || cacheReads != 0 {
		t.Fatal("zero interval queried or initialized unrelated dependencies", err)
	}
}

func TestWAPBookReplyAddBindingPendingAndNoPageActivation(t *testing.T) {
	f := LegacyFlow{}
	p := f.bindBookReplyAdd(context.Background(), nil, nil, auth.WAPHomepageSteps{}, nil, auth.WAPBookReplyAddSteps{})
	for _, err := range []error{ErrWAPHomepageResponseEnded, auth.ErrWAPReplyGuardPending, repository.ErrWAPBookReplyWritePending} {
		if !p.IsPending(err) {
			t.Fatal("End/storage migration dependency entered original business catch", err)
		}
	}
	if _, err := p.Now(); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal(err)
	}
	if _, err := p.SessionGet(nil, legacy.TextFromString("content")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := p.NeedPassword(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	// The bare page binder has no request/session owner. HTTP composition owns
	// Add activation; lazy helper preparation alone must not assign it here.
	page := f.bindBookReplyPage(context.Background(), nil, auth.WAPHomepageSteps{}, auth.WAPBookReplyPageSteps{})
	if page.Add != nil {
		t.Fatal("incomplete submission activated by preparation")
	}
}
