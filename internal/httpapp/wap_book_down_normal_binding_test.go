package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Compile/run after the single down gate patch; this is not DB acceptance.
func TestWAPBookDownNormalDefaultSavedBinding20261107(t *testing.T) {
	if !bookDownNormalFlowVerified || bookEndNormalFlowVerified {
		t.Fatal("only the accepted down gate may change")
	}
	resolves := 0
	connection := &repository.WAPBLLConnection{}
	runtime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return connection, nil
	}}
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil || resolves != 1 {
		t.Fatal(err, resolves)
	}
	runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("default down writer refreshed a saved provider")
		return nil, errors.New("refreshed provider")
	}
	s, err := auth.NewWAPBookDownState(func(legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("kelinkWAP_Check"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPBLL: runtime}
	p := f.bindBookDownPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookDownPageSteps{})
	if err := p.UpdateSQL(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(err, repository.ErrWAPBookDownWritePending) || errors.Is(err, auth.ErrWAPBookDownPending) {
		t.Fatal("wrong owner did not reach the default down receiver check", err)
	}
	s.BLL = bll
	err = p.UpdateSQL(s.BLL, legacy.TextFromString("update wap_bbs set isdown=2,whylock='fixture' where userid=1000 and id=17"))
	if !errors.Is(err, repository.ErrWAPBookDownWritePending) || errors.Is(err, auth.ErrWAPBookDownPending) || resolves != 1 {
		t.Fatal("default writer did not reach the saved actual adapter/pool boundary", err, resolves)
	}
	if !p.IsPending(err) {
		t.Fatal("actual writer pending classification lost")
	}
}
