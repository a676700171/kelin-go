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

type memberEditorTestService struct {
	result  MemberProfileEditorResult
	err     error
	request *http.Request
	kind    MemberProfileEditorKind
	calls   int
}

func (s *memberEditorTestService) LoadMemberProfileEditorPage(_ context.Context, r *http.Request, kind MemberProfileEditorKind) (MemberProfileEditorResult, error) {
	s.request = r
	s.kind = kind
	s.calls++
	return s.result, s.err
}

func TestMemberProfileEditorsRoutesRequireRealServiceAndNativeFamily(t *testing.T) {
	var typedNil *memberEditorTestService
	for _, service := range []MemberProfileEditorPageService{nil, typedNil} {
		if _, err := NewMemberProfileEditorsFrontend(service); err == nil {
			t.Fatal("missing real service accepted")
		}
	}
	r := gin.New()
	f, err := NewMemberProfileEditorsFrontend(&memberEditorTestService{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 14 {
		t.Fatal("expected6 GET/POST editors + device GET + CSS", len(r.Routes()))
	}
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, ".aspx") {
			t.Fatal("legacy route was registered")
		}
		if route.Method == http.MethodPost && route.Path == memberEditorPaths[MemberEditorDevice] {
			t.Fatal("invented device POST")
		}
	}
}
func TestMemberProfileEditorsRoutesAreAtomicOnExactAndWildcardConflict(t *testing.T) {
	for _, path := range []string{MemberProfileEditorsStylesheetPath, "/bbs/*any"} {
		r := gin.New()
		r.GET(path, func(*gin.Context) {})
		before := len(r.Routes())
		f, _ := NewMemberProfileEditorsFrontend(&memberEditorTestService{})
		if err := f.RegisterNativeRoutes(r); err == nil {
			t.Fatal("route conflict accepted", path)
		}
		if len(r.Routes()) != before {
			t.Fatal("partial route registration", path)
		}
	}
}
func TestMemberProfileEditorsRouteForwardsOriginalRequestAndKind(t *testing.T) {
	service := &memberEditorTestService{result: MemberProfileEditorResult{Status: http.StatusOK, View: memberEditorFixture(MemberEditorPassword), SetCookies: []string{"qa_session=value; Path=/; HttpOnly"}}}
	f, _ := NewMemberProfileEditorsFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/bbs/modifypw.html?siteid=1000", strings.NewReader("action=gomod&txtoldPW=QA&txtnewPW=QA2&txtrePW=QA2"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	if service.request != req || service.kind != MemberEditorPassword || service.calls != 1 || out.Code != http.StatusOK || out.Header().Get("Set-Cookie") == "" {
		t.Fatal("request cloned/consumed, wrong family or missing actual cookie", out.Code)
	}
	if strings.Contains(out.Body.String(), "QA2") {
		t.Fatal("password body reflected")
	}
}
func TestMemberProfileEditorsRouteRejectsMismatchedAndUncommittedResults(t *testing.T) {
	for _, change := range []func(*MemberProfileEditorResult){func(r *MemberProfileEditorResult) { r.View.Kind = MemberEditorCard }, func(r *MemberProfileEditorResult) { r.View.Outcome = MemberEditorUpdated }, func(r *MemberProfileEditorResult) { r.Status = http.StatusForbidden }, func(r *MemberProfileEditorResult) { r.SetCookies = []string{"x=value\r\nInjected: yes"} }} {
		result := MemberProfileEditorResult{Status: http.StatusOK, View: memberEditorFixture(MemberEditorPassword)}
		change(&result)
		service := &memberEditorTestService{result: result}
		f, _ := NewMemberProfileEditorsFrontend(service)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/bbs/modifypw.html", nil))
		if out.Code != http.StatusServiceUnavailable {
			t.Fatal("contradictory service result rendered", out.Code)
		}
	}
}
func TestMemberProfileEditorsRouteDoesNotLeakPrivateServiceErrors(t *testing.T) {
	service := &memberEditorTestService{err: errors.New("QA secret password SQL connection")}
	f, _ := NewMemberProfileEditorsFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/bbs/modifypw.html", nil))
	if out.Code != http.StatusServiceUnavailable || strings.Contains(out.Body.String(), "QA secret") {
		t.Fatal("private service error escaped")
	}
}
func TestMemberProfileEditorsNativeRedirectAndCSS(t *testing.T) {
	for _, target := range []string{"https://external.example.test/", "/bbs/modifypw.aspx", "/waplogin.html?siteid=1000&password=QA", "/waplogin.html?siteid=1000&siteid=1001"} {
		if memberEditorRedirect(target, 0) {
			t.Fatal("non-native/credential/duplicate redirect accepted", target)
		}
	}
	service := &memberEditorTestService{result: MemberProfileEditorResult{Status: http.StatusSeeOther, RedirectURL: "/waplogin.html?siteid=1000"}}
	f, _ := NewMemberProfileEditorsFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/bbs/modifypw.html", nil))
	if out.Code != http.StatusSeeOther || out.Header().Get("Location") != "/waplogin.html?siteid=1000" {
		t.Fatal("actual native redirect lost")
	}
	css := httptest.NewRecorder()
	r.ServeHTTP(css, httptest.NewRequest(http.MethodGet, MemberProfileEditorsStylesheetPath, nil))
	if css.Code != http.StatusOK || !strings.Contains(css.Body.String(), "height: 32px;") || !strings.Contains(css.Body.String(), "width: auto;") || strings.Contains(css.Body.String(), "display: grid") {
		t.Fatal("original compact stylesheet missing")
	}
}
