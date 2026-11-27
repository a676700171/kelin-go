package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeOperationAccountsFixture struct {
	models  map[int64]*auth.UserModel
	reads   []int64
	failure error
}

func (f *nativeOperationAccountsFixture) FindAdminByID(_ context.Context, id int64) (*auth.Account, error) {
	f.reads = append(f.reads, id)
	if f.failure != nil {
		return nil, f.failure
	}
	m := f.models[id]
	if m == nil {
		return nil, nil
	}
	return &auth.Account{Profile: m}, nil
}

func TestNativeAdminOperationAccountsPreservesOwnerAndSuperadminScope(t *testing.T) {
	for _, tc := range []struct {
		name, level        string
		actorSite, actorID int64
		allowed            bool
		reads              []int64
	}{
		{"owner", "01", 7, 7, true, []int64{7}},
		{"site admin", "01", 7, 9, true, []int64{9, 7}},
		{"cross site manager", "01", 8, 9, false, []int64{9}},
		{"superadmin target", "00", 1, 9, true, []int64{9, 7}},
		{"ordinary member", "02", 7, 9, false, []int64{9}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{7: {UserID: 7, SiteID: 7, ManagerLevel: "01"}, 9: {UserID: 9, SiteID: tc.actorSite, ManagerLevel: tc.level}}}
			actor, owner, allowed, err := loadNativeAdminOperationAccounts(context.Background(), f, 7, tc.actorID)
			if err != nil || actor == nil || allowed != tc.allowed || !reflect.DeepEqual(f.reads, tc.reads) {
				t.Fatal(allowed, err, f.reads)
			}
			if allowed && (owner == nil || owner.UserID != 7 || owner.SiteID != 7) {
				t.Fatal("missing authoritative site owner")
			}
		})
	}
}

func TestNativeAdminOperationAccountsLockedMissingAndMalformedNeverAuthorize(t *testing.T) {
	for _, tc := range []string{"missing", "actor locked", "owner locked", "wrong owner", "read failed"} {
		t.Run(tc, func(t *testing.T) {
			f := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{7: {UserID: 7, SiteID: 7, ManagerLevel: "01"}, 9: {UserID: 9, SiteID: 7, ManagerLevel: "01"}}}
			switch tc {
			case "missing":
				delete(f.models, 9)
			case "actor locked":
				f.models[9].LockUser = 1
			case "owner locked":
				f.models[7].LockUser = 1
			case "wrong owner":
				f.models[7].SiteID = 8
			case "read failed":
				f.failure = errors.New("controlled lookup failure")
			}
			_, _, allowed, _ := loadNativeAdminOperationAccounts(context.Background(), f, 7, 9)
			if allowed {
				t.Fatal("invalid or locked account was approved")
			}
		})
	}
}

func TestNativeAdminDirectOperationFactoryUsesAuthoritativeOwnerCookieAndFilter(t *testing.T) {
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{
		7: {UserID: 7, SiteID: 7, ManagerLevel: "01", SiteMoneyName: "owner money", SiteList: 3, CharFilter: "private"},
		9: {UserID: 9, SiteID: 1, ManagerLevel: "00", Password: legacy.MD5("pass")},
	}}
	settings := adminAuthenticationTestSettings(t, map[string]string{"KL_In": "global", "KL_Filter_All": "all"})
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	clockCalls := 0
	now := func() time.Time {
		clockCalls++
		return time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC)
	}
	request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/sitedefaults.html?siteid=99&userid=88&level=01", nil)
	factory := newDirectNativeAdminOperationFactory(accounts, settings, matching, now)
	services, err := factory(context.Background(), 7, 9, request)
	if err != nil || services.Identity == nil || services.Identity.SiteID != 7 || services.Identity.UserID != 9 || services.Identity.ManagerLevel.String() != "00" || services.Identity.ScopeDenied ||
		services.MoneyName != "owner money" || len(services.Instance) != 0 || !reflect.DeepEqual(accounts.reads, []int64{9, 7}) {
		t.Fatal("direct factory used a Runtime/posted identity or lost real owner", services, err, accounts.reads)
	}
	if _, ok := services.Authorization.(nativeAdminCookieOperation); !ok {
		t.Fatal("direct factory substituted ADMPASS/Visit authorization")
	}
	if clockCalls != 0 {
		t.Fatal("constructing services evaluated password clock")
	}
	input := legacy.TextFromString("global all private [sid] [url <>&")
	want, err := (legacy.InputFilter{KLIn: "global", KLFilterAll: "all", HasSite: true, SiteList: 3, SiteFilter: "private", Manager: true}).WAP(input)
	if err != nil {
		t.Fatal(err)
	}
	got, err := services.Normalize(input)
	if err != nil || !reflect.DeepEqual(got, want) || !strings.Contains(got.String(), "private [sid] [url") {
		t.Fatal("direct business filter changed owner/manager semantics", got, want, err)
	}
	if _, err := services.Normalize(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("direct filter accepted CLR null", err)
	}
	result, err := services.Authorization.Authorize(context.Background(), services.Identity, "ignored-IP", legacy.TextFromString("pass"))
	if err != nil || result.Outcome != auth.NativeAdminOperationGranted || result.SiteID != 7 || result.UserID != 9 || len(result.SetCookies) != 1 || clockCalls != 3 {
		t.Fatal("direct cookie gate did not authorize real identity", result, err, clockCalls)
	}
	cookies := (&http.Response{Header: http.Header{"Set-Cookie": result.SetCookies}}).Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GET9" || cookies[0].Value != legacy.MD5(legacy.MD5(legacy.MD5("916"))) || !cookies[0].Expires.Equal(time.Date(2026, 11, 16, 3, 0, 0, 0, legacy.Shanghai())) {
		t.Fatal("direct clock did not preserve Shanghai daily Cookie", cookies)
	}
	request.AddCookie(cookies[0])
	result, err = services.Authorization.Authorize(context.Background(), services.Identity, "different-IP", legacy.TextFromString("wrong"))
	if err != nil || result.Outcome != auth.NativeAdminOperationGranted || len(result.SetCookies) != 0 || clockCalls != 4 || !reflect.DeepEqual(accounts.reads, []int64{9, 7}) {
		t.Fatal("actual Cookie caused new account reads or ADMPASS effects", result, err, accounts.reads)
	}
}

func TestNativeAdminDirectOperationFactoryFreshRoleScopeAndMissingActor(t *testing.T) {
	for _, scenario := range []string{"missing", "actor-locked", "owner-locked", "cross-site", "ordinary", "class-admin", "wrong-owner", "read-failure"} {
		t.Run(scenario, func(t *testing.T) {
			accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{
				7: {UserID: 7, SiteID: 7, ManagerLevel: "01", SiteMoneyName: "owner money"},
				9: {UserID: 9, SiteID: 7, ManagerLevel: "01", Password: legacy.MD5("pass")},
			}}
			switch scenario {
			case "missing":
				delete(accounts.models, 9)
			case "actor-locked":
				accounts.models[9].LockUser = 1
			case "owner-locked":
				accounts.models[7].LockUser = 1
			case "cross-site":
				accounts.models[9].SiteID = 8
			case "ordinary", "class-admin":
				accounts.models[9].ManagerLevel = "02"
			case "wrong-owner":
				accounts.models[7].SiteID = 8
			case "read-failure":
				accounts.failure = errors.New("controlled direct account failure")
			}
			settings := adminAuthenticationTestSettings(t, map[string]string{"KL_WAPAdmin_NeedPassWord": "1"})
			matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
			clock := func() time.Time { t.Fatal("forbidden admission used password clock"); return time.Time{} }
			request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/sitedefaults.html?classadmin=9", nil)
			services, err := newDirectNativeAdminOperationFactory(accounts, settings, matching, clock)(context.Background(), 7, 9, request)
			if scenario == "wrong-owner" || scenario == "read-failure" {
				if err == nil || services.Identity != nil {
					t.Fatal("failed authoritative lookup built operation", services, err)
				}
				return
			}
			if err != nil || services.Authorization == nil || services.MoneyName != "" {
				t.Fatal("denied operation lost explicit authorization outcome", services, err)
			}
			result, err := services.Authorization.Authorize(context.Background(), services.Identity, "", legacy.TextFromString("pass"))
			want := auth.NativeAdminOperationForbidden
			if scenario == "missing" {
				want = auth.NativeAdminOperationLoginRequired
			}
			if err != nil || result.Outcome != want || len(result.SetCookies) != 0 {
				t.Fatal("disabled password/posted class-admin elevated role or scope", result, err)
			}
		})
	}
}

func TestNativeAdminDirectOperationFactoryRequiresOnlyActualDirectDependencies(t *testing.T) {
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{7: {UserID: 7, SiteID: 7, ManagerLevel: "01"}}}
	settings := adminAuthenticationTestSettings(t, map[string]string{})
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	now := func() time.Time { return time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC) }
	request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/sitedefaults.html", nil)
	for _, scenario := range []string{"accounts", "settings", "matching", "clock", "request"} {
		t.Run(scenario, func(t *testing.T) {
			var reader nativeAdminOperationAccounts = accounts
			config, culture, clock, r := settings, matching, now, request
			switch scenario {
			case "accounts":
				reader = nil
			case "settings":
				config = nil
			case "matching":
				culture = auth.WAPCultureSteps{}
			case "clock":
				clock = nil
			case "request":
				r = nil
			}
			before := len(accounts.reads)
			if _, err := newDirectNativeAdminOperationFactory(reader, config, culture, clock)(context.Background(), 7, 7, r); !errors.Is(err, auth.ErrNativeAdminOperationDependencies) || len(accounts.reads) != before {
				t.Fatal("missing direct dependency reached accounts", err)
			}
		})
	}
	services, err := newDirectNativeAdminOperationFactory(accounts, settings, matching, now)(context.Background(), 7, 7, request)
	if err != nil || services.Identity == nil || services.Identity.ScopeDenied || len(services.Instance) != 0 {
		t.Fatal("direct services required Runtime/DB/InstanceName", services, err)
	}
}
