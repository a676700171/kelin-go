package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// NOTRUN. Production direct cookie authorization is exercised with fake rows;
// no live HTTP, database, account session or domain mutation occurs here.
func nativeDomainSiteFixture(t *testing.T, level, version string) (*ASPNETSessionStore, string, *ASPNETSession, *nativeAdminDomainFake, *nativeOperationAccountsFixture, nativeAdminDomainFactory) {
	t.Helper()
	flow, cookie, backend := newNativeAdminDomainFixture(t, level)
	session, _, err := flow.Sessions.Open(&cookie)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range nativeAdminLoginTupleKeys {
		session.SetString(key, "")
	}
	for key, value := range map[string]string{"Cache:SiteId": "7", "Cache:UserID": "9", "Cache:ManagerLvl": level, "Cache:SID": "domain-fixture-sid"} {
		session.SetString(key, value)
	}
	unlock := session.LockRequest()
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err == nil {
		err = nativeAdminPublishLoginProof(session, generation, 7, 9, level, "domain-fixture-sid")
	}
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	if !session.SetString("NativeAdminDomain:TokenProof", proof) || !session.SetString("NativeAdminDomain:CSRF", "domain-token") {
		t.Fatal("domain token unavailable")
	}
	accounts := &nativeOperationAccountsFixture{models: map[int64]*auth.UserModel{
		7: {UserID: 7, SiteID: 7, ManagerLevel: "01", SiteList: 3, CharFilter: "private"},
		9: {UserID: 9, SiteID: 7, ManagerLevel: level, Password: legacy.MD5("pass")},
	}}
	if level == "00" {
		accounts.models[9].SiteID = 1
	}
	settings := adminAuthenticationTestSettings(t, map[string]string{"KL_CHECKCODE": "MASTER", "KL_WAPAdmin_NeedPassWord": "0"})
	matching := auth.WAPCultureSteps{
		IndexOf:    func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil },
	}
	direct := newDirectNativeAdminOperationFactory(accounts, settings, matching, func() time.Time { return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()) })
	factory := func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminDomainServices, error) {
		backend.trace = append(backend.trace, "factory")
		operation, err := direct(ctx, siteID, userID, r)
		if err != nil {
			return nativeAdminDomainServices{}, err
		}
		if _, ok := operation.Authorization.(nativeAdminCookieOperation); !ok {
			t.Fatal("direct cookie gate substituted")
		}
		value := operation.SiteInfoRequestValue
		return nativeAdminDomainServices{
			Backend: backend, Reset: func() error { return backend.step("reset") },
			Identity: operation.Identity, Authorization: operation.Authorization, IndexOf: matching.IndexOf, Version: version,
			RequestValue: func(values legacy.RequestValues, name string) (legacy.Text, error) {
				backend.trace = append(backend.trace, "request:"+name)
				return value(values, name)
			},
			Normalize: func(v legacy.Text) (legacy.Text, error) {
				if err := backend.step("normalize"); err != nil {
					return nil, err
				}
				return legacy.CLRLowerZhCN(v.Trim())
			},
		}, nil
	}
	return flow.Sessions, cookie, session, backend, accounts, factory
}

func nativeDomainSiteServe(store *ASPNETSessionStore, factory nativeAdminDomainFactory, r *http.Request) (Response, error) {
	return serveNativeAdminDomainPage(context.Background(), r, factory, func(r *http.Request) (*adminPageContext, error) { return openNativeAdminPage(store, r) }, true)
}

func nativeDomainSiteApproved(r *http.Request) *http.Request {
	r.AddCookie(&http.Cookie{Name: "GET9", Value: legacy.MD5(legacy.MD5(legacy.MD5("917")))})
	return r
}

func TestNativeAdminDomainSiteRealCookiePasswordBeforeAnyDomainRead(t *testing.T) {
	for _, level := range []string{"00", "01"} {
		t.Run(level, func(t *testing.T) {
			store, cookie, _, backend, _, factory := nativeDomainSiteFixture(t, level, "1")
			response, err := nativeDomainSiteServe(store, factory, nativeAdminDomainRequest("GET", "", nil, cookie))
			if err != nil || response.Status != 200 || !reflect.DeepEqual(backend.trace, []string{"factory"}) || !strings.Contains(string(response.Body), `name="needpassword"`) || strings.Contains(string(response.Body), `name="domain"`) {
				t.Fatal(response.Status, err, backend.trace)
			}
			backend.trace = nil
			password := "pass"
			if level == "00" {
				password = "MASTER"
			}
			form := url.Values{"csrf": {"domain-token"}, "action": {"authorize"}, "needpassword": {password}}
			response, err = nativeDomainSiteServe(store, factory, nativeAdminDomainRequest("POST", "", form, cookie))
			if err != nil || response.Status != 200 || !reflect.DeepEqual(backend.trace, []string{"factory", "request:needpassword", "request:action", "root", "site"}) {
				t.Fatal(response.Status, err, backend.trace)
			}
			var approval *http.Cookie
			for _, candidate := range (&http.Response{Header: response.Header}).Cookies() {
				if candidate.Name == "GET9" {
					approval = candidate
				}
			}
			if approval == nil || approval.Value != legacy.MD5(legacy.MD5(legacy.MD5("917"))) {
				t.Fatal("real approval not forwarded")
			}
			backend.trace = nil
			r := nativeAdminDomainRequest("POST", "", nativeAdminDomainForm(" New.TEST "), cookie)
			r.AddCookie(approval)
			response, err = nativeDomainSiteServe(store, factory, r)
			want := []string{"factory", "request:action", "reset", "request:domain", "normalize", "root", "conflict", "count", "save", "site", "confirm"}
			if err != nil || response.Status != 200 || !reflect.DeepEqual(backend.trace, want) || backend.change.Domain.String() != "new.test" || backend.change.SiteID != 7 || backend.change.UserID != 9 {
				t.Fatal(response.Status, err, backend.trace, backend.change)
			}
		})
	}
}

func TestNativeAdminDomainSitePreflightStopsFactoryAndReset(t *testing.T) {
	for _, kind := range []string{"proof", "tuple", "role03", "role04", "query", "csrf", "field", "action", "missing", "duplicate-action", "content", "method"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, session, backend, _, factory := nativeDomainSiteFixture(t, "01", "1")
			form := nativeAdminDomainForm("new.test")
			r := nativeAdminDomainRequest("POST", "", form, cookie)
			want := 400
			switch kind {
			case "proof":
				nativeAdminClearLoginProof(session)
				want = 302
			case "tuple":
				session.SetString("Cache:SID", "tampered")
				want = 302
			case "role03":
				session.SetString("Cache:ManagerLvl", "03")
				want = 403
			case "role04":
				session.SetString("Cache:ManagerLvl", "04")
				want = 403
			case "query":
				r = nativeAdminDomainRequest("POST", "?siteid=999", form, cookie)
			case "csrf":
				form.Set("csrf", "wrong")
				r = nativeAdminDomainRequest("POST", "", form, cookie)
				want = 403
			case "field":
				form.Set("siteid", "999")
				r = nativeAdminDomainRequest("POST", "", form, cookie)
			case "action":
				form.Set("action", "delete")
				r = nativeAdminDomainRequest("POST", "", form, cookie)
			case "missing":
				form.Del("domain")
				r = nativeAdminDomainRequest("POST", "", form, cookie)
			case "duplicate-action":
				form.Add("action", "authorize")
				r = nativeAdminDomainRequest("POST", "", form, cookie)
			case "content":
				r.Header.Set("Content-Type", "application/json")
				want = 415
			case "method":
				r.Method = "PUT"
				want = 405
			}
			response, err := nativeDomainSiteServe(store, factory, r)
			if err != nil || response.Status != want || len(backend.trace) != 0 {
				t.Fatal(kind, response.Status, err, backend.trace)
			}
		})
	}
}

func TestNativeAdminDomainSiteFreshLocksRoleOwnerAndPasswordStopEffects(t *testing.T) {
	for _, kind := range []string{"role", "actor-lock", "owner-lock", "site-drift", "missing", "password"} {
		t.Run(kind, func(t *testing.T) {
			store, cookie, _, backend, accounts, factory := nativeDomainSiteFixture(t, "01", "1")
			want := 403
			switch kind {
			case "role":
				accounts.models[9].ManagerLevel = "02"
				want = 302
			case "actor-lock":
				accounts.models[9].LockUser = 1
			case "owner-lock":
				accounts.models[7].LockUser = 1
			case "site-drift":
				accounts.models[9].SiteID = 999
			case "missing":
				delete(accounts.models, 9)
				want = 302
			}
			form := nativeAdminDomainForm("new.test")
			r := nativeDomainSiteApproved(nativeAdminDomainRequest("POST", "", form, cookie))
			trace := []string{"factory"}
			if kind == "password" {
				form = url.Values{"csrf": {"domain-token"}, "action": {"authorize"}, "needpassword": {"wrong"}}
				r = nativeAdminDomainRequest("POST", "", form, cookie)
				trace = append(trace, "request:needpassword")
			}
			response, err := nativeDomainSiteServe(store, factory, r)
			if err != nil || response.Status != want || !reflect.DeepEqual(backend.trace, trace) {
				t.Fatal(kind, response.Status, err, backend.trace)
			}
		})
	}
}

func TestNativeAdminDomainSiteLatestVersionDisplayAndUnconfirmedSave(t *testing.T) {
	for _, version := range []string{"0", "1", "2", "3", "4"} {
		store, cookie, _, backend, _, factory := nativeDomainSiteFixture(t, "01", version)
		response, err := nativeDomainSiteServe(store, factory, nativeDomainSiteApproved(nativeAdminDomainRequest("GET", "", nil, cookie)))
		want := version != "2" && version != "3"
		if err != nil || response.Status != 200 || strings.Contains(string(response.Body), `name="domain"`) != want || !reflect.DeepEqual(backend.trace, []string{"factory", "root", "site"}) {
			t.Fatal(version, response.Status, err, backend.trace)
		}
	}
	store, cookie, _, backend, _, factory := nativeDomainSiteFixture(t, "01", "1")
	backend.failStage = "save"
	backend.mutateOnError = true
	response, err := nativeDomainSiteServe(store, factory, nativeDomainSiteApproved(nativeAdminDomainRequest("POST", "", nativeAdminDomainForm("new.test"), cookie)))
	if err != nil || response.Status != 500 || strings.Contains(string(response.Body), "保存成功") || !strings.Contains(string(response.Body), "不代表回滚") || backend.current == nil {
		t.Fatal(response.Status, err, backend.trace)
	}
}
