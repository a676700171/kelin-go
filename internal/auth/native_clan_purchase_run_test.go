package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeClanPurchaseRunFixture() (NativeClanPurchaseRunInput, NativeClanPurchaseRunSteps, *[]string) {
	events := []string{}
	text := legacy.TextFromString("fixture-password")
	digest, _ := legacy.MD5Text(text)
	in := NativeClanPurchaseRunInput{Kind: NativeClanPurchasePower, Password: text, StoredPassword: digest, ToMoney: legacy.TextFromString("5"), Balance: 100, Rate: 3, Members: 2}
	s := NativeClanPurchaseRunSteps{Numeric: func(legacy.Text) (bool, error) { events = append(events, "numeric"); return true, nil }, Waiting: func() (bool, error) { events = append(events, "waiting"); return false, nil }, Power: func(spend, delta int64) error {
		events = append(events, "money", "all-members-power", "current-user-bank")
		return nil
	}, Members: func(spend, delta int64) error { events = append(events, "full-clan-update"); return nil }, AdminPower: func(spend, delta int64) error {
		events = append(events, "full-clan-update", "clan-members-power")
		return nil
	}, Visit: func() error { events = append(events, "visit"); return nil }}
	return in, s, &events
}

func TestNativeClanPurchaseWrongPasswordDoesNotNumericWaitOrParseButStillVisits(t *testing.T) {
	in, steps, events := nativeClanPurchaseRunFixture()
	in.Password = legacy.TextFromString("wrong")
	in.ToMoney = legacy.TextFromString("unparseable")
	out, err := RunNativeClanPurchase(in, steps)
	if err != nil || out.Info != "PWERR" || !reflect.DeepEqual(*events, []string{"visit"}) {
		t.Fatal(out, err, *events)
	}
}

func TestNativeClanPurchaseWaitAndOriginalShortCircuitVisitOrder(t *testing.T) {
	in, steps, events := nativeClanPurchaseRunFixture()
	steps.Waiting = func() (bool, error) { *events = append(*events, "waiting"); return true, nil }
	in.ToMoney = legacy.TextFromString("badlongbutnumericfixture")
	out, err := RunNativeClanPurchase(in, steps)
	if err != nil || out.Info != "WAITING" || !reflect.DeepEqual(*events, []string{"numeric", "waiting", "visit"}) {
		t.Fatal(out, err, *events)
	}
	in, steps, events = nativeClanPurchaseRunFixture()
	in.Balance = 0
	in.ToMoney = legacy.TextFromString("sameunparsedfixture")
	out, err = RunNativeClanPurchase(in, steps)
	if err != nil || out.Info != "NOTMONEY" || !reflect.DeepEqual(*events, []string{"numeric", "waiting", "visit"}) {
		t.Fatal(out, err, *events)
	}
}

func TestNativeClanPurchaseOriginalThreeWriteOrdersAndNoSystemBankForFounder(t *testing.T) {
	for _, test := range []struct {
		kind   NativeClanPurchaseKind
		events []string
		delta  int64
	}{{NativeClanPurchasePower, []string{"numeric", "waiting", "money", "all-members-power", "current-user-bank", "visit"}, 15}, {NativeClanPurchaseMembers, []string{"numeric", "waiting", "full-clan-update", "visit"}, 1}, {NativeClanPurchaseAdminPower, []string{"numeric", "waiting", "full-clan-update", "clan-members-power", "visit"}, 9}} {
		in, steps, events := nativeClanPurchaseRunFixture()
		in.Kind = test.kind
		if in.Kind == NativeClanPurchaseAdminPower {
			in.ToMoney = legacy.TextFromString("6")
		}
		out, err := RunNativeClanPurchase(in, steps)
		if err != nil || out.Info != "OK" || out.Delta != test.delta || !reflect.DeepEqual(*events, test.events) {
			t.Fatal(test.kind, out, err, *events)
		}
	}
}

func TestNativeClanPurchasePartialWriteFailureNeverForgesVisitAndZeroDivisionHasNoWrites(t *testing.T) {
	in, steps, events := nativeClanPurchaseRunFixture()
	failure := errors.New("synthetic power failure")
	steps.Power = func(int64, int64) error { *events = append(*events, "money"); return failure }
	out, err := RunNativeClanPurchase(in, steps)
	if !errors.Is(err, failure) || out.Info != "" || !reflect.DeepEqual(*events, []string{"numeric", "waiting", "money"}) {
		t.Fatal(out, err, *events)
	}
	in, steps, events = nativeClanPurchaseRunFixture()
	in.Kind = NativeClanPurchaseMembers
	in.Rate = 0
	out, err = RunNativeClanPurchase(in, steps)
	if err == nil || out.Info != "" || !reflect.DeepEqual(*events, []string{"numeric", "waiting"}) {
		t.Fatal(out, err, *events)
	}
}

func TestNativeClanPurchaseAllowsOriginalZeroSpendAndNegativeRateWithoutClamp(t *testing.T) {
	in, steps, events := nativeClanPurchaseRunFixture()
	in.ToMoney = legacy.TextFromString("0")
	in.Rate = -3
	out, err := RunNativeClanPurchase(in, steps)
	if err != nil || out.Info != "OK" || out.Spend != 0 || out.Delta != 0 || !reflect.DeepEqual(*events, []string{"numeric", "waiting", "money", "all-members-power", "current-user-bank", "visit"}) {
		t.Fatal(out, err, *events)
	}
}
