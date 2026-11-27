package auth

import (
	"math"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeClanPurchaseOnlyMD5NoPlaintextPromptFallback(t *testing.T) {
	input := legacy.TextFromString("fixture password")
	hash, err := legacy.MD5Text(input)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := NativeClanPurchasePassword(input, hash); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := NativeClanPurchasePassword(input, input); err != nil || ok {
		t.Fatal("plain stored password admitted to purchase", ok, err)
	}
}

func TestNativeClanPurchaseFailureOrderAndZeroSpend(t *testing.T) {
	for _, tc := range []struct {
		password, numeric, minus, waiting bool
		balance, spend                    int64
		want                              string
	}{{false, false, true, true, 0, 1, "PWERR"}, {true, false, false, true, 0, 1, "NUM"}, {true, true, true, true, 0, 1, "NUM"}, {true, true, false, true, 0, 1, "WAITING"}, {true, true, false, false, 0, 0, "NOTMONEY"}, {true, true, false, false, 1, 0, ""}, {true, true, false, false, 9, 10, "NOTMONEY"}} {
		if got := NativeClanPurchaseInfo(tc.password, tc.numeric, tc.minus, tc.waiting, tc.balance, tc.spend); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestNativeClanPurchaseDoesNotClampDivisionOrInventPositiveRate(t *testing.T) {
	if got, err := NativeClanBuyMembersDelta(9, 2); err != nil || got != 4 {
		t.Fatal(got, err)
	}
	if got, err := NativeClanBuyMembersDelta(9, -2); err != nil || got != -4 {
		t.Fatal(got, err)
	}
	if _, err := NativeClanBuyMembersDelta(9, 0); err == nil {
		t.Fatal("zero rate silently repaired")
	}
	if got := NativeClanBuyPowerDelta(math.MaxInt64, 2); got != -2 {
		t.Fatal("original unchecked multiplication changed", got)
	}
	minimum, power, err := NativeClanBuyAdminPowerDelta(100, 2, 5)
	if err != nil || minimum != 10 || power != 40 {
		t.Fatal(minimum, power, err)
	}
	if _, _, err = NativeClanBuyAdminPowerDelta(100, 2, 0); err == nil {
		t.Fatal("zero members silently repaired")
	}
}

func TestNativeClanAttackSmallTargetPowerCapPrecedesRoundToEven(t *testing.T) {
	for _, tc := range []struct{ target, want, mark, own int64 }{{99, 50, 55, 5}, {9, 9, 10, 1}, {5, 5, 6, 0}, {1, 1, 1, 0}} {
		got, err := NativeClanAttackDamage(1000, 0, 1000, tc.target, nil)
		if err != nil || got.VictimPower != tc.want || got.OwnMark != tc.mark || got.OwnPower != tc.own || got.UsedRandom {
			t.Fatal(tc, got, err)
		}
	}
}

func TestNativeClanAttackLargeTargetUsesMarkHalfNotFixed50(t *testing.T) {
	got, err := NativeClanAttackDamage(1000, 600, 1000, 500, nil)
	if err != nil || got.VictimPower != 300 || got.OwnMark != 330 || got.OwnPower != 30 {
		t.Fatal(got, err)
	}
}

func TestNativeClanAttackOriginalRandomOnlyAfterAllCaps(t *testing.T) {
	calls := 0
	next := func(min, max int32) (int32, error) {
		calls++
		if min != 1 || max != 10 {
			t.Fatal(min, max)
		}
		return 7, nil
	}
	got, err := NativeClanAttackDamage(0, 0, 1000, 100, next)
	if err != nil || !got.UsedRandom || calls != 1 || got.VictimPower != 7 || got.OwnMark != 8 || got.OwnPower != 1 {
		t.Fatal(got, err, calls)
	}
	if _, err = NativeClanAttackDamage(0, 0, 1000, 100, nil); err == nil {
		t.Fatal("missing original random source fabricated zero")
	}
}

func TestNativeClanAttackRejectsOutOfRangeRandomAndInt32Conversion(t *testing.T) {
	for _, value := range []int32{0, 10} {
		if _, err := NativeClanAttackDamage(0, 0, 1000, 100, func(int32, int32) (int32, error) { return value, nil }); err == nil {
			t.Fatal(value)
		}
	}
	if _, err := NativeClanAttackDamage(20000000000, 10000000000, 20000000000, 10000000000, nil); err == nil {
		t.Fatal("oversized Convert.ToInt32 reward admitted")
	}
}
