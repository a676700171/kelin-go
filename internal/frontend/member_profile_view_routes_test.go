package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type profileViewServiceStub struct {
	result   MemberProfileViewResult
	err      error
	requests []*http.Request
}

func (s *profileViewServiceStub) LoadMemberProfileViewPage(_ context.Context, r *http.Request) (MemberProfileViewResult, error) {
	s.requests = append(s.requests, r)
	return s.result, s.err
}

func profileViewEngine(t *testing.T, service MemberProfileViewPageService) *gin.Engine {
	t.Helper()
	r := gin.New()
	f, err := NewMemberProfileViewFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeMemberProfileViewConstructorAndAtomicThreeRoutes(t *testing.T) {
	var typedNil *profileViewServiceStub
	for _, service := range []MemberProfileViewPageService{nil, typedNil} {
		if f, err := NewMemberProfileViewFrontend(service); err == nil || f != nil {
			t.Fatal("missing actual profile service constructed a fake page")
		}
	}
	f, err := NewMemberProfileViewFrontend(&profileViewServiceStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
	for _, conflict := range []struct{ method, path string }{
		{http.MethodGet, MemberProfileViewPath}, {http.MethodPost, MemberProfileViewPath}, {http.MethodGet, MemberProfileViewStylesheetPath},
	} {
		r := gin.New()
		r.Handle(conflict.method, conflict.path, func(*gin.Context) {})
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
			t.Fatal("route conflict left a partial profile batch")
		}
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 3 {
		t.Fatal("complete native profile batch not registered", err)
	}
}

func TestNativeMemberProfileViewDelegatesReadRequestOnceWithoutConsumingBody(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		service := &profileViewServiceStub{result: MemberProfileViewResult{Status: http.StatusOK, View: profileViewFixture()}}
		r := profileViewEngine(t, service)
		requestBody := "siteid=1000&touserid=102&sid=QA-INBOUND-SID"
		request := httptest.NewRequest(method, MemberProfileViewPath+"?siteid=1000&touserid=102", strings.NewReader(requestBody))
		request.Header.Set("Cookie", "qa_identity=opaque")
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		if w.Code != http.StatusOK || len(service.requests) != 1 || service.requests[0] != request || request.Form != nil || request.PostForm != nil {
			t.Fatal("adapter consumed request or replaced actual service admission")
		}
		remaining, err := io.ReadAll(request.Body)
		if err != nil || string(remaining) != requestBody || request.Header.Get("Cookie") != "qa_identity=opaque" {
			t.Fatal("adapter altered original body/cookie", err)
		}
	}
}

func TestNativeMemberProfileViewStatusOutcomesAreExact(t *testing.T) {
	for _, item := range []struct {
		outcome MemberProfileViewOutcome
		status  int
	}{
		{MemberProfileViewReady, 200}, {MemberProfileViewDenied, 401}, {MemberProfileViewDenied, 403},
		{MemberProfileViewNotFound, 404}, {MemberProfileViewInvalid, 400}, {MemberProfileViewLocked, 403}, {MemberProfileViewPending, 503},
	} {
		view := profileViewFixture()
		view.Outcome = item.outcome
		service := &profileViewServiceStub{result: MemberProfileViewResult{Status: item.status, View: view}}
		w := httptest.NewRecorder()
		profileViewEngine(t, service).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileViewPath, nil))
		if w.Code != item.status || len(service.requests) != 1 {
			t.Fatal("actual service outcome/status was changed", item)
		}
	}
}

func TestNativeMemberProfileViewInvalidResultsFailBeforeCookiesAndPrivateErrors(t *testing.T) {
	for _, mutate := range []func(*profileViewServiceStub){
		func(s *profileViewServiceStub) { s.err = errors.New("PRIVATE SQL password raw contact") },
		func(s *profileViewServiceStub) { s.result.Status = http.StatusCreated },
		func(s *profileViewServiceStub) { s.result.View.Data.UserID = "103" },
		func(s *profileViewServiceStub) { s.result.SetCookies = []string{"invalid\r\nCookie: PRIVATE"} },
		func(s *profileViewServiceStub) { s.result.View.Data.Contacts = nil },
	} {
		service := &profileViewServiceStub{result: MemberProfileViewResult{Status: http.StatusOK, View: profileViewFixture(), SetCookies: []string{"qa_side_effect=1; Path=/"}}}
		mutate(service)
		r := gin.New()
		var logged []string
		r.Use(func(c *gin.Context) {
			c.Next()
			for _, err := range c.Errors {
				logged = append(logged, err.Error())
			}
		})
		f, err := NewMemberProfileViewFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileViewPath, nil))
		if w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 ||
			strings.Contains(w.Body.String(), "QA private") || strings.Contains(w.Body.String()+strings.Join(logged, ""), "PRIVATE") {
			t.Fatal("failed presentation committed cookies or leaked untrusted service error")
		}
	}
}

func TestNativeMemberProfileViewStylesheetExactAndBusinessFree(t *testing.T) {
	service := &profileViewServiceStub{}
	w := httptest.NewRecorder()
	profileViewEngine(t, service).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileViewStylesheetPath+"?v="+MemberProfileViewStylesheetVersion, nil))
	expected, err := memberProfileViewAssets.ReadFile("assets/member-profile-view.css")
	if err != nil || w.Code != 200 || !bytes.Equal(w.Body.Bytes(), expected) || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		len(service.requests) != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("CSS bytes/MIME changed or invoked business service", err)
	}
	for _, redesigned := range []string{"display: grid", "grid-template", "border-radius", "background:"} {
		if bytes.Contains(expected, []byte(redesigned)) {
			t.Fatal("read-only profile stylesheet redesigned original skin", redesigned)
		}
	}
}

func TestNativeMemberProfileViewRedirectRequiresZeroViewAndNativePublicURL(t *testing.T) {
	valid := LoginPath + "?siteid=1000&backurl=%2Fbbs%2Fuserinfomore.html%3Fsiteid%3D1000%26touserid%3D102"
	service := &profileViewServiceStub{result: MemberProfileViewResult{Status: http.StatusSeeOther, RedirectURL: valid, SetCookies: []string{"qa_cookie=1; Path=/"}}}
	w := httptest.NewRecorder()
	profileViewEngine(t, service).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileViewPath, nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != valid || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("real native redirect/cookie/status changed")
	}
	for _, mutate := range []func(*MemberProfileViewResult){
		func(r *MemberProfileViewResult) { r.View = profileViewFixture() },
		func(r *MemberProfileViewResult) { r.RedirectURL = "/bbs/userinfomore.aspx?siteid=1000" },
		func(r *MemberProfileViewResult) { r.RedirectURL = "https://other.example.test/login.html" },
		func(r *MemberProfileViewResult) { r.RedirectURL = LoginPath + "?siteid=1000&sid=PRIVATE" },
		func(r *MemberProfileViewResult) {
			r.RedirectURL = LoginPath + "?siteid=1000&backurl=%2Fbbs%2Fuserinfomore.aspx"
		},
	} {
		result := MemberProfileViewResult{Status: http.StatusSeeOther, RedirectURL: valid, SetCookies: []string{"qa_cookie=1; Path=/"}}
		mutate(&result)
		w = httptest.NewRecorder()
		profileViewEngine(t, &profileViewServiceStub{result: result}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileViewPath, nil))
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("invalid redirect emitted navigation/private cookie")
		}
	}
}

func TestNativeMemberProfileViewDoesNotRegisterLegacyOrOtherFunctionPages(t *testing.T) {
	service := &profileViewServiceStub{}
	r := profileViewEngine(t, service)
	for _, path := range []string{"/bbs/userinfomore.aspx", "/BBS/UserInfoMore.aspx", "/bbs/userinfo.html", "/bbs/togroupinfo.html", "/bbs/modifyinfo.html"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("details reader falsely registered another function", path)
		}
	}
	if len(service.requests) != 0 {
		t.Fatal("unsupported paths reached native details service")
	}
}
