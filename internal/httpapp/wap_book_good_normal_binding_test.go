package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Run after Good is accepted/enabled. This is not positive DB or HTTP proof.
func TestWAPBookGoodNormalDefaultSavedBinding20261107(t *testing.T) {
	if !bookGoodNormalFlowVerified {
		t.Fatal("accepted Good gate changed")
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
		t.Fatal("Good default writer refreshed the saved provider")
		return nil, errors.New("refreshed provider")
	}
	s, err := auth.NewWAPBookGoodState(func(legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("kelinkWAP_Check"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPBLL: runtime}
	p := f.bindBookGoodPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookGoodPageSteps{})
	if err := p.UpdateSQL(struct{}{}, legacy.TextFromString("not executed")); !errors.Is(err, repository.ErrWAPBookGoodWritePending) || errors.Is(err, auth.ErrWAPBookGoodPending) {
		t.Fatal("Good default receiver check differs", err)
	}
	s.BLL = bll
	source := legacy.TextFromString("update wap_bbs set book_good=1,whylock='fixture' where userid=1000 and id=17")
	err = p.UpdateSQL(s.BLL, source)
	if !errors.Is(err, repository.ErrWAPBookGoodWritePending) || errors.Is(err, auth.ErrWAPBookGoodPending) || errors.Is(err, repository.ErrWAPBookTopWritePending) || resolves != 1 || !p.IsPending(err) {
		t.Fatal("Good default writer did not reach the actual saved Good adapter/pool boundary", err, resolves)
	}
	if err := p.UpdateSQL((*repository.WAPUserBLL)(nil), source); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed nil BLL changed its original null boundary", err)
	}
	top := f.bindBookTopPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	if err := top.UpdateSQL(bll, source); !errors.Is(err, repository.ErrWAPBookTopWritePending) || resolves != 1 {
		t.Fatal("accepted Top saved pool boundary changed", err, resolves)
	}
}

func TestWAPBookGoodDefaultRewardRulesOriginalSlotTwo20261107(t *testing.T) {
	p := (LegacyFlow{}).bindBookGoodPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookGoodPageSteps{})
	for _, test := range []struct {
		value legacy.Text
		want  int64
	}{
		{nil, 0},
		{legacy.TextFromString("0|0|5|99"), 5},
		{legacy.TextFromString("0|0|-2|99"), -2},
		{legacy.TextFromString("0|0| +005\x00\x00|99"), 5},
		{legacy.TextFromString("0|0|9223372036854775808|99"), 0},
		{legacy.TextFromString("0|0|bad|99"), 0},
	} {
		for _, read := range []func(legacy.Text, int32) (int64, error){p.MoneyRegular, p.LevelRegular} {
			got, err := read(test.value, 2)
			if err != nil || got != test.want {
				t.Fatal("Good slot2/catch-to-zero/signed parse differs", test, got, err)
			}
		}
	}
}
