package frontend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type memberMobileUATestService struct {
	result  MemberMobileUAResult
	err     error
	calls   int
	request *http.Request
	body    io.ReadCloser
	kind    MemberMobileUAKind
}

func (s *memberMobileUATestService) load(r *http.Request, kind MemberMobileUAKind) (MemberMobileUAResult, error) {
	s.calls++
	s.request = r
	s.body = r.Body
	s.kind = kind
	return s.result, s.err
}
func (s *memberMobileUATestService) LoadMemberMobileUAViewPage(_ context.Context, r *http.Request) (MemberMobileUAResult, error) {
	return s.load(r, MemberMobileUAViewKind)
}
func (s *memberMobileUATestService) LoadMemberMobileUAAddPage(_ context.Context, r *http.Request) (MemberMobileUAResult, error) {
	return s.load(r, MemberMobileUAAddKind)
}

func TestNativeMemberMobileUAConstructorAndAtomicOriginalSixRoutes(t *testing.T) {
	if _, err := NewMemberMobileUAFrontend(nil); err == nil {
		t.Fatal("nil service accepted")
	}
	var typed *memberMobileUATestService
	if _, err := NewMemberMobileUAFrontend(typed); err == nil {
		t.Fatal("typed nil service accepted")
	}
	service := &memberMobileUATestService{}
	front, err := NewMemberMobileUAFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET(MemberMobileUAAddPath, func(*gin.Context) {})
	if front.RegisterNativeRoutes(r) == nil || len(r.Routes()) != 1 {
		t.Fatal("conflict partially installed new UA routes")
	}
	r = gin.New()
	if err := front.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 6 {
		t.Fatal("original detail/add and asset routes missing")
	}
	for _, route := range r.Routes() {
		if route.Path == "/wapstyle/mobileua.html" || strings.Contains(route.Path, ".aspx") {
			t.Fatal("old list route or ASPX alias replaced")
		}
	}
}

func TestNativeMemberMobileUADelegatesGETAndPOSTUnchangedOnce(t *testing.T) {
	for _, spec := range []struct {
		method, path string
		kind         MemberMobileUAKind
	}{{http.MethodGet, MemberMobileUAViewPath, MemberMobileUAViewKind}, {http.MethodPost, MemberMobileUAViewPath, MemberMobileUAViewKind}, {http.MethodGet, MemberMobileUAAddPath, MemberMobileUAAddKind}, {http.MethodPost, MemberMobileUAAddPath, MemberMobileUAAddKind}} {
		service := &memberMobileUATestService{result: MemberMobileUAResult{Status: http.StatusOK, View: memberMobileUAFixture(spec.kind)}}
		front, _ := NewMemberMobileUAFrontend(service)
		r := gin.New()
		if err := front.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(spec.method, spec.path+"?action=OK&id=0", strings.NewReader("action=gomod"))
		originalBody := request.Body
		response := httptest.NewRecorder()
		r.ServeHTTP(response, request)
		if response.Code != http.StatusOK || service.calls != 1 || service.request != request || service.body != originalBody || service.kind != spec.kind {
			t.Fatal("UA source request changed or delegated twice")
		}
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != "action=gomod" {
			t.Fatal("frontend consumed original Form-first request body")
		}
	}
}

func TestNativeMemberMobileUAStatusOutcomesAreExact(t *testing.T) {
	for _, spec := range []struct {
		outcome MemberMobileUAOutcome
		status  int
	}{{MemberMobileUAForm, 200}, {MemberMobileUAInvalid, 200}, {MemberMobileUACommitted, 200}, {MemberMobileUAMissing, 404}, {MemberMobileUADenied, 401}, {MemberMobileUADenied, 403}, {MemberMobileUAPending, 503}} {
		if !memberMobileUAStatus(spec.outcome, spec.status) || memberMobileUAStatus(spec.outcome, 201) {
			t.Fatal("source UA status branch changed")
		}
	}
}

func TestNativeMemberMobileUAOriginalUnsetAndGuestRedirectNeedZeroView(t *testing.T) {
	service := &memberMobileUATestService{result: MemberMobileUAResult{Status: http.StatusFound, RedirectURL: HomepagePath + "?siteid=1000&sid=-2-0-0-0-320"}}
	front, _ := NewMemberMobileUAFrontend(service)
	r := gin.New()
	if err := front.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, MemberMobileUAViewPath+"?id=0", nil))
	if response.Code != http.StatusFound || response.Header().Get("Location") != service.result.RedirectURL {
		t.Fatal("original anonymous unset redirect required fake member/detail payload")
	}
	service.result.View = memberMobileUAFixture(MemberMobileUAViewKind)
	response = httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, MemberMobileUAViewPath, nil))
	if response.Header().Get("Location") != "" || response.Code < 500 {
		t.Fatal("redirect with fabricated view payload accepted")
	}
}

func TestNativeMemberMobileUAFailuresDoNotLeakErrorsOrWriteCookies(t *testing.T) {
	service := &memberMobileUATestService{err: errors.New("raw SQL/password private failure"), result: MemberMobileUAResult{Status: http.StatusOK, SetCookies: []string{"bad\r\nheader"}, View: memberMobileUAFixture(MemberMobileUAAddKind)}}
	front, _ := NewMemberMobileUAFrontend(service)
	r := gin.New()
	if err := front.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest(http.MethodPost, MemberMobileUAAddPath, nil))
	if response.Header().Get("Set-Cookie") != "" || strings.Contains(response.Body.String(), "raw SQL") || strings.Contains(response.Body.String(), "password") {
		t.Fatal("UA failed source result leaked private error or cookies")
	}
}

func TestNativeMemberMobileUAResourcesAreExactAndBusinessFree(t *testing.T) {
	service := &memberMobileUATestService{}
	front, _ := NewMemberMobileUAFrontend(service)
	r := gin.New()
	if err := front.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{MemberMobileUAStylesheetPath, MemberMobileUAScriptPath} {
		response := httptest.NewRecorder()
		r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Body.Len() == 0 || service.calls != 0 {
			t.Fatal("UA display asset invoked business source")
		}
	}
}
