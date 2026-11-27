package auth

import (
	"context"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeLogoutFake struct {
	events               []string
	delete, clear        NativeMemberLogoutReceipt
	openErr, deleteErr   error
	clearErr, closeErr   error
	nilOperation         bool
	operationOnOpenError bool
	opened               NativeMemberLogoutInput
	onOpen, onDelete     func()
}

func nativeLogoutInput() NativeMemberLogoutInput {
	return NativeMemberLogoutInput{SiteID: 1000, UserID: 1003, SIDTimeOut: legacy.TextFromString("AB12cd34EF56ab78")}
}

func nativeLogoutGoodFake() *nativeLogoutFake {
	return &nativeLogoutFake{
		delete: NativeMemberLogoutReceipt{Stage: NativeMemberLogoutDeleteOnline, Attempted: true, Confirmed: true, Affected: 2},
		clear:  NativeMemberLogoutReceipt{Stage: NativeMemberLogoutClearSID, Attempted: true, Confirmed: true, Affected: 1, SIDCleared: true},
	}
}

func (f *nativeLogoutFake) OpenLogout(_ context.Context, input NativeMemberLogoutInput) (NativeMemberLogoutOperation, error) {
	f.events = append(f.events, "open")
	f.opened = input
	if f.onOpen != nil {
		f.onOpen()
	}
	if f.nilOperation || f.openErr != nil && !f.operationOnOpenError {
		return nil, f.openErr
	}
	return f, f.openErr
}

func (f *nativeLogoutFake) DeleteOnline(context.Context) (NativeMemberLogoutReceipt, error) {
	f.events = append(f.events, "delete")
	if f.onDelete != nil {
		f.onDelete()
	}
	return f.delete, f.deleteErr
}

func (f *nativeLogoutFake) ClearSID(context.Context) (NativeMemberLogoutReceipt, error) {
	f.events = append(f.events, "clear")
	return f.clear, f.clearErr
}

func (f *nativeLogoutFake) Close() error {
	f.events = append(f.events, "close")
	return f.closeErr
}

func TestNativeMemberLogoutInput(t *testing.T) {
	for _, input := range []NativeMemberLogoutInput{
		{}, {SiteID: -1, UserID: 1, SIDTimeOut: nativeLogoutInput().SIDTimeOut},
		{SiteID: 1, UserID: 0, SIDTimeOut: nativeLogoutInput().SIDTimeOut},
		{SiteID: 1, UserID: 1}, {SiteID: 1, UserID: 1, SIDTimeOut: legacy.Text{}},
		{SiteID: 1, UserID: 1, SIDTimeOut: legacy.TextFromString("0123456789ABCDEF0")},
		{SiteID: 1, UserID: 1, SIDTimeOut: legacy.TextFromString("0123456789ABCDEG")},
		{SiteID: 1, UserID: 1, SIDTimeOut: append(legacy.TextFromString("0123456789ABCDE"), 0xd800)},
	} {
		f := nativeLogoutGoodFake()
		r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), input)
		if !errors.Is(err, ErrNativeMemberLogoutDependencies) || r.State != "not_written" || r.FailureStage != "input" || r.RetryForbidden || len(f.events) != 0 {
			t.Fatalf("invalid input: result=%+v error=%v events=%v", r, err, f.events)
		}
	}
	if err := ValidateNativeMemberLogoutInput(nativeLogoutInput()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberLogoutDependencies(t *testing.T) {
	f := nativeLogoutGoodFake()
	for _, call := range []func() (NativeMemberLogoutResult, error){
		func() (NativeMemberLogoutResult, error) {
			return (NativeMemberLogoutService{}).Apply(context.Background(), nativeLogoutInput())
		},
		func() (NativeMemberLogoutResult, error) {
			return (NativeMemberLogoutService{Store: f}).Apply(nil, nativeLogoutInput())
		},
	} {
		r, err := call()
		if !errors.Is(err, ErrNativeMemberLogoutDependencies) || r.State != "not_written" || r.RetryForbidden {
			t.Fatalf("result=%+v error=%v", r, err)
		}
	}
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}

func TestNativeMemberLogoutComplete(t *testing.T) {
	for _, online := range []int64{0, 2} {
		f := nativeLogoutGoodFake()
		f.delete.Affected = online
		r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), nativeLogoutInput())
		if err != nil || r.State != "complete" || r.Partial || !r.RetryForbidden || r.FailureStage != "" || len(r.Receipts) != 2 ||
			!slices.Equal(f.events, []string{"open", "delete", "clear", "close"}) || !r.Receipts[0].Confirmed || !r.Receipts[1].Confirmed {
			t.Fatalf("result=%+v error=%v events=%v", r, err, f.events)
		}
	}
}

func TestNativeMemberLogoutInputIsCloned(t *testing.T) {
	input := nativeLogoutInput()
	want := slices.Clone(input.SIDTimeOut)
	f := nativeLogoutGoodFake()
	f.onOpen = func() { input.SIDTimeOut[0] = '0' }
	if _, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.opened.SIDTimeOut, want) {
		t.Fatal("the operation borrowed mutable principal text")
	}
}

func TestNativeMemberLogoutOpenFailure(t *testing.T) {
	cause := errors.New("open failed")
	closeCause := errors.New("open lease close failed")
	for _, name := range []string{"error", "nil", "error-with-lease"} {
		t.Run(name, func(t *testing.T) {
			f := nativeLogoutGoodFake()
			f.openErr = cause
			if name == "nil" {
				f.openErr, f.nilOperation = nil, true
			}
			if name == "error-with-lease" {
				f.operationOnOpenError, f.closeErr = true, closeCause
			}
			r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), nativeLogoutInput())
			want := []string{"open"}
			if name == "error-with-lease" {
				want = append(want, "close")
				if !errors.Is(err, closeCause) {
					t.Fatal(err)
				}
			}
			if err == nil || r.State != "not_written" || r.RetryForbidden || r.FailureStage != "open" || !slices.Equal(f.events, want) {
				t.Fatalf("result=%+v error=%v events=%v", r, err, f.events)
			}
		})
	}
}

func TestNativeMemberLogoutStageFailures(t *testing.T) {
	cause := errors.New("stage failed")
	for _, scenario := range []struct {
		name, state, stage string
		attempted          bool
		confirmed          bool
		clear              bool
	}{
		{"delete-preflight", "not_written", NativeMemberLogoutDeleteOnline, false, false, false},
		{"delete-exec", "unconfirmed", NativeMemberLogoutDeleteOnline, true, false, false},
		{"delete-confirmed-error", "partial", NativeMemberLogoutDeleteOnline, true, true, false},
		{"clear-preflight", "partial", NativeMemberLogoutClearSID, false, false, true},
		{"clear-exec", "partial", NativeMemberLogoutClearSID, true, false, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f := nativeLogoutGoodFake()
			if scenario.clear {
				f.clear.Attempted, f.clear.Confirmed, f.clearErr = scenario.attempted, scenario.confirmed, cause
			} else {
				f.delete.Attempted, f.delete.Confirmed, f.deleteErr = scenario.attempted, scenario.confirmed, cause
			}
			r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), nativeLogoutInput())
			want := []string{"open", "delete", "close"}
			if scenario.clear {
				want = []string{"open", "delete", "clear", "close"}
			}
			retry := scenario.attempted || scenario.clear
			if !errors.Is(err, cause) || r.State != scenario.state || r.FailureStage != scenario.stage || r.RetryForbidden != retry ||
				r.Partial != (scenario.state == "partial") || !slices.Equal(f.events, want) {
				t.Fatalf("result=%+v error=%v events=%v", r, err, f.events)
			}
		})
	}
}

func TestNativeMemberLogoutRejectsUnconfirmedReceipts(t *testing.T) {
	for _, name := range []string{"missing-attempt", "missing-confirm", "wrong-stage", "negative-affected", "remaining-online", "clear-zero", "clear-not-null", "clear-online"} {
		t.Run(name, func(t *testing.T) {
			f := nativeLogoutGoodFake()
			switch name {
			case "missing-attempt":
				f.delete.Attempted = false
			case "missing-confirm":
				f.delete.Confirmed = false
			case "wrong-stage":
				f.delete.Stage = NativeMemberLogoutClearSID
			case "negative-affected":
				f.delete.Affected = -1
			case "remaining-online":
				f.delete.OnlineRemaining = 1
			case "clear-zero":
				f.clear.Affected = 0
			case "clear-not-null":
				f.clear.SIDCleared = false
			case "clear-online":
				f.clear.OnlineRemaining = 1
			}
			r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), nativeLogoutInput())
			if !errors.Is(err, ErrNativeMemberLogoutUnconfirmed) || r.State == "complete" || !r.RetryForbidden {
				t.Fatalf("result=%+v error=%v", r, err)
			}
			if r.Receipts[len(r.Receipts)-1].Confirmed {
				t.Fatal("malformed receipt was promoted")
			}
		})
	}
}

func TestNativeMemberLogoutCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := nativeLogoutGoodFake()
	r, err := (NativeMemberLogoutService{Store: f}).Apply(ctx, nativeLogoutInput())
	if !errors.Is(err, context.Canceled) || r.State != "not_written" || r.RetryForbidden || len(f.events) != 0 {
		t.Fatalf("result=%+v error=%v events=%v", r, err, f.events)
	}
	ctx, cancel = context.WithCancel(context.Background())
	f = nativeLogoutGoodFake()
	f.onDelete = cancel
	r, err = (NativeMemberLogoutService{Store: f}).Apply(ctx, nativeLogoutInput())
	if !errors.Is(err, context.Canceled) || r.State != "partial" || !r.RetryForbidden || r.FailureStage != NativeMemberLogoutClearSID ||
		!slices.Equal(f.events, []string{"open", "delete", "close"}) {
		t.Fatalf("result=%+v error=%v events=%v", r, err, f.events)
	}
}

func TestNativeMemberLogoutCloseFailure(t *testing.T) {
	closeCause, stepCause := errors.New("close failed"), errors.New("delete failed")
	for _, previousFailure := range []bool{false, true} {
		f := nativeLogoutGoodFake()
		f.closeErr = closeCause
		if previousFailure {
			f.delete.Confirmed, f.deleteErr = false, stepCause
		}
		r, err := (NativeMemberLogoutService{Store: f}).Apply(context.Background(), nativeLogoutInput())
		wantState, wantStage := "complete", "close"
		if previousFailure {
			wantState, wantStage = "unconfirmed", NativeMemberLogoutDeleteOnline
			if !errors.Is(err, stepCause) {
				t.Fatal(err)
			}
		}
		if !errors.Is(err, closeCause) || r.State != wantState || r.FailureStage != wantStage || !r.RetryForbidden {
			t.Fatalf("result=%+v error=%v", r, err)
		}
	}
}
