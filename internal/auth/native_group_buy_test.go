package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeGroupBuyTestStore struct {
	price, elapsed int64
	missing        bool
	fail           string
	trace          []string
	update         legacy.Text
	log            NativeGroupBuyLog
}

func (s *nativeGroupBuyTestStore) ReadGroupBuyIdentity(_ context.Context, id int64) (*WAPSmallTypeModel, error) {
	s.trace = append(s.trace, "identity")
	if s.missing {
		return nil, nil
	}
	return &WAPSmallTypeModel{ID: id, SiteID: 1000, Rank: s.price, SubclassName: legacy.TextFromString("synthetic group")}, nil
}
func (s *nativeGroupBuyTestStore) GroupBuyElapsed(context.Context, *NativeMemberRelationOwner, string) (int64, error) {
	s.trace = append(s.trace, "elapsed")
	return s.elapsed, nil
}
func (s *nativeGroupBuyTestStore) UpdateGroupBuyIdentity(_ context.Context, _ *NativeMemberRelationOwner, v legacy.Text) (NativeGroupBuyReceipt, error) {
	s.trace = append(s.trace, "update")
	s.update = v
	r := NativeGroupBuyReceipt{Stage: "identity update", Attempted: true, Committed: true, ReadBackVerified: s.fail != "update", Rows: 1}
	if s.fail == "update" {
		return r, errors.New("controlled update readback failure")
	}
	return r, nil
}
func (s *nativeGroupBuyTestStore) SaveGroupBuyRMBLog(_ context.Context, _ *NativeMemberRelationOwner, v NativeGroupBuyLog) (NativeGroupBuyReceipt, error) {
	s.trace = append(s.trace, "log")
	s.log = v
	r := NativeGroupBuyReceipt{Stage: "RMB log", Attempted: true, Committed: s.fail != "log", ReadBackVerified: s.fail != "log", Rows: 1, RecordID: 17}
	if s.fail == "log" {
		return r, errors.New("controlled log failure")
	}
	return r, nil
}

func nativeGroupBuyTestAccount(t *testing.T, master bool) (*NativeMemberRelationOwner, *UserInfo) {
	t.Helper()
	uid := int64(1001)
	if master {
		uid = 1000
	}
	password := legacy.MD5("synthetic-password")
	store := &nativeIdentityTestStore{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: uid, Password: legacy.TextFromString(password), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("digest")}}
	identity, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, nativeIdentityTestToken(t, fmt.Sprintf("1000_8_%d_unused_digest", uid)))
	if err != nil {
		t.Fatal(err)
	}
	user := &UserInfo{SiteID: 1000, UserID: uid, Password: password, ManagerLevel: "02", SIDTimeOut: "digest", SessionTimeout: 102, EndTime: time.Date(2026, 11, 22, 12, 0, 0, 0, legacy.Shanghai())}
	user.RMB, err = legacy.ParseDecimal("50000.0000")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := AdmitNativeMemberRelationOwner(identity.Member, &SiteInfo{UserID: 1000}, user)
	if err != nil {
		t.Fatal(err)
	}
	return owner, user
}

func nativeGroupBuyTestController(s *nativeGroupBuyTestStore) NativeGroupBuyController {
	return NativeGroupBuyController{Store: s, Now: func() time.Time { return time.Date(2026, 11, 19, 13, 14, 15, 0, legacy.Shanghai()) }, DecodeBackURL: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("/myfile.html?siteid=1000"), nil }}
}
func nativeGroupBuyTestInput() NativeGroupBuyInput {
	x := legacy.TextFromString
	return NativeGroupBuyInput{Action: x("add"), ChangePW: x("synthetic-password"), ToID: x("102"), Num: x("2"), CheckIPTime: x("0"), Nickname: "synthetic actor", IP: "127.0.0.1"}
}

func TestNativeGroupBuyFourVIPTargetsUseStoredPriceAndLatestLog(t *testing.T) {
	for _, id := range []int64{102, 104, 105, 106} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			owner, user := nativeGroupBuyTestAccount(t, false)
			store := &nativeGroupBuyTestStore{price: 7}
			in := nativeGroupBuyTestInput()
			in.ToID = legacy.TextFromString(fmt.Sprint(id))
			out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error { store.trace = append(store.trace, "visit"); return nil })
			if err != nil || out.Info != "OK" || out.Price != 14 || out.Num != "2" || !out.VisitReached || len(out.Receipts) != 2 || !reflect.DeepEqual(store.trace, []string{"identity", "update", "log", "visit"}) {
				t.Fatalf("%+v %v %v", out, err, store.trace)
			}
			if store.log.GroupID != id || store.log.Amount != 14 || store.log.OrderID != "20261119011415-1001" || store.log.Nickname != in.Nickname || store.log.IP != in.IP {
				t.Fatalf("latest typed RMB log mismatch: %+v", store.log)
			}
			if !strings.Contains(store.update.String(), fmt.Sprintf("RMB=RMB-14,sessiontimeout=%d", id)) {
				t.Fatal("stored price/identity not used", store.update.String())
			}
		})
	}
}

func TestNativeGroupBuyOriginalMonthsAndPaymentBranches(t *testing.T) {
	for _, tc := range []struct {
		name, num, password, balance, info string
		price, elapsed                     int64
		master, submit                     bool
	}{
		{"preview", "2", "synthetic-password", "100", "", 7, 0, false, false},
		{"nonnumeric-default", "bad", "synthetic-password", "100", "OK", 7, 0, false, true},
		{"exponent-nonnumeric-default", "1e2", "synthetic-password", "100", "OK", 7, 0, false, true},
		{"above100-becomes1000", "101", "synthetic-password", "50000", "OK", 7, 0, false, true},
		{"zero-month-closed", "0", "synthetic-password", "100", "CLOSE", 7, 0, false, true},
		{"closed-price", "2", "synthetic-password", "100", "CLOSE", 0, 0, false, true},
		{"master-before-password", "2", "wrong", "100", "MASTERNO", 7, 0, true, true},
		{"password-before-wait", "2", "wrong", "100", "PWERR", 7, 0, false, true},
		{"wait-before-balance", "2", "synthetic-password", "0", "WAITING", 7, 0, false, true},
		{"insufficient", "2", "synthetic-password", "1", "NOTMONEY", 7, 30, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, user := nativeGroupBuyTestAccount(t, tc.master)
			var err error
			user.RMB, err = legacy.ParseDecimal(tc.balance)
			if err != nil {
				t.Fatal(err)
			}
			store := &nativeGroupBuyTestStore{price: tc.price, elapsed: tc.elapsed}
			in := nativeGroupBuyTestInput()
			in.Num = legacy.TextFromString(tc.num)
			in.ChangePW = legacy.TextFromString(tc.password)
			if !tc.submit {
				in.Action = legacy.Text{}
			}
			if tc.name == "wait-before-balance" || tc.name == "insufficient" {
				in.CheckIPTime = legacy.TextFromString("10")
			}
			out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error { store.trace = append(store.trace, "visit"); return nil })
			if err != nil || out.Info != tc.info || out.VisitReached != tc.submit {
				t.Fatalf("%+v %v", out, err)
			}
			if tc.info != "OK" && len(out.Receipts) != 0 {
				t.Fatal("denied/preview charged", out)
			}
			if (tc.name == "nonnumeric-default" || tc.name == "exponent-nonnumeric-default") && (out.Num != "1" || out.Price != 7) {
				t.Fatal("original nonnumeric fallback changed", out)
			}
			if tc.name == "above100-becomes1000" && (out.Num != "1000" || out.Price != 7000) {
				t.Fatal("original >100 rule changed", out)
			}
		})
	}
}

func TestNativeGroupBuyExpiryUsesRawIdentityAndThirtyDayMonths(t *testing.T) {
	for _, tc := range []struct {
		id   string
		end  time.Time
		want string
	}{
		{"102", time.Date(2026, 11, 22, 12, 0, 0, 0, legacy.Shanghai()), "2027/1/21 12:00:00"},
		{"0102", time.Date(2026, 11, 22, 12, 0, 0, 0, legacy.Shanghai()), "2027/1/18 13:14:15"},
		{"104", time.Date(2026, 11, 22, 12, 0, 0, 0, legacy.Shanghai()), "2027/1/18 13:14:15"},
		{"102", time.Date(2026, 11, 18, 12, 0, 0, 0, legacy.Shanghai()), "2027/1/18 13:14:15"},
	} {
		owner, user := nativeGroupBuyTestAccount(t, false)
		user.EndTime = tc.end
		store := &nativeGroupBuyTestStore{price: 7}
		in := nativeGroupBuyTestInput()
		in.ToID = legacy.TextFromString(tc.id)
		out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error { return nil })
		if err != nil || out.Info != "OK" || !strings.Contains(store.update.String(), "endtime='"+tc.want+"'") {
			t.Fatalf("%+v %v %s", out, err, store.update.String())
		}
	}
}

func TestNativeGroupBuyPartialEffectsNeverRetryOrReachLaterStage(t *testing.T) {
	for _, fail := range []string{"update", "log", "visit"} {
		owner, user := nativeGroupBuyTestAccount(t, false)
		store := &nativeGroupBuyTestStore{price: 7, fail: fail}
		out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, nativeGroupBuyTestInput(), func() error {
			store.trace = append(store.trace, "visit")
			if fail == "visit" {
				return errors.New("controlled Visit failure")
			}
			return nil
		})
		var failure *NativeGroupBuyFailure
		if !errors.As(err, &failure) || !failure.RetryForbidden || !out.RetryForbidden || len(out.Receipts) == 0 || !out.Receipts[0].Committed {
			t.Fatalf("lost debit/partial boundary: %+v %v", out, err)
		}
		if fail == "update" && (len(store.trace) != 2 || out.VisitReached) || fail == "log" && (len(store.trace) != 3 || out.VisitReached) {
			t.Fatal("later stage/retry executed", store.trace)
		}
		if fail == "visit" && (out.Info != "OK" || len(out.Receipts) != 2) {
			t.Fatal("completed debit/log lost on Visit error", out)
		}
	}
}

func TestNativeGroupBuyMissingForgedAndInvalidInputDoNotWrite(t *testing.T) {
	owner, user := nativeGroupBuyTestAccount(t, false)
	store := &nativeGroupBuyTestStore{price: 7, missing: true}
	out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, nativeGroupBuyTestInput(), func() error { t.Fatal("missing identity Visit"); return nil })
	if !errors.Is(err, ErrNativeGroupBuyMissing) || len(out.Receipts) != 0 {
		t.Fatal(out, err)
	}
	store = &nativeGroupBuyTestStore{price: 7}
	user.Password = "forged"
	_, err = nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, nativeGroupBuyTestInput(), func() error { return nil })
	if err == nil || len(store.trace) != 0 {
		t.Fatal("caller profile bypassed admission", err)
	}
	owner, user = nativeGroupBuyTestAccount(t, false)
	in := nativeGroupBuyTestInput()
	// IsNumeric parses Int64; this value passes it but overflows the following Int32 parse.
	in.Num = legacy.TextFromString("2147483648")
	_, err = nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error { t.Fatal("invalid int Visit"); return nil })
	if err == nil || len(store.trace) != 0 {
		t.Fatal("original numeric/Int32 distinction changed", err, store.trace)
	}
}
