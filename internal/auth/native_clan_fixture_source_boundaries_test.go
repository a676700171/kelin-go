package auth

import (
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeClanPurchaseMinusSubstringReturnsNUMBeforeWaitingEvenSyntheticNumeric(t *testing.T) {
	for _, kind := range []NativeClanPurchaseKind{NativeClanPurchasePower, NativeClanPurchaseMembers, NativeClanPurchaseAdminPower} {
		for _, spelling := range []string{"bad-long-but-numeric-fixture", "same-unparsed-fixture", "-0", "-5", "5-"} {
			in, steps, events := nativeClanPurchaseRunFixture()
			in.Kind = kind
			in.Balance = 0
			in.ToMoney = legacy.TextFromString(spelling)
			steps.Numeric = func(value legacy.Text) (bool, error) {
				if value.String() != spelling {
					t.Fatal("numeric input spelling changed", value.String())
				}
				*events = append(*events, "numeric")
				return true, nil
			}
			steps.Waiting = func() (bool, error) { t.Fatal("minus branch reached waiting"); return true, nil }
			steps.Members = func(int64, int64) error { t.Fatal("minus branch wrote members"); return nil }
			steps.Power = func(int64, int64) error { t.Fatal("minus branch wrote power"); return nil }
			steps.AdminPower = func(int64, int64) error { t.Fatal("minus branch wrote administrator power"); return nil }
			out, err := RunNativeClanPurchase(in, steps)
			if err != nil || out != (NativeClanPurchaseRunResult{Info: "NUM"}) || !reflect.DeepEqual(*events, []string{"numeric", "visit"}) {
				t.Fatalf("kind=%s spelling=%q out=%+v err=%v events=%v", kind, spelling, out, err, *events)
			}
		}
	}
}

func TestNativeClanSiteManagerPreservesDoubleWrappedRoleMatching(t *testing.T) {
	for _, tc := range []struct {
		id      int64
		role    string
		allowed bool
	}{
		{0, "", false}, {1000, "", true}, {1000, "00", true}, {1000, "01", true}, {1000, "03", false}, {1000, "04", false},
	} {
		var calls [][2]string
		index := func(haystack, needle legacy.Text) (int, error) {
			calls = append(calls, [2]string{haystack.String(), needle.String()})
			return strings.Index(haystack.String(), needle.String()), nil
		}
		got, err := NativeClanSiteManager(&UserInfo{UserID: tc.id, ManagerLevel: tc.role}, index)
		if err != nil || got != tc.allowed {
			t.Fatalf("input=%+v got=%v err=%v", tc, got, err)
		}
		if tc.id == 0 {
			if calls != nil {
				t.Fatal("guest reached role matcher", calls)
			}
			continue
		}
		want := [][2]string{{"||", "|1000|"}, {"||00|01||", "|" + tc.role + "|"}}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("role=%q calls=%v want=%v", tc.role, calls, want)
		}
	}
}
