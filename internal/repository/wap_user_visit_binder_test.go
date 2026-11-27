package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPNativeUserVisitBindingOnlyThreeCallbacksAndNullReceivers(t *testing.T) {
	text := legacy.TextFromString
	marker := errors.New("untouched visit callback")
	p := auth.WAPLiveVisitSteps{
		Now:           func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, marker },
		NewCounter:    func(legacy.Text) (any, error) { return nil, marker },
		ObservedCatch: func(error) { t.Fatal("binding must not catch errors") },
	}
	var runtime *WAPBLLRuntime
	p = runtime.BindUserVisit(context.Background(), p)
	if _, err := p.Now(); err != marker {
		t.Fatal("binder replaced a non-BLL callback")
	}
	if _, err := p.NewCounter(nil); err != marker || p.IsPending != nil || p.Request != nil {
		t.Fatal("binder enabled unrelated dependencies/classifier")
	}
	for _, value := range []any{nil, (*WAPUserBLL)(nil), &WAPUserBLL{}} {
		if _, err := p.IsOnline(value, nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null BLL/DAL receiver changed", err)
		}
		if _, err := p.Elapsed(value, nil, nil, nil, text("n")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null elapsed receiver changed", err)
		}
		if _, err := p.UpdateSQL(value, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null update receiver changed", err)
		}
	}
	for _, value := range []any{struct{}{}, &WAPCounterBLL{}} {
		if _, err := p.IsOnline(value, nil, nil, nil); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("wrong MainBll receiver became success", err)
		}
		if _, err := p.Elapsed(value, nil, nil, nil, nil); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("wrong elapsed receiver became success", err)
		}
		if _, err := p.UpdateSQL(value, nil); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("wrong update receiver became success", err)
		}
	}
}

// Provider fakes here verify wiring only, not native SQL or HTTP compatibility.
func TestWAPNativeUserVisitBindingSavedProvidersContextsAndLazyUnits(t *testing.T) {
	text := legacy.TextFromString
	a, mockA := userVisitWriteTestConnection(t)
	b, mockB := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	a.Users.DB, b.Users.DB = decoy.CommandDB, decoy.CommandDB
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "A" {
			return a, nil
		}
		return b, nil
	}}
	bllA, err := runtime.NewUserBLL(text("A"))
	if err != nil {
		t.Fatal(err)
	}
	bllB, err := runtime.NewUserBLL(text("B"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("visit binding refreshed the saved provider")
		return nil, nil
	}
	canceled, cancel := context.WithCancel(context.Background())
	defer cancel()
	pCanceled := runtime.BindUserVisit(canceled, auth.WAPLiveVisitSteps{})
	p := runtime.BindUserVisit(context.Background(), auth.WAPLiveVisitSteps{})
	cancel()
	if _, err := pCanceled.IsOnline(bllA, text("bad-number"), nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("binding lost request cancellation or coerced before Open", err)
	}
	if _, err := pCanceled.UpdateSQL(bllA, text("bad SQL")); !errors.Is(err, context.Canceled) {
		t.Fatal("update binding lost request cancellation", err)
	}
	for _, unit := range []legacy.Text{nil, {}, text("N"), {0xD800}} {
		if value, err := pCanceled.Elapsed(bllA, text("bad-number"), nil, nil, unit); value != 0 || err != nil {
			t.Fatal("unknown raw unit eagerly opened/coerced", value, err)
		}
	}
	mockB.ExpectQuery(regexp.QuoteMeta(wapUserMinuteSQL("CURRENT_TIMESTAMP(6)"))).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("n", []driver.Value{"2026-10-31 12:00:00", int64(42)}))
	if value, err := p.Elapsed(bllB, text("7"), text("8"), nil, text("n")); value != 42 || err != nil {
		t.Fatal("binding selected another BLL/pool or retained cancellation", value, err)
	}
	mockA.ExpectQuery(regexp.QuoteMeta(wapUserIsLoginSQL)).WithArgs(int64(7), int64(8)).WillReturnRows(userVisitReadTestRows("login", []driver.Value{"a::1", int64(99)}))
	if value, err := p.IsOnline(bllA, text("7"), text("8"), text("A::1 ")); !value || err != nil {
		t.Fatal("online binding changed raw IP/provider", value, err)
	}
	const source = "update [user] set LastLoginIP='127.0.0.1',logintimes=logintimes+100 , LastLoginTime=getdate() where userid=8"
	plan, err := planUserVisitWrite(text(source))
	if err != nil {
		t.Fatal(err)
	}
	expectUserVisitWriteGuard(t, mockA)
	args := make([]driver.Value, len(plan.args))
	for i := range args {
		args[i] = plan.args[i]
	}
	mockA.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(1))
	if value, err := p.UpdateSQL(bllA, text(source)); value != 1 || err != nil {
		t.Fatal("update binding changed saved command provider/affected count", value, err)
	}
	if err := mockA.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
