package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/repository"
)

type nativePublicAccountAdapterFixture struct {
	account *repository.NativeMemberPublicAccount
	err     error
	calls   int
	site    int64
}

func (f *nativePublicAccountAdapterFixture) FindMemberLoginPublicAccount(_ context.Context, site int64) (*repository.NativeMemberPublicAccount, error) {
	f.calls++
	f.site = site
	return f.account, f.err
}

func TestNativeMemberPublicAccountsAdapterMapping(t *testing.T) {
	f := &nativePublicAccountAdapterFixture{account: &repository.NativeMemberPublicAccount{SiteID: 1000, ID: "actual-wx-name", Name: "actual-public-name"}}
	got, err := (NativeMemberLoginPublicAccountsAdapter{Storage: f}).FindMemberLoginPublicAccount(context.Background(), 1000)
	if err != nil || got.ID != "actual-wx-name" || got.Name != "actual-public-name" || f.calls != 1 || f.site != 1000 {
		t.Fatalf("public mapping: %#v %v", got, err)
	}
	f.account.ID = "changed"
	if got.ID != "actual-wx-name" {
		t.Fatal("display result aliases source")
	}
}

func TestNativeMemberPublicAccountsAdapterNoFakeAbsence(t *testing.T) {
	for _, tc := range []struct {
		name      string
		fixture   *nativePublicAccountAdapterFixture
		wantError bool
	}{
		{"confirmed-empty", &nativePublicAccountAdapterFixture{}, false},
		{"query-error", &nativePublicAccountAdapterFixture{err: errors.New("storage failed")}, true},
		{"wrong-site", &nativePublicAccountAdapterFixture{account: &repository.NativeMemberPublicAccount{SiteID: 9}}, true},
		{"invalid-ID", &nativePublicAccountAdapterFixture{account: &repository.NativeMemberPublicAccount{SiteID: 1000, ID: string([]byte{0xff})}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (NativeMemberLoginPublicAccountsAdapter{Storage: tc.fixture}).FindMemberLoginPublicAccount(context.Background(), 1000)
			if (err != nil) != tc.wantError || got != nil || tc.fixture.calls != 1 {
				t.Fatalf("fake lookup result: %#v %v", got, err)
			}
		})
	}
	for _, storage := range []NativeMemberLoginPublicAccountStorage{nil, (*nativePublicAccountAdapterFixture)(nil)} {
		if got, err := (NativeMemberLoginPublicAccountsAdapter{Storage: storage}).FindMemberLoginPublicAccount(context.Background(), 1000); got != nil || err == nil {
			t.Fatal("nil storage interpreted as unconfigured site")
		}
	}
}
