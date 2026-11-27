package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// All declarations in this overlay are NOTRUN until the parent validates.
func nativeRelationsTestOwner(t *testing.T) *NativeMemberRelationOwner {
	t.Helper()
	store := &nativeIdentityTestStore{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.TextFromString("password"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("digest")}}
	result, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, nativeIdentityTestToken(t, "1000_8_1001_unused_digest"))
	if err != nil {
		t.Fatal(err)
	}
	owner, err := AdmitNativeMemberRelationOwner(result.Member, &SiteInfo{UserID: 1000}, &UserInfo{SiteID: 1000, UserID: 1001, Password: "password", ManagerLevel: "02", SIDTimeOut: "digest"})
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func nativeRelationsTestSteps(trace *[]string) NativeMemberFriendAddSteps {
	add := func(name string) { *trace = append(*trace, name) }
	return NativeMemberFriendAddSteps{
		Lookup: func(legacy.Text) (legacy.Text, bool, error) {
			add("lookup")
			return legacy.TextFromString("target"), true, nil
		},
		TodayCount: func() (int64, error) { add("today-kind0"); return 10, nil }, Locked: func() (int64, error) { add("lock"); return -1, nil },
		Exists: func(int64, int64) (bool, error) { add("exists"); return false, nil }, Insert: func(int64, legacy.Text, int64) error { add("insert"); return nil },
		Notify: func(int64, legacy.Text, legacy.Text) error { add("notify"); return nil }, Action6: func() error { add("action6"); return nil },
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()), 2)
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) { return GetWAPLang(v, legacy.TextFromString("0")) },
	}
}

func TestNativeRelationsOriginalFriendAddOrderAndBlackBranch(t *testing.T) {
	for _, kind := range []string{"0", "1", "2"} {
		t.Run(kind, func(t *testing.T) {
			var trace []string
			p := nativeRelationsTestSteps(&trace)
			out, err := RunNativeMemberFriendAdd(context.Background(), nativeRelationsTestOwner(t), legacy.TextFromString("1002"), legacy.TextFromString(kind), legacy.TextFromString("10"), legacy.TextFromString("owner"), p)
			want := []string{"lookup", "today-kind0", "lock", "exists", "insert"}
			if kind != "1" {
				want = append(want, "notify")
			}
			want = append(want, "action6")
			if err != nil || out.Info != "OK" || !out.Inserted || !out.ActionReturned || out.Notified != (kind != "1") || !reflect.DeepEqual(trace, want) {
				t.Fatalf("%+v %v %v", out, err, trace)
			}
		})
	}
}

func TestNativeRelationsFriendAddBoundaryAndShortCircuit(t *testing.T) {
	for _, tc := range []struct {
		name, target, limit, info string
		count, lock               int64
		found, exists             bool
	}{
		{"equal-limit-adds", "1002", "10", "OK", 10, -1, true, false}, {"over-limit", "1002", "10", "MAX", 11, -1, true, false},
		{"nonnumeric-falls-back10", "1002", "bad", "OK", 10, -1, true, false}, {"uncapped-limit", "1002", "10001", "OK", 10000, -1, true, false},
		{"negative-limit", "1002", "-1", "OK", 0, -1, true, false}, {"missing-before-bad-parse", "1002", "1e2", "NOTUSER", 10, -1, false, false},
		{"self", "1001", "10", "MY", 10, -1, true, false}, {"lock", "1002", "10", "LOCK", 10, 0, true, false}, {"duplicate", "1002", "10", "HASEXIST", 10, -1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var trace []string
			p := nativeRelationsTestSteps(&trace)
			p.Lookup = func(legacy.Text) (legacy.Text, bool, error) { return legacy.TextFromString("target"), tc.found, nil }
			p.TodayCount = func() (int64, error) { return tc.count, nil }
			p.Locked = func() (int64, error) { return tc.lock, nil }
			p.Exists = func(int64, int64) (bool, error) { return tc.exists, nil }
			out, err := RunNativeMemberFriendAdd(context.Background(), nativeRelationsTestOwner(t), legacy.TextFromString(tc.target), legacy.TextFromString("0"), legacy.TextFromString(tc.limit), legacy.TextFromString("owner"), p)
			if err != nil || out.Info != tc.info || out.Inserted != (tc.info == "OK") {
				t.Fatalf("%+v %v", out, err)
			}
		})
	}
}

func TestNativeRelationsFriendAddPartialFailuresNeverFinish(t *testing.T) {
	failure := errors.New("controlled failure")
	for _, step := range []string{"lookup", "today", "lock", "exists", "insert", "notify", "action"} {
		t.Run(step, func(t *testing.T) {
			var trace []string
			p := nativeRelationsTestSteps(&trace)
			switch step {
			case "lookup":
				p.Lookup = func(legacy.Text) (legacy.Text, bool, error) { return nil, false, failure }
			case "today":
				p.TodayCount = func() (int64, error) { return 0, failure }
			case "lock":
				p.Locked = func() (int64, error) { return 0, failure }
			case "exists":
				p.Exists = func(int64, int64) (bool, error) { return false, failure }
			case "insert":
				p.Insert = func(int64, legacy.Text, int64) error { return failure }
			case "notify":
				p.Notify = func(int64, legacy.Text, legacy.Text) error { return failure }
			case "action":
				p.Action6 = func() error { return failure }
			}
			out, err := RunNativeMemberFriendAdd(context.Background(), nativeRelationsTestOwner(t), legacy.TextFromString("1002"), legacy.TextFromString("0"), legacy.TextFromString("10"), legacy.TextFromString("owner"), p)
			if !errors.Is(err, failure) || out.ActionReturned || out.Inserted != (step == "notify" || step == "action") {
				t.Fatalf("%+v %v", out, err)
			}
		})
	}
}

func TestNativeRelationsOwnerRequiresActualMatchedAdmission(t *testing.T) {
	owner := nativeRelationsTestOwner(t)
	if owner.Owns(9999, 1001) || owner.Owns(1000, 9999) || !owner.Owns(1000, 1001) {
		t.Fatal("owner widened")
	}
	if _, err := AdmitNativeMemberRelationOwner(nil, &SiteInfo{UserID: 1000}, &UserInfo{SiteID: 1000, UserID: 1001}); err == nil {
		t.Fatal("fabricated owner")
	}
	record := owner.member.Record()
	user := &UserInfo{SiteID: 1000, UserID: 1001, Password: record.Password.String(), ManagerLevel: record.ManagerLevel.String(), SIDTimeOut: record.SIDTimeOut.String()}
	for _, field := range []string{"site", "user", "password", "timeout", "level", "lock"} {
		copy := *user
		switch field {
		case "site":
			copy.SiteID = 9999
		case "user":
			copy.UserID = 9999
		case "password":
			copy.Password = "changed"
		case "timeout":
			copy.SIDTimeOut = "changed"
		case "level":
			copy.ManagerLevel = "00"
		case "lock":
			copy.LockUser = 1
		}
		if _, err := AdmitNativeMemberRelationOwner(owner.member, &SiteInfo{UserID: 1000}, &copy); err == nil {
			t.Fatal(field)
		}
	}
}
