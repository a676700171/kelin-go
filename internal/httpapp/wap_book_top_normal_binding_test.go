package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Apply only after independent Top acceptance; missing CommandDB is not positive DB/HTTP proof.
func TestWAPBookTopNormalDefaultSavedBinding20261107(t *testing.T) {
	if !bookTopNormalFlowVerified {
		t.Fatal("Top default acceptance gate is still pending")
	}
	resolves := 0
	connection := &repository.WAPBLLConnection{}
	runtime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { resolves++; return connection, nil }}
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil || resolves != 1 {
		t.Fatal(err, resolves)
	}
	runtime.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("Top default writer refreshed saved provider")
		return nil, errors.New("refreshed provider")
	}
	state, err := auth.NewWAPBookTopState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("kelinkWAP_Check"), nil })
	if err != nil {
		t.Fatal(err)
	}
	page := (LegacyFlow{WAPBLL: runtime}).bindBookTopPage(context.Background(), state, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	source := legacy.TextFromString("update wap_bbs set book_top=1,whylock='fixture' where userid=1000 and id=17")
	if err := page.UpdateSQL(struct{}{}, source); !errors.Is(err, repository.ErrWAPBookTopWritePending) || errors.Is(err, auth.ErrWAPBookTopPending) {
		t.Fatal("Top default receiver boundary differs", err)
	}
	state.BLL = bll
	err = page.UpdateSQL(state.BLL, source)
	if !errors.Is(err, repository.ErrWAPBookTopWritePending) || errors.Is(err, repository.ErrWAPBookGoodWritePending) || errors.Is(err, auth.ErrWAPBookTopPending) || resolves != 1 || !page.IsPending(err) {
		t.Fatal("Top actual saved adapter/pool boundary differs", err, resolves)
	}
	if err := page.UpdateSQL((*repository.WAPUserBLL)(nil), source); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed nil Top BLL changed original null boundary", err)
	}
	if err := page.ClearTemp(legacy.TextFromString("bbsTop100017")); !errors.Is(err, auth.ErrWAPBookTopPending) {
		t.Fatal("missing original Top Temp cache is not pending", err)
	}
	probe := errors.New("uncaptured Top exception")
	value, err := page.ExceptionText(probe)
	if value != nil || !errors.Is(err, auth.ErrWAPBookTopPending) || !errors.Is(err, probe) || !page.IsPending(err) {
		t.Fatal("Top default binding invented exception text", value, err)
	}
}

func TestWAPBookTopDefaultRewardRulesOriginalSlotThree20261107(t *testing.T) {
	page := (LegacyFlow{}).bindBookTopPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookTopPageSteps{})
	for _, test := range []struct {
		value legacy.Text
		want  int64
	}{
		{nil, 0}, {legacy.TextFromString("0|0|99|5|88"), 5}, {legacy.TextFromString("0|0|99|-2|88"), -2},
		{legacy.TextFromString("0|0|99| +005\x00\x00|88"), 5}, {legacy.TextFromString("0|0|99|9223372036854775808|88"), 0},
		{legacy.TextFromString("0|0|99|bad|88"), 0}, {legacy.TextFromString("0|0|99"), 0},
	} {
		for _, read := range []func(legacy.Text, int32) (int64, error){page.MoneyRegular, page.LevelRegular} {
			got, err := read(test.value, 3)
			if err != nil || got != test.want {
				t.Fatal("Top raw slot3 signed/catch-to-zero parser differs", test, got, err)
			}
		}
	}
}
