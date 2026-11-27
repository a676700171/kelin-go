package frontend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type adminEditorsModifyServiceStub struct {
	result   AdminUserModifyResult
	err      error
	requests []*http.Request
}

func (s *adminEditorsModifyServiceStub) LoadAdminUserModifyPage(_ context.Context, request *http.Request) (AdminUserModifyResult, error) {
	s.requests = append(s.requests, request)
	return s.result, s.err
}

type adminEditorsAddServiceStub struct {
	result   AdminUserAddResult
	err      error
	requests []*http.Request
}

func (s *adminEditorsAddServiceStub) LoadAdminUserAddPage(_ context.Context, request *http.Request) (AdminUserAddResult, error) {
	s.requests = append(s.requests, request)
	return s.result, s.err
}

func adminEditorsEngine(t *testing.T, modify *adminEditorsModifyServiceStub, add *adminEditorsAddServiceStub) *gin.Engine {
	t.Helper()
	f, err := NewAdminUserEditorsFrontend(modify, add)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdminUserEditorsRoutesRequireBothTypedServices(t *testing.T) {
	var nilModify *adminEditorsModifyServiceStub
	var nilAdd *adminEditorsAddServiceStub
	for _, pair := range []struct {
		modify AdminUserModifyPageService
		add    AdminUserAddPageService
	}{{nil, &adminEditorsAddServiceStub{}}, {&adminEditorsModifyServiceStub{}, nil}, {nilModify, &adminEditorsAddServiceStub{}}, {&adminEditorsModifyServiceStub{}, nilAdd}} {
		if _, err := NewAdminUserEditorsFrontend(pair.modify, pair.add); err == nil {
			t.Fatal("incomplete admin editor batch accepted")
		}
	}
	f, err := NewAdminUserEditorsFrontend(&adminEditorsModifyServiceStub{}, &adminEditorsAddServiceStub{})
	if err != nil {
		t.Fatal(err)
	}
	if f.RegisterNativeRoutes(nil) == nil {
		t.Fatal("nil engine accepted")
	}
}

func TestAdminUserEditorsRoutesAtomicAndSiteAssetOwnership(t *testing.T) {
	r := gin.New()
	r.GET(StylesheetPath, func(c *gin.Context) { c.Status(http.StatusOK) })
	f, err := NewAdminUserEditorsFrontend(&adminEditorsModifyServiceStub{}, &adminEditorsAddServiceStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 7 {
		t.Fatal("editor batch replaced/added shared Site assets")
	}
	before := len(r.Routes())
	if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("duplicate batch mutated routes")
	}
	conflict := gin.New()
	conflict.POST(AdminUserAddPath, func(c *gin.Context) { c.Status(http.StatusOK) })
	before = len(conflict.Routes())
	if f.RegisterNativeRoutes(conflict) == nil || len(conflict.Routes()) != before {
		t.Fatal("partial batch registered before conflict")
	}
}

func TestAdminUserEditorsRoutesForwardBothMethodsWithoutParsingCredentials(t *testing.T) {
	modify := &adminEditorsModifyServiceStub{result: AdminUserModifyResult{Status: http.StatusOK, View: adminEditorsModifyFixture()}}
	add := &adminEditorsAddServiceStub{result: AdminUserAddResult{Status: http.StatusOK, View: adminEditorsAddFixture()}}
	r := adminEditorsEngine(t, modify, add)
	for _, path := range []string{AdminUserModifyPath, AdminUserAddPath} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			req := httptest.NewRequest(method, path+"?siteid=1000", strings.NewReader("topassword=current-only&bt_return=return"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s status=%d: %s", method, path, rec.Code, rec.Body.String())
			}
			if req.Form != nil || req.PostForm != nil {
				t.Fatal("display adapter parsed service-owned credentials")
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("credential-bearing admin response was cacheable")
			}
		}
	}
	if len(modify.requests) != 2 || len(add.requests) != 2 {
		t.Fatal("services not invoked exactly once per request")
	}
}

func TestAdminUserEditorsRoutesRedirectMustCarryZeroView(t *testing.T) {
	modify := &adminEditorsModifyServiceStub{result: AdminUserModifyResult{Status: http.StatusSeeOther, RedirectURL: "/admin/users.html?siteid=1000"}}
	add := &adminEditorsAddServiceStub{result: AdminUserAddResult{Status: http.StatusFound, RedirectURL: "/admin/session-timeout.html?siteid=1000"}}
	r := adminEditorsEngine(t, modify, add)
	for _, path := range []string{AdminUserModifyPath, AdminUserAddPath} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusFound && rec.Code != http.StatusSeeOther {
			t.Fatal("real service redirect lost")
		}
		if strings.Contains(rec.Body.String(), "tb_nickname") || strings.Contains(rec.Body.String(), "tousername") {
			t.Fatal("redirect exposed editor")
		}
	}
	modify.result.View = adminEditorsModifyFixture()
	add.result.View = adminEditorsAddFixture()
	for _, path := range []string{AdminUserModifyPath, AdminUserAddPath} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Location") != "" {
			t.Fatal("mixed redirect/view accepted")
		}
	}
}

func TestAdminUserEditorsRoutesServiceFailureAndStatusFailClosed(t *testing.T) {
	modify := &adminEditorsModifyServiceStub{err: errors.New("fixture failure")}
	add := &adminEditorsAddServiceStub{err: errors.New("fixture failure")}
	r := adminEditorsEngine(t, modify, add)
	for _, path := range []string{AdminUserModifyPath, AdminUserAddPath} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "fixture-user") {
			t.Fatal("service failure exposed data")
		}
	}
	modify.err = nil
	modify.result = AdminUserModifyResult{Status: http.StatusForbidden, View: adminEditorsModifyFixture()}
	add.err = nil
	add.result = AdminUserAddResult{Status: http.StatusOK, View: adminEditorsAddFixture()}
	add.result.View.Outcome = AdminUserAddCreated
	for _, path := range []string{AdminUserModifyPath, AdminUserAddPath} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatal("denied/editor or incomplete success accepted")
		}
	}
}

func TestAdminUserEditorsRoutesOnlySixNativeRoutesAndStaticAssets(t *testing.T) {
	r := adminEditorsEngine(t, &adminEditorsModifyServiceStub{}, &adminEditorsAddServiceStub{})
	if len(r.Routes()) != 6 {
		t.Fatal("unexpected extra routes")
	}
	for _, route := range r.Routes() {
		if strings.Contains(strings.ToLower(route.Path), ".aspx") {
			t.Fatal("legacy alias registered")
		}
	}
	for _, asset := range []struct{ path, typ, marker string }{{AdminUserEditorsCSSPath, "text/css", "height:32px"}, {AdminUserEditorsJSPath, "text/javascript", "data-editor-popup"}} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, asset.path, nil))
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), asset.typ) || !strings.Contains(rec.Body.String(), asset.marker) {
			t.Fatal("editor asset not served")
		}
	}
	js, err := adminUserEditorFiles.ReadFile("assets/admin_user_editors.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{".aspx", "addEventListener(\"submit\"", "CheckSave();", "fetch(", "XMLHttpRequest"} {
		if strings.Contains(string(js), forbidden) {
			t.Fatalf("display JS gained business/validation %s", forbidden)
		}
	}
}
