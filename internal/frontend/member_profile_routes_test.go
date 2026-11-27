package frontend

import (
	"bytes"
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

// SOURCE_NOT_RUN: test doubles never execute account reads/writes or auth.
type memberProfileRouteStub struct {
	directoryResult MemberProfileDirectoryResult
	detailsResult   MemberProfileDetailsResult
	err             error
	requests        []*http.Request
	contexts        []context.Context
	kinds           []string
}

func (s *memberProfileRouteStub) LoadMemberProfileDirectory(ctx context.Context, r *http.Request) (MemberProfileDirectoryResult, error) {
	s.requests = append(s.requests, r)
	s.contexts = append(s.contexts, ctx)
	s.kinds = append(s.kinds, "directory")
	return s.directoryResult, s.err
}
func (s *memberProfileRouteStub) LoadMemberProfileDetails(ctx context.Context, r *http.Request) (MemberProfileDetailsResult, error) {
	s.requests = append(s.requests, r)
	s.contexts = append(s.contexts, ctx)
	s.kinds = append(s.kinds, "details")
	return s.detailsResult, s.err
}

func memberProfileRouteEngine(t *testing.T, service MemberProfilePageService) *gin.Engine {
	t.Helper()
	f, err := NewMemberProfileFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func memberProfileSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func memberProfileAssertUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != "FUNCTION_UNAVAILABLE\n" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("invalid profile result committed headers/private page")
	}
}

func TestNativeMemberProfileConstructorAndAtomicFiveRouteBatch(t *testing.T) {
	var typedNil *memberProfileRouteStub
	for _, service := range []MemberProfilePageService{nil, typedNil} {
		if f, err := NewMemberProfileFrontend(service); err == nil || f != nil {
			t.Fatal("missing profile service accepted")
		}
	}
	var nilFrontend *MemberProfileFrontend
	for _, f := range []*MemberProfileFrontend{nilFrontend, {}, {service: typedNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid profile frontend mutated engine")
		}
	}
	f, _ := NewMemberProfileFrontend(&memberProfileRouteStub{})
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
	for _, collision := range []struct{ method, path string }{
		{http.MethodGet, MemberProfileDirectoryPath}, {http.MethodPost, MemberProfileDirectoryPath},
		{http.MethodGet, MemberProfileDetailsPath}, {http.MethodPost, MemberProfileDetailsPath}, {http.MethodGet, MemberProfileStylesheetPath},
	} {
		r := gin.New()
		r.Handle(collision.method, collision.path, func(*gin.Context) {})
		before := memberProfileSignatures(r)
		if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, memberProfileSignatures(r)) {
			t.Fatal("profile conflict left partial routes")
		}
	}
	r := gin.New()
	for _, path := range []string{StylesheetPath, LoginLogoPath, LoginBackgroundPath} {
		r.GET(path, func(*gin.Context) {})
	}
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 8 {
		t.Fatal("profile duplicated common assets", err)
	}
	before := memberProfileSignatures(r)
	if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, memberProfileSignatures(r)) {
		t.Fatal("re-register mutated production routes")
	}
}

func TestNativeMemberProfileDelegatesOriginalRequestsOnceWithoutLoggingSecrets(t *testing.T) {
	s := &memberProfileRouteStub{err: errors.New("PRIVATE password Cookie SID SQL request error")}
	r := gin.New()
	var recordedErrors []string
	r.Use(func(c *gin.Context) {
		c.Next()
		for _, e := range c.Errors {
			recordedErrors = append(recordedErrors, e.Error())
		}
	})
	f, err := NewMemberProfileFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	index := 0
	for _, item := range []struct{ path, kind string }{{MemberProfileDirectoryPath, "directory"}, {MemberProfileDetailsPath, "details"}} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			const body = "action=gomod&siteid=1000&classid=0&sid=QA_original&age=23&mobile=QA_private&csrf=QA_binding"
			request := httptest.NewRequest(method, item.path+"?action=probe&siteid=1000", strings.NewReader(body))
			request.Host = "alternate.test:8080"
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.Header.Set("Cookie", "qa_original=private")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, request)
			memberProfileAssertUnavailable(t, w)
			remaining, err := io.ReadAll(request.Body)
			if err != nil || string(remaining) != body || s.requests[index] != request || s.contexts[index] != request.Context() || s.kinds[index] != item.kind || request.Form != nil || request.PostForm != nil || request.URL.RawQuery != "action=probe&siteid=1000" || request.Header.Get("Cookie") != "qa_original=private" || request.Host != "alternate.test:8080" {
				t.Fatal("profile adapter consumed/changed original auth/input context")
			}
			index++
		}
	}
	if len(s.requests) != 4 {
		t.Fatal("profile request repeated")
	}
	if len(recordedErrors) != 4 {
		t.Fatal("profile logging boundary was not observed")
	}
	for _, err := range recordedErrors {
		if strings.Contains(err, "PRIVATE") {
			t.Fatal("raw service error was attached to logging middleware")
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/bbs/modifyuserinfo.aspx"}, {http.MethodPost, "/bbs/ModifyInfo.aspx"},
		{http.MethodGet, "/wapreg.html"}, {http.MethodGet, "/bbs/modifypw.html"},
		{http.MethodPut, MemberProfileDetailsPath}, {http.MethodPost, MemberProfileStylesheetPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
		if w.Code != http.StatusNotFound || len(s.requests) != 4 {
			t.Fatal("legacy/unmigrated/unsupported route reached profile service")
		}
	}
}

func TestNativeMemberProfileStylesheetIsExactAndBusinessFree(t *testing.T) {
	s := &memberProfileRouteStub{}
	expected, err := memberProfileAssets.ReadFile("assets/member-profile.css")
	if err != nil || len(expected) == 0 {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	memberProfileRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileStylesheetPath, nil))
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), expected) || w.Header().Get("Content-Type") != "text/css; charset=utf-8" || len(s.requests) != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("profile CSS altered bytes or invoked auth/write")
	}
	for _, required := range []string{"height: 32px", "min-height: 32px", "display: inline", ":focus-visible", "max-width: 100%"} {
		if !bytes.Contains(expected, []byte(required)) {
			t.Fatal("compact CSS source invariant missing", required)
		}
	}
	for _, redesign := range []string{"display: grid", "grid-template-columns", "minmax("} {
		if bytes.Contains(expected, []byte(redesign)) {
			t.Fatal("profile route served redesigned grid CSS", redesign)
		}
	}
	if memberProfileForcedFullWidthCSS.Match(expected) {
		t.Fatal("profile route served forced full-width controls")
	}
}

func TestNativeMemberProfileRedirectRequiresZeroViewAndPublicNativeLocation(t *testing.T) {
	for _, path := range []string{MemberProfileDirectoryPath, MemberProfileDetailsPath} {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			s := &memberProfileRouteStub{directoryResult: MemberProfileDirectoryResult{Status: status, RedirectURL: LoginPath + "?siteid=1000"}, detailsResult: MemberProfileDetailsResult{Status: status, RedirectURL: LoginPath + "?siteid=1000"}}
			w := httptest.NewRecorder()
			memberProfileRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
			if w.Code != status || w.Header().Get("Location") != LoginPath+"?siteid=1000" || w.Body.Len() != 0 {
				t.Fatal("valid native profile redirect was changed")
			}
		}
	}
	for _, mutate := range []func(*MemberProfileDetailsResult){
		func(r *MemberProfileDetailsResult) { r.View = memberProfileDetailsFixture() },
		func(r *MemberProfileDetailsResult) { r.RedirectURL = "/bbs/ModifyInfo.aspx" },
		func(r *MemberProfileDetailsResult) { r.RedirectURL = LoginPath + "?siteid=1000&sid=PRIVATE" },
		func(r *MemberProfileDetailsResult) {
			r.RedirectURL = LoginPath + "?siteid=1000&backurl=%2Fmyfile.html%3Fsid%3DPRIVATE"
		},
		func(r *MemberProfileDetailsResult) { r.RedirectURL = "https://outside.test/waplogin.html" },
		func(r *MemberProfileDetailsResult) { r.Status = http.StatusTemporaryRedirect },
		func(r *MemberProfileDetailsResult) { r.SetCookies = []string{"private=1\r\nInjected: secret"} },
	} {
		s := &memberProfileRouteStub{detailsResult: MemberProfileDetailsResult{Status: http.StatusSeeOther, RedirectURL: LoginPath + "?siteid=1000", SetCookies: []string{"qa_cookie=1; Path=/; HttpOnly"}}}
		mutate(&s.detailsResult)
		w := httptest.NewRecorder()
		memberProfileRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, MemberProfileDetailsPath, nil))
		memberProfileAssertUnavailable(t, w)
	}
}

func TestNativeMemberProfileStatusAndPrivateResultFailBeforeHeaders(t *testing.T) {
	for _, item := range []struct {
		outcome MemberProfileOutcome
		status  int
	}{
		{MemberProfileForm, http.StatusOK}, {MemberProfileUpdated, http.StatusOK},
		{MemberProfileInvalid, http.StatusUnprocessableEntity}, {MemberProfileDenied, http.StatusForbidden}, {MemberProfilePending, http.StatusServiceUnavailable},
	} {
		view := memberProfileDetailsFixture()
		view.Outcome = item.outcome
		if item.outcome == MemberProfileUpdated {
			view.Receipt = &MemberProfileUpdateReceipt{UserID: "102", Committed: true, ReadBackVerified: true}
		}
		s := &memberProfileRouteStub{detailsResult: MemberProfileDetailsResult{Status: item.status, View: view, SetCookies: []string{"qa_cookie=1; Path=/"}}}
		w := httptest.NewRecorder()
		memberProfileRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, MemberProfileDetailsPath, nil))
		if w.Code != item.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), s.detailsResult.SetCookies) {
			t.Fatal("profile service outcome/status/headers changed")
		}
	}
	for _, mutate := range []func(*MemberProfileDetailsResult){
		func(r *MemberProfileDetailsResult) { r.Status = http.StatusForbidden },
		func(r *MemberProfileDetailsResult) { r.View.Outcome = MemberProfileUpdated },
		func(r *MemberProfileDetailsResult) { r.View.Form.HiddenFields[0].Value = "2000" },
		func(r *MemberProfileDetailsResult) { r.View.Form.Values.Remark = "bad\x00text" },
	} {
		s := &memberProfileRouteStub{detailsResult: MemberProfileDetailsResult{Status: http.StatusOK, View: memberProfileDetailsFixture(), SetCookies: []string{"qa_cookie=1; Path=/"}}}
		mutate(&s.detailsResult)
		w := httptest.NewRecorder()
		memberProfileRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, MemberProfileDetailsPath, nil))
		memberProfileAssertUnavailable(t, w)
	}
}
