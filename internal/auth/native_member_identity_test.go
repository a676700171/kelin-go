package auth

import (
	"context"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeIdentityTestStore struct {
	record     *NativeMemberIdentityRecord
	err        error
	calls      int
	site, user int64
}

func (s *nativeIdentityTestStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*NativeMemberIdentityRecord, error) {
	s.calls++
	s.site, s.user = site, user
	return s.record, s.err
}

func nativeIdentityTestToken(t *testing.T, payload string) legacy.Text {
	t.Helper()
	token, err := legacy.EncodeSIDPayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	return legacy.TextFromString(token)
}

func TestNativeMemberIdentityScopedDigestAndOriginalText(t *testing.T) {
	store := &nativeIdentityTestStore{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001,
		Password: legacy.TextFromString("password"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("ABCD1234EFGH5678")}}
	token := nativeIdentityTestToken(t, "9999_8_01001_unused_abcd1234efgh5678")
	got, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, token)
	if err != nil || got.Outcome != NativeMemberIdentityConfirmed || got.Member == nil || store.site != 1000 || store.user != 1001 {
		t.Fatalf("not confirmed in final selected site: %#v %v", got, err)
	}
	if got.Member.PasswordIdentity().UserIDText.String() != "01001" || !slices.Equal(got.Member.SID1(), token) {
		t.Fatal("identity text/token replaced")
	}
	store.record.Password[0] = 'X'
	token[0] = 'X'
	record := got.Member.Record()
	record.SIDTimeOut[0] = 'X'
	password := got.Member.PasswordIdentity()
	password.UserIDText[0] = 'X'
	if got.Member.Record().Password.String() != "password" || got.Member.Record().SIDTimeOut.String() != "ABCD1234EFGH5678" || got.Member.PasswordIdentity().UserIDText.String() != "01001" {
		t.Fatal("confirmed identity shares mutable buffers")
	}
}

func TestNativeMemberIdentityDenialBeforeConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, payload, digest string
		lock                  int64
		missing               bool
		want                  NativeMemberIdentityOutcome
	}{
		{"missing", "1000_8_1001_unused_digest", "digest", 0, true, NativeMemberIdentityMissing},
		{"locked-before-digest", "1000_8_1001_unused_wrong", "digest", 1, false, NativeMemberIdentityLocked},
		{"empty-stored", "1000_8_1001_unused_", "", 0, false, NativeMemberIdentityExpired},
		{"wrong-digest", "1000_8_1001_unused_wrong", "digest", 0, false, NativeMemberIdentityExpired},
		{"partial-userid", "1000_8_1001", "digest", 0, false, NativeMemberIdentityExpired},
		{"non-one-lock", "1000_8_1001_unused_digest", "digest", 2, false, NativeMemberIdentityConfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &nativeIdentityTestStore{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, LockUser: tc.lock,
				Password: legacy.Text{}, ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString(tc.digest)}}
			if tc.missing {
				store.record = nil
			}
			got, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, nativeIdentityTestToken(t, tc.payload))
			if err != nil || got.Outcome != tc.want || store.calls != 1 || (tc.want != NativeMemberIdentityConfirmed && got.Member != nil) {
				t.Fatalf("wrong denial/lookup order: %#v %v calls=%d", got, err, store.calls)
			}
		})
	}
}

func TestNativeMemberIdentityNoFallbackAndProviderErrors(t *testing.T) {
	for _, payload := range []string{"", "1000_8_0_unused_digest", "1000_8_bad_unused_digest", "1000_8_-1_unused_digest", "too_short"} {
		t.Run(payload, func(t *testing.T) {
			store := &nativeIdentityTestStore{}
			token := legacy.Text{}
			if payload != "" {
				token = nativeIdentityTestToken(t, payload)
			}
			got, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, token)
			if err != nil || got.Member != nil || store.calls != 0 || got.Outcome == NativeMemberIdentityConfirmed {
				t.Fatalf("unauthenticated became identity: %#v %v", got, err)
			}
		})
	}
	token := nativeIdentityTestToken(t, "1000_8_1001_unused_digest")
	for _, store := range []*nativeIdentityTestStore{
		{err: errors.New("private provider error")},
		{record: &NativeMemberIdentityRecord{SiteID: 1002, UserID: 1001}},
		{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: 1002}},
		{record: &NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, SIDTimeOut: legacy.TextFromString("digest")}},
	} {
		got, err := (NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, token)
		if err == nil || got.Member != nil {
			t.Fatal("provider/scope/missing field was accepted")
		}
	}
	if _, err := (NativeMemberIdentityService{}).Verify(context.Background(), 1000, token); !errors.Is(err, ErrNativeMemberIdentityDependencies) {
		t.Fatal(err)
	}
	var absent *NativeMemberIdentity
	if absent.PasswordIdentity() != nil || absent.SID1() != nil || absent.Record().UserID != 0 {
		t.Fatal("nil identity was fabricated")
	}
}
