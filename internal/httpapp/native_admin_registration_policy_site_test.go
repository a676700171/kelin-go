package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Source-only tests: NOTRUN. The direct factory is exercised, not LegacyFlow.
func nativeRegistrationSiteFixture(t *testing.T, level string) (*ASPNETSessionStore, string, *ASPNETSession, *nativeRegistrationControllerFixture, *nativeOperationAccountsFixture, nativeAdminOperationFactory) {
	t.Helper()
	flow, cookie, fake, _ := newNativeRegistrationController(t, true)
	session, _, err := flow.Sessions.Open(&cookie)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range nativeAdminLoginTupleKeys {
		if !session.SetString(key, "") {
			t.Fatal("tuple fixture unavailable")
		}
	}
	for key, value := range map[string]string{"Cache:SiteId": "7", "Cache:UserID": "9", "Cache:ManagerLvl": level, "Cache:SID": "fixture-sid"} {
		if !session.SetString(key, value) {
			t.Fatal("login tuple fixture unavailable")
		}
	}
	nativeRegistrationSitePublishProof(t, session, level)
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{
		7: {UserID: 7, SiteID: 7, ManagerLevel: "01", SiteList: 3, CharFilter: "private"},
		9: {UserID: 9, SiteID: 7, ManagerLevel: level, Password: legacy.MD5("pass")},
	}}
	if level == "00" {
		accounts.models[9].SiteID = 1
	}
	settings := adminAuthenticationTestSettings(t, map[string]string{"KL_CHECKCODE": "MASTER", "KL_WAPAdmin_NeedPassWord": "0"})
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	direct := newDirectNativeAdminOperationFactory(accounts, settings, matching, func() time.Time {
		return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	})
	factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
		fake.trace = append(fake.trace, "factory")
		services, err := direct(ctx, siteID, userID, r)
		if err != nil {
			return services, err
		}
		if _, ok := services.Authorization.(nativeAdminCookieOperation); !ok {
			t.Fatal("Site factory substituted ADMPASS authorization")
		}
		services.Normalize = func(legacy.Text) (legacy.Text, error) { panic("native registration reached old WAP normalizer") }
		requestValue := services.SiteInfoRequestValue
		services.SiteInfoRequestValue = func(values legacy.RequestValues, name string) (legacy.Text, error) {
			fake.trace = append(fake.trace, "request:"+name)
			return requestValue(values, name)
		}
		return services, nil
	}
	return flow.Sessions, cookie, session, fake, accounts, factory
}

func nativeRegistrationSitePublishProof(t *testing.T, session *ASPNETSession, level string) {
	t.Helper()
	unlock := session.LockRequest()
	defer unlock()
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeAdminPublishLoginProof(session, generation, 7, 9, level, "fixture-sid"); err != nil {
		t.Fatal(err)
	}
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	if !session.SetString("NativeAdminRegistrationPolicy:TokenProof", proof) || !session.SetString("NativeAdminRegistrationPolicy:CSRF", "policy-token") {
		t.Fatal("policy token fixture unavailable")
	}
}

func nativeRegistrationSiteApprovedRequest(method, cookie string, form url.Values) *http.Request {
	r := nativeRegistrationRequest(method, "", cookie, form)
	r.AddCookie(&http.Cookie{Name: "GET9", Value: legacy.MD5(legacy.MD5(legacy.MD5("917")))})
	return r
}

func nativeRegistrationSiteServe(store *ASPNETSessionStore, backend NativeAdminRegistrationPolicyStore, factory nativeAdminOperationFactory, r *http.Request) (Response, error) {
	return serveNativeAdminRegistrationPolicySitePage(context.Background(), r, backend, factory, func(r *http.Request) (*adminPageContext, error) {
		return openNativeAdminPage(store, r)
	})
}

func TestNativeAdminRegistrationSiteCookiePasswordAndMode5Save(t *testing.T) {
	for _, level := range []string{"00", "01"} {
		t.Run(level, func(t *testing.T) {
			store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, level)
			response, err := nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationRequest(http.MethodGet, "", cookie, nil))
			if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory"}) || !strings.Contains(string(response.Body), `name="needpassword"`) || strings.Contains(string(response.Body), "stored details") {
				t.Fatal(response.Status, err, fake.trace)
			}
			fake.trace = nil
			password := "pass"
			if level == "00" {
				password = "MASTER"
			}
			form := url.Values{"action": {"authorize"}, "csrf": {"policy-token"}, "needpassword": {password}}
			response, err = nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationRequest(http.MethodPost, "", cookie, form))
			if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, []string{"factory", "request:needpassword", "policy-read"}) {
				t.Fatal(response.Status, err, fake.trace)
			}
			cookies := (&http.Response{Header: response.Header}).Cookies()
			var approval *http.Cookie
			for _, candidate := range cookies {
				if candidate.Name == "GET9" {
					approval = candidate
				}
			}
			if approval == nil || approval.Value != legacy.MD5(legacy.MD5(legacy.MD5("917"))) {
				t.Fatal("real daily approval Cookie was not forwarded", cookies)
			}
			fake.trace = nil
			form = nativeRegistrationForm()
			form.Set("isclose", "5")
			form.Set("remark", "private [sid] $0 \"' <>& javascript")
			r := nativeRegistrationRequest(http.MethodPost, "", cookie, form)
			r.AddCookie(approval)
			response, err = nativeRegistrationSiteServe(store, fake, factory, r)
			wantTrace := []string{"factory", "request:action", "request:isclose", "request:remark", "policy-save"}
			if err != nil || response.Status != 200 || !reflect.DeepEqual(fake.trace, wantTrace) || fake.input.Mode != 5 || fake.input.Revision != strings.Repeat("a", 64) || fake.input.Remark != "private [sid] $$0 \u201d\u2019 &lt;&gt;& \uff4aavascript" {
				t.Fatal(response.Status, err, fake.trace, fake.input)
			}
			if !strings.Contains(string(response.Body), `<option value="5" selected>`) || !strings.Contains(string(response.Body), "完整回读确认") {
				t.Fatal("confirmed native mode5 did not reach original form")
			}
		})
	}
}

func TestNativeAdminRegistrationSitePreflightStopsBeforeFactory(t *testing.T) {
	for _, kind := range []string{"proof", "tuple", "role03", "role04", "query", "csrf", "unknown-field", "revision", "content-type", "method", "duplicate-action"} {
		t.Run(kind, func(t *testing.T) {
			level := "01"
			if kind == "role03" {
				level = "03"
			}
			if kind == "role04" {
				level = "04"
			}
			store, cookie, session, fake, _, factory := nativeRegistrationSiteFixture(t, level)
			form := nativeRegistrationForm()
			r := nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			want := http.StatusBadRequest
			switch kind {
			case "proof":
				nativeAdminClearLoginProof(session)
				want = http.StatusFound
			case "tuple":
				session.SetString("Cache:SID", "tampered")
				want = http.StatusFound
			case "role03", "role04":
				want = http.StatusForbidden
			case "query":
				r = nativeRegistrationRequest(http.MethodPost, "?siteid=999", cookie, form)
			case "csrf":
				form.Set("csrf", "wrong")
				r = nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
				want = http.StatusForbidden
			case "unknown-field":
				form.Set("myorder", "must-not-touch")
				r = nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			case "revision":
				form.Set("revision", strings.Repeat("z", 64))
				r = nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			case "content-type":
				r.Header.Set("Content-Type", "application/json")
				want = http.StatusUnsupportedMediaType
			case "method":
				r.Method = http.MethodPut
				want = http.StatusMethodNotAllowed
			case "duplicate-action":
				form.Add("action", "edit")
				r = nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form)
			}
			response, err := nativeRegistrationSiteServe(store, fake, factory, r)
			if err != nil || response.Status != want || len(fake.trace) != 0 || strings.Contains(string(response.Body), "stored details") {
				t.Fatal(kind, response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationSiteFreshLocksAndMasterCode(t *testing.T) {
	for _, kind := range []string{"actor-lock", "owner-lock", "cross-site", "changed-role", "missing", "00-no-password-fallback", "00-case-sensitive", "01-wrong-password"} {
		t.Run(kind, func(t *testing.T) {
			level := "01"
			if strings.HasPrefix(kind, "00-") {
				level = "00"
			}
			store, cookie, _, fake, accounts, factory := nativeRegistrationSiteFixture(t, level)
			want := http.StatusForbidden
			r := nativeRegistrationSiteApprovedRequest(http.MethodGet, cookie, nil)
			switch kind {
			case "actor-lock":
				accounts.models[9].LockUser = 1
			case "owner-lock":
				accounts.models[7].LockUser = 1
			case "cross-site":
				accounts.models[9].SiteID = 8
			case "changed-role":
				accounts.models[9].ManagerLevel = "03"
				want = http.StatusFound
			case "missing":
				delete(accounts.models, 9)
				want = http.StatusFound
			default:
				password := "wrong"
				if kind == "00-no-password-fallback" {
					password = "pass"
				}
				if kind == "00-case-sensitive" {
					password = "master"
				}
				r = nativeRegistrationRequest(http.MethodPost, "", cookie, url.Values{"action": {"authorize"}, "csrf": {"policy-token"}, "needpassword": {password}})
			}
			response, err := nativeRegistrationSiteServe(store, fake, factory, r)
			if err != nil || response.Status != want || strings.Contains(strings.Join(fake.trace, ","), "policy-") || strings.Contains(string(response.Body), "stored details") {
				t.Fatal(kind, response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationSiteProofChangeInvalidatesOnlyItsToken(t *testing.T) {
	store, cookie, session, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
	session.SetString("NativeAdminDefaults:CSRF", "defaults-keep")
	session.SetString("NativeAdminRegistrationPolicy:CSRF", "old-generation-token")
	unlock := session.LockRequest()
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err == nil {
		err = nativeAdminPublishLoginProof(session, generation, 7, 9, "01", "fixture-sid")
	}
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	form := nativeRegistrationForm()
	form.Set("csrf", "old-generation-token")
	response, err := nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, form))
	token, _ := session.GetString("NativeAdminRegistrationPolicy:CSRF")
	other, _ := session.GetString("NativeAdminDefaults:CSRF")
	if err != nil || response.Status != 403 || len(fake.trace) != 0 || token == "" || token == "old-generation-token" || other != "defaults-keep" {
		t.Fatal(response.Status, err, fake.trace, token, other)
	}
}

func TestNativeAdminRegistrationSiteFilteredActionStopsBeforeReadOrSave(t *testing.T) {
	for _, kind := range []string{"changed", "nil", "failure", "missing-helper"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, fake, _, base := nativeRegistrationSiteFixture(t, "01")
			factory := func(ctx context.Context, site, user int64, r *http.Request) (nativeAdminOperationServices, error) {
				services, err := base(ctx, site, user, r)
				if kind == "missing-helper" {
					services.SiteInfoRequestValue = nil
					return services, err
				}
				services.SiteInfoRequestValue = func(_ legacy.RequestValues, name string) (legacy.Text, error) {
					if name != "action" {
						t.Fatal("filtered action reached another field", name)
					}
					fake.trace = append(fake.trace, "request:action")
					switch kind {
					case "changed":
						return legacy.TextFromString("other"), nil
					case "nil":
						return nil, nil
					default:
						return nil, errors.New("private input failure")
					}
				}
				return services, err
			}
			response, err := nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, nativeRegistrationForm()))
			want, trace := http.StatusBadRequest, []string{"factory", "request:action"}
			if kind == "missing-helper" {
				want, trace = http.StatusServiceUnavailable, []string{"factory"}
			}
			if err != nil || response.Status != want || !reflect.DeepEqual(fake.trace, trace) || strings.Contains(string(response.Body), "private input failure") || strings.Contains(string(response.Body), `<form name="f"`) {
				t.Fatal(response.Status, err, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationSiteUnconfirmedDoesNotReload(t *testing.T) {
	store, cookie, _, fake, _, factory := nativeRegistrationSiteFixture(t, "01")
	fake.state, fake.failure = repository.NativeAdminRegistrationPolicyUnconfirmed, errors.New("private SQL failure")
	response, err := nativeRegistrationSiteServe(store, fake, factory, nativeRegistrationSiteApprovedRequest(http.MethodPost, cookie, nativeRegistrationForm()))
	if err != nil || response.Status != 500 || strings.Contains(strings.Join(fake.trace, ","), "policy-read") || strings.Contains(string(response.Body), "private SQL failure") || strings.Contains(string(response.Body), "完整回读确认") || strings.Contains(string(response.Body), `<form name="f"`) {
		t.Fatal(response.Status, err, fake.trace)
	}
}

func TestNativeAdminRegistrationSiteOptionalRoutesAndTreeCapability(t *testing.T) {
	for _, bound := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "bound"}[bound], func(t *testing.T) {
			base, _, _, _, session := nativeAdminSiteTestFixture(t)
			fake := &nativeRegistrationControllerFixture{}
			dependencies := base.dependencies
			if bound {
				dependencies.RegistrationPolicy = fake
			}
			site, err := NewNativeAdminSite(dependencies)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			if err := site.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			registered := false
			for _, route := range router.Routes() {
				registered = registered || route.Path == "/admin/sms_close.html"
			}
			if registered != bound {
				t.Fatal("registration route did not match optional dependency", registered, bound)
			}
			nativeAdminSiteTestLogin(t, router, session)
			response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitebasetree.html", session.ID(), nil))
			if response.Code != 200 || strings.Contains(response.Body.String(), "/admin/sms_close.html") != bound || len(fake.trace) != 0 {
				t.Fatal("tree capability became a policy read or dead route", response.Code, fake.trace)
			}
		})
	}
}

func TestNativeAdminRegistrationSiteTypedNilAndDuplicatePreflight(t *testing.T) {
	base, _, _, _, _ := nativeAdminSiteTestFixture(t)
	dependencies := base.dependencies
	var absent *nativeRegistrationControllerFixture
	dependencies.RegistrationPolicy = absent
	if _, err := NewNativeAdminSite(dependencies); !errors.Is(err, ErrNativeAdminSiteDependencies) {
		t.Fatal("typed nil accepted", err)
	}
	dependencies.RegistrationPolicy = &nativeRegistrationControllerFixture{}
	site, err := NewNativeAdminSite(dependencies)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/admin/sms_close.html", func(*gin.Context) {})
	before := nativeAdminSiteTestRoutePins(router)
	if err := site.RegisterNativeRoutes(router); err == nil || !reflect.DeepEqual(before, nativeAdminSiteTestRoutePins(router)) {
		t.Fatal("duplicate policy route caused partial registration", err)
	}
}
