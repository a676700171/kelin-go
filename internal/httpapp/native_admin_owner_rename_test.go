package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeOwnerRenameTestStore struct {
	calls  []repository.NativeAdminOwnerRenameInput
	result repository.NativeAdminOwnerRenameResult
	err    error
}

func (s *nativeOwnerRenameTestStore) RenameNativeAdminOwner(_ context.Context, input repository.NativeAdminOwnerRenameInput) (repository.NativeAdminOwnerRenameResult, error) {
	s.calls = append(s.calls, input)
	return s.result, s.err
}

type nativeOwnerRenameTestNavigation struct{ ready bool }

func (n nativeOwnerRenameTestNavigation) NativeAdminOwnerRenameSettingsURL(site int64) (string, bool) {
	return "/admin/siteinfo.html?siteid=1000", n.ready && site == 1000
}

func nativeOwnerRenameTestService(t *testing.T) (*NativeAdminOwnerRenameService, *nativePageFixture, *ASPNETSession, *nativeOwnerRenameTestStore) {
	t.Helper()
	pages, fixture, sessions, session := nativePageTestSource(t)
	fixture.envelope.member.UserID = 1000
	fixture.envelope.member.ManagerLevel = legacy.TextFromString("00")
	fixture.profile.UserID, fixture.profile.ManagerLevel, fixture.profile.Username = 1000, "00", "old"
	pages.Requests.Deployment = &auth.NativeMemberSiteDeployment{Version: "2", SiteID: "1000"}
	store := &nativeOwnerRenameTestStore{result: repository.NativeAdminOwnerRenameResult{Attempted: true, Complete: true, ConfirmedCommands: 2, UserMatched: 2, CounterMatched: 3}}
	service := &NativeAdminOwnerRenameService{Pages: pages, Sessions: sessions, Storage: store, SettingsNavigation: nativeOwnerRenameTestNavigation{ready: true},
		Gate: auth.NativeMemberPasswordGate{CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}, Now: func() (time.Time, error) { return fixture.envelope.clock, nil }}}
	return service, fixture, session, store
}

func nativeOwnerRenameTestRequest(t *testing.T, method string, form url.Values, session *ASPNETSession, gate *http.Cookie) *http.Request {
	t.Helper()
	var r *http.Request
	if method == http.MethodPost {
		r = httptest.NewRequest(method, "http://example.test"+frontend.AdminOwnerRenamePath, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, "http://example.test"+frontend.AdminOwnerRenamePath+"?siteid=1000", nil)
	}
	r.RemoteAddr = "198.51.100.7:3210"
	token, err := legacy.EncodeSIDPayload("1000_8_1000_unused_1111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: token})
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	if gate != nil {
		r.AddCookie(gate)
	}
	return r
}

func nativeOwnerRenameTestDailyCookie(t *testing.T, service *NativeAdminOwnerRenameService) *http.Cookie {
	t.Helper()
	result, err := service.Gate.Evaluate(auth.NativeMemberPasswordGateInput{Identity: &auth.NativeMemberPasswordIdentity{UserID: 1000, UserIDText: legacy.TextFromString("1000"), Password: legacy.TextFromString("secret"), ManagerLevel: legacy.TextFromString("00")}, Submitted: legacy.TextFromString("secret")})
	if err != nil || result.CookieWrite == nil {
		t.Fatal("ordinary daily-cookie fixture failed", result, err)
	}
	return &http.Cookie{Name: result.CookieWrite.Name, Value: result.CookieWrite.Value.String()}
}

func TestNativeAdminOwnerRenamePasswordGatePostOnlyAuthorizesOriginalOwner(t *testing.T) {
	service, _, session, store := nativeOwnerRenameTestService(t)
	get := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, nil)
	prompt, err := service.LoadAdminOwnerRenamePage(get.Context(), get)
	if err != nil || prompt.View.Outcome != frontend.AdminOwnerRenamePasswordRequired || prompt.View.PasswordPrompt == nil || prompt.View.Form != nil || len(store.calls) != 0 {
		t.Fatal(prompt, err)
	}
	post := nativeOwnerRenameTestRequest(t, http.MethodPost, url.Values{"siteid": {"1000"}, "csrf": {prompt.View.PasswordPrompt.CSRF}, "needpassword": {"secret"}, "g": {"confirm"}}, session, nil)
	page, err := service.SubmitAdminOwnerRenamePage(post.Context(), post)
	if err != nil || page.Status != http.StatusOK || page.View.Outcome != frontend.AdminOwnerRenameFormReady || page.View.Form == nil || page.View.Form.Par0 != "old" || page.View.SID != "" || len(store.calls) != 0 {
		t.Fatal("password POST ran business or lost original form", page, err)
	}
	issued := 0
	for _, line := range page.SetCookies {
		cookie, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatal(err)
		}
		if cookie.Name == "GET1000" {
			issued++
		}
	}
	if issued != 1 {
		t.Fatal("gate POST did not issue one real daily cookie", page.SetCookies)
	}
	if err := frontend.ValidateAdminOwnerRenameView(page.View); err != nil {
		t.Fatal("real page cannot render with existing frontend ABI", err)
	}
}

func TestNativeAdminOwnerRenameCookieApprovalDoesNotRenewAndAmbiguityDenies(t *testing.T) {
	service, _, session, store := nativeOwnerRenameTestService(t)
	cookie := nativeOwnerRenameTestDailyCookie(t, service)
	r := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, cookie)
	page, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
	if err != nil || page.View.Form == nil || page.View.Outcome != frontend.AdminOwnerRenameFormReady {
		t.Fatal(page, err)
	}
	for _, line := range page.SetCookies {
		emitted, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatal(err)
		}
		if emitted.Name == "GET1000" {
			t.Fatal("cookie-only approval renewed daily gate")
		}
	}
	r.AddCookie(cookie)
	denied, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
	if err != nil || denied.View.Outcome != frontend.AdminOwnerRenameDenied || denied.View.Form != nil || len(store.calls) != 0 {
		t.Fatal("duplicate approval cookies did not deny", denied, err)
	}
}

func TestNativeAdminOwnerRenameScopeGatePrecedesVersionDenialAndRoleIsExact(t *testing.T) {
	for _, version := range []string{"0", "1"} {
		service, _, session, store := nativeOwnerRenameTestService(t)
		service.Pages.Requests.Deployment.Version = version
		r := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, nil)
		prompt, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
		if err != nil || prompt.View.Outcome != frontend.AdminOwnerRenamePasswordRequired {
			t.Fatal("version denial bypassed reached original password gate", prompt, err)
		}
		r = nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, nativeOwnerRenameTestDailyCookie(t, service))
		denied, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
		if err != nil || denied.View.Outcome != frontend.AdminOwnerRenameScopeDenied || denied.View.Form != nil || len(store.calls) != 0 {
			t.Fatal(denied, err)
		}
	}
	service, fixture, session, store := nativeOwnerRenameTestService(t)
	fixture.envelope.member.ManagerLevel, fixture.profile.ManagerLevel = legacy.TextFromString("01"), "01"
	r := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, nil)
	denied, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
	if err != nil || denied.View.Outcome != frontend.AdminOwnerRenameDenied || denied.View.PasswordPrompt != nil || len(store.calls) != 0 {
		t.Fatal("deputy actor acquired owner gate", denied, err)
	}
}

func TestNativeAdminOwnerRenameOKSameResponseRequiresRealTwoCommandReceiptAndConsumesCSRF(t *testing.T) {
	for _, name := range []string{"", " ", "\u4e2d\u6587", " new "} {
		t.Run(name, func(t *testing.T) {
			service, _, session, store := nativeOwnerRenameTestService(t)
			cookie := nativeOwnerRenameTestDailyCookie(t, service)
			get := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, cookie)
			page, err := service.LoadAdminOwnerRenamePage(get.Context(), get)
			if err != nil || page.View.Form == nil {
				t.Fatal(page, err)
			}
			form := url.Values{"siteid": {"1000"}, "action": {"gomod"}, "par0": {name}, "csrf": {page.View.Form.CSRF}, "g": {"submit"}}
			post := nativeOwnerRenameTestRequest(t, http.MethodPost, form, session, cookie)
			updated, err := service.SubmitAdminOwnerRenamePage(post.Context(), post)
			if err != nil || updated.Status != http.StatusOK || updated.RedirectURL != "" || updated.View.Outcome != frontend.AdminOwnerRenameUpdated || updated.View.Form == nil || updated.View.Form.Par0 != name || updated.View.Receipt == nil || !updated.View.Receipt.Complete || updated.View.Receipt.ConfirmedCommands != 2 || len(store.calls) != 1 {
				t.Fatal(updated, err)
			}
			if store.calls[0].NewUsername != name || store.calls[0].OldUsername != "old" || store.calls[0].UserID != 1000 || store.calls[0].Role != "00" {
				t.Fatal("posted data changed actor or new-name domain", store.calls)
			}
			if updated.View.Form.CSRF == page.View.Form.CSRF {
				t.Fatal("write did not consume CSRF")
			}
			if err := frontend.ValidateAdminOwnerRenameView(updated.View); err != nil {
				t.Fatal(err)
			}
			replay := nativeOwnerRenameTestRequest(t, http.MethodPost, form, session, cookie)
			denied, err := service.SubmitAdminOwnerRenamePage(replay.Context(), replay)
			if err != nil || denied.View.Outcome != frontend.AdminOwnerRenameDenied || len(store.calls) != 1 {
				t.Fatal("replayed write reached storage", denied, err)
			}
		})
	}
}

func TestNativeAdminOwnerRenamePartialReceiptIsSafeNonRetryPage(t *testing.T) {
	service, _, session, store := nativeOwnerRenameTestService(t)
	store.result = repository.NativeAdminOwnerRenameResult{Attempted: true, ConfirmedCommands: 1, UserMatched: 2}
	store.err = errors.New("private SQL and SID must not enter HTML")
	cookie := nativeOwnerRenameTestDailyCookie(t, service)
	get := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, cookie)
	page, err := service.LoadAdminOwnerRenamePage(get.Context(), get)
	if err != nil || page.View.Form == nil {
		t.Fatal(page, err)
	}
	post := nativeOwnerRenameTestRequest(t, http.MethodPost, url.Values{"siteid": {"1000"}, "action": {"gomod"}, "par0": {"new"}, "csrf": {page.View.Form.CSRF}}, session, cookie)
	result, err := service.SubmitAdminOwnerRenamePage(post.Context(), post)
	if err != nil || result.Status != http.StatusConflict || result.View.Outcome != frontend.AdminOwnerRenameReviewRequired || result.View.Form != nil || result.View.Receipt == nil || result.View.Receipt.ConfirmedCommands != 1 || strings.Contains(result.View.Message, "private") || len(store.calls) != 1 {
		t.Fatal(result, err)
	}
	if err := frontend.ValidateAdminOwnerRenameView(result.View); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminOwnerRenameMissingReturnOrMissingBodyCannotWrite(t *testing.T) {
	service, _, session, store := nativeOwnerRenameTestService(t)
	service.SettingsNavigation = nativeOwnerRenameTestNavigation{}
	r := nativeOwnerRenameTestRequest(t, http.MethodGet, nil, session, nativeOwnerRenameTestDailyCookie(t, service))
	page, err := service.LoadAdminOwnerRenamePage(r.Context(), r)
	if err != nil || page.View.Outcome != frontend.AdminOwnerRenamePending || page.View.Form != nil || page.View.ReturnURL != "" || len(store.calls) != 0 {
		t.Fatal("absent settings implementation advertised a form", page, err)
	}
	r.Method, r.Body = http.MethodPost, nil
	if _, err := service.SubmitAdminOwnerRenamePage(r.Context(), r); err == nil {
		t.Fatal("nil POST body admitted")
	}
	if len(store.calls) != 0 {
		t.Fatal("invalid input wrote")
	}
}

func TestNativeAdminOwnerRenameInputSeparatesGateAndRejectsPollution(t *testing.T) {
	for _, form := range []string{"siteid=1000&csrf=x&needpassword=secret&action=gomod", "siteid=1000&csrf=x&needpassword=secret&par0=new", "siteid=1000&csrf=x&action=gomod&par0=x&par0=y", "siteid=1000&csrf=x&action=gomod&par0=x&userid=71", "siteid=1000&csrf=x&action=gomod"} {
		values := nativeEnvelopeValues(t, "", form)
		if err := nativeAdminOwnerRenameInput(values, http.MethodPost); err == nil {
			t.Fatal("invalid gate/target/polluted input accepted", form)
		}
	}
	for _, raw := range []string{"https://example.test/admin/siteinfo.html?siteid=1000", "/admin/siteinfo.html?siteid=1000&sid=secret", "/admin/siteinfo.html?siteid=1000&siteid=1000", "/admin/siteinfo.html?siteid=1001", "/admin/siteinfo.html?siteid=1000#x"} {
		if nativeAdminOwnerRenameReturn(raw, "1000") {
			t.Fatal("unbound/credential return accepted", raw)
		}
	}
}
