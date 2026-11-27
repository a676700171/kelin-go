package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Draft: NOT_RUN. Requires the sealed site-info files and latest parity patch.
func TestNativeAdminSiteInfoLatestFactorySeparatesLatestAndExistingFilters(t *testing.T) {
	for _, level := range []string{"00", "01"} {
		t.Run(level, func(t *testing.T) {
			accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{
				7: {UserID: 7, SiteID: 7, ManagerLevel: "01", SiteList: 3, CharFilter: "private", SiteMoneyName: "owner coin"},
				9: {UserID: 9, SiteID: 7, ManagerLevel: level, CharFilter: "actor filter"},
			}}
			if level == "00" {
				accounts.models[9].SiteID = 1
			}
			settings := adminAuthenticationTestSettings(t, map[string]string{"KL_In": "global", "KL_Filter_All": "all"})
			var roleArguments []string
			matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) {
				roleArguments = append(roleArguments, a.String()+"/"+b.String())
				return strings.Index(a.String(), b.String()), nil
			}}
			clock := func() time.Time { t.Fatal("input service construction invoked the password clock"); return time.Time{} }
			r := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/siteinfo.html?siteid=99&userid=88&level=04&classadmin=9", nil)
			services, err := newDirectNativeAdminOperationFactory(accounts, settings, matching, clock)(context.Background(), 7, 9, r)
			if err != nil || services.SiteInfoRequestValue == nil || services.Normalize == nil || services.Identity == nil ||
				services.Identity.ManagerLevel.String() != level || services.MoneyName != "owner coin" {
				t.Fatal("latest direct services did not use authoritative identity", services, err)
			}
			if len(roleArguments) != 0 || !reflect.DeepEqual(accounts.reads, []int64{9, 7}) {
				t.Fatal("constructing other-page services gained role calls or account effects", roleArguments, accounts.reads)
			}
			raw := "private [sid] action= $ $0 \"' <>& global all javascript click x.JS"
			values, err := legacy.ParseRequestValues("", []byte(url.Values{"sitename": {raw}}.Encode()), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			got, err := services.SiteInfoRequestValue(values, "sitename")
			want := "private [sid] action= $ $$0 \u201d\u2019 &lt;&gt;& * * \uff4aavascript \uff43lick x.\uff4a\uff53"
			if err != nil || got.String() != want {
				t.Fatal("latest Info filter still uses old WAP normalization", got.String(), want, err)
			}
			if !reflect.DeepEqual(roleArguments, []string{"||/|9|", "||/|9|"}) {
				t.Fatal("latest input collapsed the independent 04/01 checks", roleArguments)
			}
			oldWant, err := (legacy.InputFilter{KLIn: "global", KLFilterAll: "all", HasSite: true, SiteList: 3, SiteFilter: "private", Manager: true}).WAP(legacy.TextFromString(raw))
			if err != nil {
				t.Fatal(err)
			}
			oldGot, err := services.Normalize(legacy.TextFromString(raw))
			if err != nil || !reflect.DeepEqual(oldGot, oldWant) || reflect.DeepEqual(oldGot, got) {
				t.Fatal("fixing Info changed other pages' existing normalizer", oldGot, oldWant, err)
			}
			if !reflect.DeepEqual(accounts.reads, []int64{9, 7}) {
				t.Fatal("input filtering performed extra account reads", accounts.reads)
			}
			if len(roleArguments) != 2 {
				t.Fatal("using the old normalizer invoked new Info role checks", roleArguments)
			}
		})
	}
}

func TestNativeAdminSiteInfoLatestRoleFailureIsIsolatedFromOtherPages(t *testing.T) {
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{7: {UserID: 7, SiteID: 7, ManagerLevel: "01"}}}
	settings := adminAuthenticationTestSettings(t, map[string]string{})
	roleFailure := errors.New("controlled role culture failure")
	roleCalls := 0
	matching := auth.WAPCultureSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) {
		roleCalls++
		return -1, roleFailure
	}}
	clock := func() time.Time { t.Fatal("Info role failure invoked the password clock"); return time.Time{} }
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/siteinfo.html", nil)
	services, err := newDirectNativeAdminOperationFactory(accounts, settings, matching, clock)(context.Background(), 7, 7, r)
	if err != nil || roleCalls != 0 || services.Normalize == nil || services.SiteInfoRequestValue == nil {
		t.Fatal("Info-only role dependency broke generic service construction", err, roleCalls)
	}
	if got, err := services.Normalize(legacy.TextFromString("title")); err != nil || got.String() != "title" || roleCalls != 0 {
		t.Fatal("Info-only dependency changed other-page normalization", got, err, roleCalls)
	}
	values, err := legacy.ParseRequestValues("sitename=title", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	got, err := services.SiteInfoRequestValue(values, "sitename")
	if got != nil || !errors.Is(err, roleFailure) || roleCalls != 1 || !reflect.DeepEqual(accounts.reads, []int64{7}) {
		t.Fatal("latest input ignored role failure or performed extra effects", got, err, roleCalls, accounts.reads)
	}
}

func TestNativeAdminSiteInfoLatestFactoryFormFirstEmptyFormQueryFallback(t *testing.T) {
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{7: {UserID: 7, SiteID: 7, ManagerLevel: "01"}}}
	settings := adminAuthenticationTestSettings(t, map[string]string{})
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/siteinfo.html", nil)
	clock := func() time.Time { t.Fatal("request values invoked the clock"); return time.Time{} }
	services, err := newDirectNativeAdminOperationFactory(accounts, settings, matching, clock)(context.Background(), 7, 7, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ form, query, want string }{
		{"form & value", "query", "form & value"},
		{"", "query $0", "query $$0"},
		{"", "", ""},
	} {
		values, err := legacy.ParseRequestValues(url.Values{"sitename": {tc.query}}.Encode(), []byte(url.Values{"sitename": {tc.form}}.Encode()), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		got, err := services.SiteInfoRequestValue(values, "sitename")
		if err != nil || got == nil || got.String() != tc.want {
			t.Fatal("latest GetRequestValue selection changed", tc, got, err)
		}
	}
	if !reflect.DeepEqual(accounts.reads, []int64{7}) {
		t.Fatal("owner request helper reread account", accounts.reads)
	}
}

func TestNativeAdminSiteInfoLatestControllerNeverFallsBackToOldNormalize(t *testing.T) {
	for _, action := range []string{"authorize", "gomod"} {
		t.Run(action, func(t *testing.T) {
			store, _, fake, baseFactory := newNativeSiteInfoControllerFixture(t, true)
			var seen []string
			factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
				services, err := baseFactory(ctx, siteID, userID, r)
				services.Normalize = func(legacy.Text) (legacy.Text, error) { panic("Info reached old WAP normalizer") }
				services.SiteInfoRequestValue = func(values legacy.RequestValues, name string) (legacy.Text, error) {
					seen = append(seen, name)
					value, filterErr := legacy.NativeMemberRequestValue(values, name, legacy.NativeMemberInputFilter{Manager04: true, Manager01: true})
					if filterErr == nil && ((name == "needpassword" && value.String() != "form password") || (name == "sitename" && value.String() != "latest title")) {
						t.Fatal("controller did not apply the latest empty-form query fallback", name, value)
					}
					return value, filterErr
				}
				return services, err
			}
			form := nativeSiteInfoControllerForm(fake)
			query := ""
			wantTrace := []string{"factory", "authorize", "read", "save"}
			fieldNames := auth.NativeAdminSiteInfoFieldNames()
			wantSeen := append([]string{"action"}, fieldNames[:]...)
			if action == "authorize" {
				form = url.Values{"action": {action}, "csrf": {"info-token"}, "needpassword": {"form password"}}
				wantTrace, wantSeen = []string{"factory", "authorize", "read"}, []string{"needpassword"}
			} else {
				form.Set("sitename", "")
				query = "?sitename=latest+title"
				form.Set("charfilter", "[a].+|b*")
			}
			response, err := serveNativeAdminSiteInfoPage(context.Background(), nativeSiteInfoControllerRequest(http.MethodPost, query, form), fake, factory,
				func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(store, r) })
			if err != nil || response.Status != http.StatusOK || !reflect.DeepEqual(fake.trace, wantTrace) || !reflect.DeepEqual(seen, wantSeen) {
				t.Fatal("latest controller selection or effect order changed", response.Status, err, fake.trace, seen)
			}
		})
	}
	t.Run("query password rejected", func(t *testing.T) {
		store, _, fake, baseFactory := newNativeSiteInfoControllerFixture(t, true)
		factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
			services, err := baseFactory(ctx, siteID, userID, r)
			services.Normalize = func(legacy.Text) (legacy.Text, error) { panic("query password reached old normalizer") }
			services.SiteInfoRequestValue = func(legacy.RequestValues, string) (legacy.Text, error) { panic("query password reached latest helper") }
			return services, err
		}
		form := url.Values{"action": {"authorize"}, "csrf": {"info-token"}, "needpassword": {"form password"}}
		response, err := serveNativeAdminSiteInfoPage(context.Background(), nativeSiteInfoControllerRequest(http.MethodPost, "?needpassword=query+password", form), fake, factory,
			func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(store, r) })
		if err != nil || response.Status != http.StatusBadRequest || len(fake.trace) != 0 {
			t.Fatal("sensitive-query guard changed or reached a dependency", response.Status, err, fake.trace)
		}
	})
}

func TestNativeAdminSiteInfoLatestControllerMissingHelperIsUnavailable(t *testing.T) {
	store, _, fake, baseFactory := newNativeSiteInfoControllerFixture(t, true)
	factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
		services, err := baseFactory(ctx, siteID, userID, r)
		services.Normalize = func(legacy.Text) (legacy.Text, error) { panic("missing helper fell back to old WAP") }
		services.SiteInfoRequestValue = nil
		return services, err
	}
	response, err := serveNativeAdminSiteInfoPage(context.Background(), nativeSiteInfoControllerRequest(http.MethodGet, "", nil), fake, factory,
		func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(store, r) })
	if err != nil || response.Status != http.StatusServiceUnavailable || !reflect.DeepEqual(fake.trace, []string{"factory"}) {
		t.Fatal("missing latest input dependency reached authorization/read", response.Status, err, fake.trace)
	}
}

func TestNativeAdminSiteInfoLatestControllerFilteredActionStopsBeforeRead(t *testing.T) {
	for _, outcome := range []string{"changed", "failure", "nil"} {
		t.Run(outcome, func(t *testing.T) {
			store, _, fake, baseFactory := newNativeSiteInfoControllerFixture(t, true)
			factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
				services, err := baseFactory(ctx, siteID, userID, r)
				services.SiteInfoRequestValue = func(_ legacy.RequestValues, name string) (legacy.Text, error) {
					if name != "action" {
						panic("filtered action still reached field processing")
					}
					switch outcome {
					case "changed":
						return legacy.TextFromString(""), nil
					case "failure":
						return nil, errors.New("controlled latest input failure")
					default:
						return nil, nil
					}
				}
				return services, err
			}
			response, err := serveNativeAdminSiteInfoPage(context.Background(), nativeSiteInfoControllerRequest(http.MethodPost, "", nativeSiteInfoControllerForm(fake)), fake, factory,
				func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(store, r) })
			if err != nil || response.Status != http.StatusBadRequest || !reflect.DeepEqual(fake.trace, []string{"factory", "authorize"}) || strings.Contains(string(response.Body), "<form") {
				t.Fatal("filtered action reached read/save", response.Status, err, fake.trace)
			}
		})
	}
}
