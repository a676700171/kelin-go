package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Acceptance-gated binding only: missing CommandDB is fail-closed, not DB/HTTP proof.
func TestWAPBookLockNormalDefaultSavedBinding20261107(t *testing.T) {
	if !bookLockNormalFlowVerified || bookEndNormalFlowVerified {
		t.Fatal("accepted Lock must stay enabled; End remains pending")
	}
	resolves := 0
	connection := &repository.WAPBLLConnection{}
	runtime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { resolves++; return connection, nil }}
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil || resolves != 1 {
		t.Fatal(err, resolves)
	}
	runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("Lock default writer refreshed saved provider")
		return nil, errors.New("refreshed provider")
	}
	s, err := auth.NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("kelinkWAP_Check"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPBLL: runtime}
	p := f.bindBookLockPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookLockPageSteps{})
	source := legacy.TextFromString("update wap_bbs set islock=1,whylock='fixture' where userid=1000 and id=17")
	if err := p.UpdateSQL(struct{}{}, source); !errors.Is(err, repository.ErrWAPBookLockWritePending) || errors.Is(err, auth.ErrWAPBookLockPending) {
		t.Fatal("Lock default receiver check differs", err)
	}
	s.BLL = bll
	err = p.UpdateSQL(s.BLL, source)
	if !errors.Is(err, repository.ErrWAPBookLockWritePending) || errors.Is(err, auth.ErrWAPBookLockPending) || errors.Is(err, repository.ErrWAPBookEndWritePending) || resolves != 1 || !p.IsPending(err) {
		t.Fatal("Lock default saved adapter/pool boundary differs", err, resolves)
	}
	if err := p.UpdateSQL((*repository.WAPUserBLL)(nil), source); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed nil Lock BLL changed CLR null boundary", err)
	}
	end := f.bindBookEndPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookEndPageSteps{})
	if err := end.UpdateSQL(bll, source); !errors.Is(err, auth.ErrWAPBookEndPending) || resolves != 1 {
		t.Fatal("unaccepted End gate changed", err, resolves)
	}
	top := f.bindBookTopPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	if err := top.UpdateSQL(bll, source); !errors.Is(err, repository.ErrWAPBookTopWritePending) || resolves != 1 {
		t.Fatal("accepted Top saved pool boundary changed", err, resolves)
	}
	probe := errors.New("unrecorded normal management exception")
	value, err := p.ExceptionText(probe)
	if value != nil || !errors.Is(err, auth.ErrWAPBookLockPending) || !errors.Is(err, probe) || !p.IsPending(err) {
		t.Fatal("normal binding invented original exception text", value, err)
	}
}
