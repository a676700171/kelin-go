package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeOperationStoreFixture struct {
	flag      legacy.Text
	calls     []string
	keys      []NativeAdminOperationKey
	confirmed bool
	failAt    string
}

func (f *nativeOperationStoreFixture) VisitAdminOperation(_ context.Context, k NativeAdminOperationKey) error {
	f.calls = append(f.calls, "visit")
	f.keys = append(f.keys, k)
	if f.failAt == "visit" {
		return errors.New("visit failed")
	}
	return nil
}

func (f *nativeOperationStoreFixture) ReadAdminOperationFlag(_ context.Context, k NativeAdminOperationKey) (legacy.Text, error) {
	f.calls = append(f.calls, "read")
	f.keys = append(f.keys, k)
	if f.failAt == "read" {
		return nil, errors.New("read failed")
	}
	return f.flag, nil
}

func (f *nativeOperationStoreFixture) AppendAdminOperationApproval(_ context.Context, k NativeAdminOperationKey, old legacy.Text) (bool, error) {
	f.calls = append(f.calls, "append")
	f.keys = append(f.keys, k)
	if !reflect.DeepEqual(old, f.flag) {
		return false, errors.New("wrong previous flag")
	}
	if f.failAt == "append" {
		return false, errors.New("append failed")
	}
	if f.confirmed {
		f.flag = legacy.TextFromString(old.String() + "ADMPASS,")
	}
	return f.confirmed, nil
}

func nativeOperationFixture() (NativeAdminOperationService, *NativeAdminOperationIdentity, *nativeOperationStoreFixture) {
	f := &nativeOperationStoreFixture{flag: legacy.TextFromString("CPASS,"), confirmed: true}
	s := NativeAdminOperationService{Store: f, CheckCode: legacy.Text{}, IndexOf: func(a, b legacy.Text) (int, error) {
		return strings.Index(a.String(), b.String()), nil
	}}
	u := &NativeAdminOperationIdentity{SiteID: 7, UserID: 8, ManagerLevel: legacy.TextFromString("01"), Password: legacy.TextFromString(legacy.MD5("pass"))}
	return s, u, f
}

func TestNativeAdminOperationAuthenticationAndPermission(t *testing.T) {
	s, u, f := nativeOperationFixture()
	for _, identity := range []*NativeAdminOperationIdentity{nil, {SiteID: 7}, {UserID: 8}} {
		got, err := s.Authorize(context.Background(), identity, "127.0.0.1", legacy.Text{})
		if err != nil || got.Outcome != NativeAdminOperationLoginRequired {
			t.Fatal(got, err)
		}
	}
	u.ManagerLevel = legacy.TextFromString("02")
	u.ClassAdmins = legacy.TextFromString("18|80")
	got, err := s.Authorize(context.Background(), u, "127.0.0.1", legacy.Text{})
	if err != nil || got.Outcome != NativeAdminOperationForbidden || len(f.calls) != 0 {
		t.Fatal(got, err, f.calls)
	}
	u.ClassAdmins = legacy.TextFromString("18|8|80")
	got, err = s.Authorize(context.Background(), u, "127.0.0.1", legacy.Text{})
	if err != nil || got.Outcome != NativeAdminOperationPasswordRequired {
		t.Fatal(got, err)
	}
}

func TestNativeAdminOperationPasswordAndPersistence(t *testing.T) {
	s, u, f := nativeOperationFixture()
	got, err := s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
	if err != nil || got.Outcome != NativeAdminOperationGranted || got.SiteID != 7 || got.UserID != 8 {
		t.Fatal(got, err)
	}
	if !reflect.DeepEqual(f.calls, []string{"visit", "read", "append"}) || f.flag.String() != "CPASS,ADMPASS," {
		t.Fatal(f.calls, f.flag.String())
	}
	for _, k := range f.keys {
		if k != (NativeAdminOperationKey{SiteID: 7, UserID: 8, IP: "127.0.0.1"}) {
			t.Fatal(k)
		}
	}
	f.calls = nil
	got, err = s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("wrong"))
	if err != nil || got.Outcome != NativeAdminOperationGranted || !reflect.DeepEqual(f.calls, []string{"visit", "read"}) {
		t.Fatal(got, err, f.calls)
	}
	f.calls = nil
	got, err = s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
	if err != nil || got.Outcome != NativeAdminOperationGranted || f.flag.String() != "CPASS,ADMPASS,ADMPASS," {
		t.Fatal(got, err, f.flag.String())
	}
}

func TestNativeAdminOperationMasterCodeAndPlainFallback(t *testing.T) {
	for _, tc := range []struct {
		name, role, code, password, submitted string
		want                                  NativeAdminOperationOutcome
	}{
		{"master code", "00", "ExactCODE", "plain", "ExactCODE", NativeAdminOperationGranted},
		{"master code case", "00", "ExactCODE", "plain", "exactcode", NativeAdminOperationPasswordRejected},
		{"master no fallback", "00", "ExactCODE", "plain", "plain", NativeAdminOperationPasswordRejected},
		{"non master", "01", "ExactCODE", "plain", "PLAIN", NativeAdminOperationGranted},
		{"plain fallback", "00", "", "Plain", "pLAIN", NativeAdminOperationGranted},
		{"sixteen plaintext denied", "01", "", "abcdefghijklmnop", "abcdefghijklmnop", NativeAdminOperationPasswordRejected},
		{"wrong password", "01", "", "plain", "wrong", NativeAdminOperationPasswordRejected},
		{"no password", "01", "", "plain", "", NativeAdminOperationPasswordRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, u, f := nativeOperationFixture()
			s.CheckCode, u.ManagerLevel, u.Password = legacy.TextFromString(tc.code), legacy.TextFromString(tc.role), legacy.TextFromString(tc.password)
			got, err := s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString(tc.submitted))
			if err != nil || got.Outcome != tc.want {
				t.Fatal(got, err)
			}
			if tc.want != NativeAdminOperationGranted && strings.Contains(f.flag.String(), "ADMPASS,") {
				t.Fatal("unexpected approval")
			}
		})
	}
}

func TestNativeAdminOperationStorageFailureNeverGrants(t *testing.T) {
	for _, phase := range []string{"visit", "read", "append", "unconfirmed", "null flag"} {
		t.Run(phase, func(t *testing.T) {
			s, u, f := nativeOperationFixture()
			f.failAt = phase
			if phase == "unconfirmed" {
				f.confirmed = false
			}
			if phase == "null flag" {
				f.flag = nil
			}
			got, err := s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
			if err == nil || got.Outcome == NativeAdminOperationGranted || got.SiteID != 0 || got.UserID != 0 {
				t.Fatal(got, err)
			}
		})
	}
}

func TestNativeAdminOperationLockedOrMissingDependenciesNeverGrants(t *testing.T) {
	s, u, f := nativeOperationFixture()
	u.LockUser = 1
	got, err := s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
	if err != nil || got.Outcome != NativeAdminOperationForbidden || len(f.calls) != 0 {
		t.Fatal(got, err, f.calls)
	}
	u.LockUser = 0
	s.IndexOf = nil
	got, err = s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
	if !errors.Is(err, ErrNativeAdminOperationDependencies) || got.Outcome == NativeAdminOperationGranted || len(f.calls) != 0 {
		t.Fatal(got, err, f.calls)
	}
	s, u, f = nativeOperationFixture()
	s.Store = nil
	got, err = s.Authorize(context.Background(), u, "127.0.0.1", legacy.TextFromString("pass"))
	if !errors.Is(err, ErrNativeAdminOperationDependencies) || got.Outcome == NativeAdminOperationGranted || len(f.calls) != 0 {
		t.Fatal(got, err, f.calls)
	}
}
