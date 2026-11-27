package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeGroupExpiryTestStore struct {
	calls   int
	receipt NativeGroupExpiryReceipt
	err     error
}

func (s *nativeGroupExpiryTestStore) ClearGroupExpiredIdentity(context.Context, *NativeMemberRelationOwner) (NativeGroupExpiryReceipt, error) {
	s.calls++
	return s.receipt, s.err
}

func nativeGroupExpiryTestNow() time.Time {
	return time.Date(2026, 11, 19, 13, 14, 15, 0, legacy.Shanghai())
}

func nativeGroupExpiryTestMin(t *testing.T) time.Time {
	t.Helper()
	minimum := NewWAPUserModel().EndTime
	end, err := legacy.CLRBusinessDateTime(minimum, 0)
	if err != nil || end.Ticks != 0 {
		t.Fatalf("original constructor did not preserve CLR MinValue: %+v %v", end, err)
	}
	return minimum
}

func TestNativeGroupExpiryDisplayLatestRoundedDaysAndClear(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration time.Duration
		days     string
		clear    bool
	}{
		{"future-half", 12 * time.Hour, "1", false},
		{"future-below-half", 12*time.Hour - time.Second, "0", true},
		{"now", 0, "0", true},
		{"past-half", -12 * time.Hour, "-1", true},
		{"past-day", -24 * time.Hour, "-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, user := nativeGroupBuyTestAccount(t, false)
			user.EndTime = nativeGroupExpiryTestNow().Add(tc.duration)
			store := &nativeGroupExpiryTestStore{receipt: NativeGroupExpiryReceipt{Attempted: true, Committed: true, ReadBackVerified: true, Rows: 1}}
			d, err := NewNativeGroupExpiryDisplay(store, nativeGroupExpiryTestNow)
			if err != nil {
				t.Fatal(err)
			}
			out, err := d.Display(context.Background(), owner, user, legacy.TextFromString("2"))
			label := " \u8fd8\u6709:"
			if tc.clear {
				label = " \u5df2\u8fc7:"
			}
			want := "\u6709\u6548\u671f\u81f3:" + user.EndTime.Format("2006-01-02") + label + tc.days + "\u5929"
			if err != nil || !out.Confirmed || out.Text != want || (store.calls == 1) != tc.clear || out.RetryForbidden != tc.clear {
				t.Fatalf("%+v %v calls=%d", out, err, store.calls)
			}
		})
	}
}

func TestNativeGroupExpiryOwnerAndMinShortcutsNeverNeedSQLOrClock(t *testing.T) {
	for _, master := range []bool{false, true} {
		owner, user := nativeGroupBuyTestAccount(t, master)
		if !master {
			user.EndTime = nativeGroupExpiryTestMin(t)
		}
		out, err := (&NativeGroupExpiryDisplay{}).Display(context.Background(), owner, user, nil)
		if err != nil || !out.Confirmed || out.Text != "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650" || out.Receipt != nil || out.RetryForbidden {
			t.Fatal(out, err)
		}
	}
}

func TestNativeGroupExpiryPartialOrUnconfirmedClearCannotRenderSuccess(t *testing.T) {
	for _, committed := range []bool{false, true} {
		owner, user := nativeGroupBuyTestAccount(t, false)
		user.EndTime = nativeGroupExpiryTestNow().Add(-time.Hour)
		store := &nativeGroupExpiryTestStore{receipt: NativeGroupExpiryReceipt{Attempted: true, Committed: committed, Rows: 1}}
		if !committed {
			store.err = errors.New("synthetic execution failure")
		}
		d, _ := NewNativeGroupExpiryDisplay(store, nativeGroupExpiryTestNow)
		out, err := d.Display(context.Background(), owner, user, nil)
		var failure *NativeGroupExpiryFailure
		if !errors.As(err, &failure) || out.Confirmed || out.Text != "" || out.Receipt == nil || !out.Receipt.Partial || !out.RetryForbidden || store.calls != 1 {
			t.Fatal(out, err)
		}
		if failure.Receipt.Committed != committed {
			t.Fatal("partial autocommit proof changed", failure.Receipt)
		}
	}
}

func TestNativeGroupExpiryPreservesConfirmedNoOpAndRejectsForgedOwner(t *testing.T) {
	owner, user := nativeGroupBuyTestAccount(t, false)
	user.EndTime = nativeGroupExpiryTestNow().Add(-time.Hour)
	store := &nativeGroupExpiryTestStore{receipt: NativeGroupExpiryReceipt{Attempted: true, Committed: true, ReadBackVerified: true, NoOp: true}}
	d, _ := NewNativeGroupExpiryDisplay(store, nativeGroupExpiryTestNow)
	out, err := d.Display(context.Background(), owner, user, nil)
	if err != nil || !out.Confirmed || !out.Receipt.NoOp || !strings.Contains(out.Text, " \u5df2\u8fc7:0\u5929") {
		t.Fatal(out, err)
	}
	user.Password = "not-the-admitted-owner"
	if _, err = d.Display(context.Background(), owner, user, nil); err == nil || store.calls != 1 {
		t.Fatal("forged loaded row reached DML", err, store.calls)
	}
}

func TestNativeGroupBuyExpiryExactlyOriginalVisibleBranches(t *testing.T) {
	for _, info := range []string{"OK", "CLOSE", "NOTRIGHT", "MASTERNO"} {
		if NativeGroupBuyShowsIdentity(info) {
			t.Fatal("hidden form reached expiry", info)
		}
	}
	for _, info := range []string{"", "PWERR", "NUM", "NOTUSER", "NOTMONEY", "WAITING"} {
		if !NativeGroupBuyShowsIdentity(info) {
			t.Fatal("original form lost expiry", info)
		}
	}
}

func TestNativeGroupExpiryAnonymousOnlyMinShortcutAndFactory(t *testing.T) {
	for _, user := range []*UserInfo{nil, {UserID: 0, EndTime: nativeGroupExpiryTestMin(t)}} {
		out, err := NativeGroupGuestExpiryDisplay(user)
		if err != nil || !out.Confirmed || out.Receipt != nil {
			t.Fatal(out, err)
		}
	}
	if _, err := NativeGroupGuestExpiryDisplay(&UserInfo{UserID: 0, EndTime: nativeGroupExpiryTestNow()}); err == nil {
		t.Fatal("non-Min anonymous bypassed real owner")
	}
	if _, err := NewNativeGroupExpiryDisplay(nil, nativeGroupExpiryTestNow); err == nil {
		t.Fatal("missing storage factory accepted")
	}
}

func TestNativeGroupExpiryUTCZeroIsNotCLRMin(t *testing.T) {
	// UTC zero is an instant; the original model minimum is a Shanghai civil time.
	end, err := legacy.CLRBusinessDateTime(time.Time{}, 0)
	if err != nil || end.Ticks == 0 {
		t.Fatalf("UTC fixture unexpectedly represents CLR MinValue: %+v %v", end, err)
	}
	owner, user := nativeGroupBuyTestAccount(t, false)
	user.EndTime = time.Time{}
	out, err := (&NativeGroupExpiryDisplay{}).Display(context.Background(), owner, user, nil)
	if !errors.Is(err, ErrNativeGroupExpiryDisplay) || out.Confirmed || out.Receipt != nil {
		t.Fatal("non-Min member bypassed the real clock dependency", out, err)
	}
	out, err = NativeGroupGuestExpiryDisplay(&UserInfo{UserID: 0, EndTime: time.Time{}})
	if !errors.Is(err, ErrNativeGroupExpiryDisplay) || out.Confirmed || out.Receipt != nil {
		t.Fatal("non-Min guest bypassed admission", out, err)
	}
}
