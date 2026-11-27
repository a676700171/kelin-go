package frontend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type ownerRenameServiceFixture struct {
	result         AdminOwnerRenameResult
	err            error
	loads, submits int
	request        *http.Request
	body           string
	parsedBefore   bool
}

func (s *ownerRenameServiceFixture) LoadAdminOwnerRenamePage(_ context.Context, r *http.Request) (AdminOwnerRenameResult, error) {
	s.loads++
	s.request = r
	return s.result, s.err
}

func (s *ownerRenameServiceFixture) SubmitAdminOwnerRenamePage(_ context.Context, r *http.Request) (AdminOwnerRenameResult, error) {
	s.submits++
	s.request, s.parsedBefore = r, r.PostForm != nil || r.Form != nil
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return AdminOwnerRenameResult{}, err
	}
	s.body = string(data)
	return s.result, s.err
}

func ownerRenameEngineFixture(t *testing.T, service *ownerRenameServiceFixture) *gin.Engine {
	t.Helper()
	f, err := NewAdminOwnerRenameFrontend(service, service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdminOwnerRenameRequiresBothRealPageAndSubmitServices(t *testing.T) {
	service := &ownerRenameServiceFixture{}
	var typedNil *ownerRenameServiceFixture
	for _, pair := range []struct {
		page AdminOwnerRenamePageService
		post AdminOwnerRenameSubmitService
	}{{nil, service}, {service, nil}, {typedNil, service}, {service, typedNil}} {
		if _, err := NewAdminOwnerRenameFrontend(pair.page, pair.post); err == nil {
			t.Fatal("missing real service accepted")
		}
	}
	f, err := NewAdminOwnerRenameFrontend(service, service)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
}

func TestAdminOwnerRenameDelegatesExactRequestOnceWithoutParsing(t *testing.T) {
	service := &ownerRenameServiceFixture{result: AdminOwnerRenameResult{Status: http.StatusOK, View: ownerRenameViewFixture(), SetCookies: []string{"native-proof=cookie-only; Path=/; HttpOnly"}}}
	r := ownerRenameEngineFixture(t, service)
	get := httptest.NewRequest(http.MethodGet, AdminOwnerRenamePath+"?siteid=1000", nil)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, get)
	if out.Code != http.StatusOK || service.loads != 1 || service.submits != 0 || service.request != get ||
		out.Header().Get("Cache-Control") != "no-store" || out.Header().Get("Set-Cookie") == "" || strings.Contains(out.Body.String(), "cookie-only") {
		t.Fatal("GET handoff/cookie-only response changed")
	}
	body := "action=gomod&par0=%20%20&siteid=1000&csrf=actual-native-token&g=Save"
	post := httptest.NewRequest(http.MethodPost, AdminOwnerRenamePath, strings.NewReader(body))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, post)
	if out.Code != http.StatusOK || service.submits != 1 || service.loads != 1 || service.request != post || service.parsedBefore || service.body != body {
		t.Fatal("POST was reparsed/trimmed or delegated more than once")
	}
}

func TestAdminOwnerRenamePreflightsWholeBatchAndExistingWildcards(t *testing.T) {
	service := &ownerRenameServiceFixture{}
	for _, existing := range []struct{ method, path string }{
		{http.MethodGet, AdminOwnerRenamePath}, {http.MethodPost, AdminOwnerRenamePath},
		{http.MethodGet, AdminOwnerRenameStylesheetPath}, {http.MethodGet, "/admin/*rest"},
		{http.MethodPost, "/admin/:name"}, {http.MethodGet, "/Template/unified/*rest"},
	} {
		r := gin.New()
		r.Handle(existing.method, existing.path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
		before := map[string]string{}
		for _, route := range r.Routes() {
			before[route.Method+" "+route.Path] = route.Handler
		}
		f, err := NewAdminOwnerRenameFrontend(service, service)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.RegisterNativeRoutes(r); err == nil {
			t.Fatalf("overlap not rejected: %s %s", existing.method, existing.path)
		}
		after := map[string]string{}
		for _, route := range r.Routes() {
			after[route.Method+" "+route.Path] = route.Handler
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatal("failed preflight partially mutated engine")
		}
	}
}

func TestAdminOwnerRenameRegistersOnlyOwnedNativeRoutesAndCompactCSS(t *testing.T) {
	r := ownerRenameEngineFixture(t, &ownerRenameServiceFixture{})
	if len(r.Routes()) != 3 {
		t.Fatal("common assets or aliases were registered again")
	}
	for _, raw := range []string{"/admin/modifyusername00.aspx", "/hjw/ModifyUserName00.aspx", StylesheetPath, HeaderInteractionScriptPath} {
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, raw, nil))
		if out.Code != http.StatusNotFound {
			t.Fatal("legacy/common route ownership changed")
		}
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, AdminOwnerRenameStylesheetPath, nil))
	if out.Code != http.StatusOK || !strings.Contains(out.Header().Get("Content-Type"), "text/css") ||
		!strings.Contains(out.Body.String(), "height:32px") || !strings.Contains(out.Body.String(), ".kl-admin-owner-rename") {
		t.Fatal("compact scoped stylesheet missing")
	}
}

func TestAdminOwnerRenameStatusReceiptAndRedirectDoNotInventSuccessOrLeak(t *testing.T) {
	view := ownerRenameViewFixture()
	view.Outcome = AdminOwnerRenameUpdated
	view.Receipt = &AdminOwnerRenameReceipt{Attempted: true, Complete: true, ConfirmedCommands: 2}
	for _, result := range []AdminOwnerRenameResult{
		{Status: http.StatusForbidden, View: view},
		{Status: http.StatusSeeOther, View: view, RedirectURL: "/admin/siteinfo.html?siteid=1000"},
		{Status: http.StatusOK, View: view, SetCookies: []string{"invalid=secret\r\nX-Private: secret"}},
	} {
		service := &ownerRenameServiceFixture{result: result}
		out := httptest.NewRecorder()
		ownerRenameEngineFixture(t, service).ServeHTTP(out, httptest.NewRequest(http.MethodGet, AdminOwnerRenamePath, nil))
		if out.Code != http.StatusServiceUnavailable || strings.Contains(out.Body.String(), "actual-owner") || out.Header().Get("Set-Cookie") != "" {
			t.Fatal("invalid result/status/redirect/cookie exposed a form or success")
		}
	}
	service := &ownerRenameServiceFixture{result: AdminOwnerRenameResult{Status: http.StatusFound, RedirectURL: "/waplogin.html?siteid=1000"}}
	out := httptest.NewRecorder()
	ownerRenameEngineFixture(t, service).ServeHTTP(out, httptest.NewRequest(http.MethodGet, AdminOwnerRenamePath, nil))
	if out.Code != http.StatusFound || out.Header().Get("Location") != service.result.RedirectURL || strings.Contains(out.Body.String(), "data-owner-rename-form") {
		t.Fatal("actual zero-view login redirect changed")
	}
	service = &ownerRenameServiceFixture{result: AdminOwnerRenameResult{Status: http.StatusOK, View: ownerRenameViewFixture()}, err: errors.New("private SQL/SID exception")}
	out = httptest.NewRecorder()
	ownerRenameEngineFixture(t, service).ServeHTTP(out, httptest.NewRequest(http.MethodGet, AdminOwnerRenamePath, nil))
	if out.Code != http.StatusServiceUnavailable || out.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("provider error became a raw diagnostic or invented form")
	}
}
