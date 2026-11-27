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

// This test double proves adapter delegation only, not registration writes.
type registrationRouteStub struct {
	result   RegistrationResult
	err      error
	requests []*http.Request
	contexts []context.Context
}

func (s *registrationRouteStub) LoadRegistrationPage(ctx context.Context, request *http.Request) (RegistrationResult, error) {
	s.requests = append(s.requests, request)
	s.contexts = append(s.contexts, ctx)
	return s.result, s.err
}

func registrationRouteEngine(t *testing.T, service RegistrationPageService) *gin.Engine {
	t.Helper()
	f, err := NewRegistrationFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func registrationRoutePendingView() RegistrationView {
	return RegistrationView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", Lang: "0", SiteName: "QA"},
		Outcome:     RegistrationPending,
		Message:     "QA real dependencies pending",
		ReturnLinks: []BookListLink{{Key: "home", Label: "QA return", URL: "/wapindex.html?siteid=1000&classid=0"}},
	}
}

func assertRegistrationRouteUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 ||
		w.Header().Get("Location") != "" || w.Header().Get("Cache-Control") != "no-store" ||
		w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("rejected registration result leaked headers or private output", w.Code, w.Header(), w.Body.String())
	}
}

func registrationRouteSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func TestNativeRegistrationKeepsExistingSiteAssets(t *testing.T) {
	assets := []struct{ path, mime, body string }{
		{StylesheetPath, "text/css; charset=utf-8", "site-owned-css"},
		{LoginLogoPath, "image/gif", "site-owned-logo"},
		{LoginBackgroundPath, "image/jpeg", "site-owned-background"},
	}
	r := gin.New()
	existing := make(map[string]bool, len(assets))
	for _, asset := range assets {
		asset := asset
		existing[http.MethodGet+" "+asset.path] = true
		r.GET(asset.path, func(c *gin.Context) {
			c.Header("X-Site-Owned-Asset", asset.body)
			c.Data(http.StatusOK, asset.mime, []byte(asset.body))
		})
	}
	service := &registrationRouteStub{}
	frontend, err := NewRegistrationFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	if err := frontend.RegisterNativeRoutes(r); err != nil {
		t.Fatalf("registration cannot compose with existing Site-owned assets: %v", err)
	}
	wanted := map[string]bool{
		http.MethodGet + " " + RegistrationPath:           true,
		http.MethodPost + " " + RegistrationPath:          true,
		http.MethodGet + " " + RegistrationStylesheetPath: true,
	}
	if len(r.Routes()) != len(assets)+len(wanted) {
		t.Fatal("registration did not add exactly its three-route batch")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if existing[key] {
			continue
		}
		if !wanted[key] {
			t.Fatal("registration added an unexpected route", key)
		}
		delete(wanted, key)
	}
	if len(wanted) != 0 {
		t.Fatal("registration omitted a route from its three-route batch", wanted)
	}
	for _, asset := range assets {
		response := httptest.NewRecorder()
		r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, asset.path, nil))
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != asset.mime ||
			response.Header().Get("X-Site-Owned-Asset") != asset.body || response.Body.String() != asset.body {
			t.Fatal("registration replaced or altered an existing Site asset handler", asset.path)
		}
	}
	if len(service.requests) != 0 {
		t.Fatal("Site asset requests unexpectedly reached registration business")
	}
}

func TestNativeRegistrationOriginalSiteAssetBatchKeepsHeaderScriptAndIsAtomic(t *testing.T) {
	for _, conflict := range []string{"", RegistrationPath, RegistrationStylesheetPath} {
		t.Run("conflict-"+conflict, func(t *testing.T) {
			r := gin.New()
			assets := []string{StylesheetPath, LoginLogoPath, LoginBackgroundPath, HeaderInteractionScriptPath}
			for _, path := range assets {
				r.GET(path, func(c *gin.Context) { c.Header("X-Original-Site-Handler", "kept"); c.String(200, "kept") })
			}
			if conflict != "" {
				r.GET(conflict, func(*gin.Context) {})
			}
			before := registrationRouteSignatures(r)
			service := &registrationRouteStub{}
			frontend, err := NewRegistrationFrontend(service)
			if err != nil {
				t.Fatal(err)
			}
			err = frontend.RegisterNativeRoutes(r)
			if conflict != "" {
				if err == nil || !reflect.DeepEqual(before, registrationRouteSignatures(r)) {
					t.Fatal("complete Site assets plus page conflict partially added registration routes")
				}
				return
			}
			if err != nil || len(r.Routes()) != len(assets)+3 {
				t.Fatal("registration must preserve the full existing Site assets and add only its own three routes", err)
			}
			for _, path := range assets {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != 200 || w.Header().Get("X-Original-Site-Handler") != "kept" || w.Body.String() != "kept" {
					t.Fatal("registration replaced an existing Site asset handler", path)
				}
			}
			if len(service.requests) != 0 {
				t.Fatal("original Site asset requests reached registration business")
			}
		})
	}
}

func TestNativeRegistrationConstructorAndAtomicRegistration(t *testing.T) {
	var typedNil *registrationRouteStub
	for _, service := range []RegistrationPageService{nil, typedNil} {
		if f, err := NewRegistrationFrontend(service); err == nil || f != nil {
			t.Fatal("missing registration service accepted")
		}
	}
	var nilFrontend *RegistrationFrontend
	for _, f := range []*RegistrationFrontend{nilFrontend, {}, {service: typedNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid frontend mutated the engine")
		}
	}
	f, err := NewRegistrationFrontend(&registrationRouteStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
	for _, collision := range []struct{ method, path string }{
		{http.MethodGet, RegistrationPath}, {http.MethodPost, RegistrationPath},
		{http.MethodGet, RegistrationStylesheetPath}, {http.MethodGet, StylesheetPath},
		{http.MethodGet, LoginLogoPath}, {http.MethodGet, LoginBackgroundPath},
		{http.MethodGet, HeaderInteractionScriptPath},
	} {
		t.Run(collision.method+" "+collision.path, func(t *testing.T) {
			r := gin.New()
			r.Handle(collision.method, collision.path, func(*gin.Context) {})
			before := registrationRouteSignatures(r)
			if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, registrationRouteSignatures(r)) {
				t.Fatal("conflicting batch partially registered")
			}
		})
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	before := registrationRouteSignatures(r)
	if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, registrationRouteSignatures(r)) {
		t.Fatal("second registration modified the original route batch")
	}
}

func TestNativeRegistrationExactRoutesDelegateOriginalRequests(t *testing.T) {
	s := &registrationRouteStub{err: errors.New("QA private service failure")}
	r := registrationRouteEngine(t, s)
	want := map[string]bool{
		http.MethodGet + " " + RegistrationPath:            true,
		http.MethodPost + " " + RegistrationPath:           true,
		http.MethodGet + " " + RegistrationStylesheetPath:  true,
		http.MethodGet + " " + StylesheetPath:              true,
		http.MethodGet + " " + LoginLogoPath:               true,
		http.MethodGet + " " + LoginBackgroundPath:         true,
		http.MethodGet + " " + HeaderInteractionScriptPath: true,
	}
	if len(r.Routes()) != len(want) {
		t.Fatal("unexpected registration route count")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !want[key] {
			t.Fatal("unexpected or repeated registration capability", key)
		}
		delete(want, key)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		const body = "action=goadd&tousername=QA&topassword=private_probe&codecheck=1234"
		request := httptest.NewRequest(method, RegistrationPath+"?siteid=1000&classid=0&action=probe", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Cookie", "qa_context=original")
		before := len(s.requests)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		assertRegistrationRouteUnavailable(t, w)
		if len(s.requests) != before+1 || len(s.contexts) != before+1 {
			t.Fatal("registration request did not delegate exactly once")
		}
		index := len(s.requests) - 1
		remaining, err := io.ReadAll(request.Body)
		if err != nil || s.requests[index] != request || s.contexts[index] != request.Context() ||
			request.URL.RawQuery != "siteid=1000&classid=0&action=probe" || request.Header.Get("Cookie") != "qa_context=original" ||
			string(remaining) != body || request.Form != nil || request.PostForm != nil {
			t.Fatal("adapter parsed, consumed, replaced or altered the real service request")
		}
	}
	if len(s.requests) != 2 {
		t.Fatal("GET and POST did not each delegate exactly once")
	}
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/wapreg.aspx"}, {http.MethodPost, "/wapreg.aspx"},
		{http.MethodPut, RegistrationPath}, {http.MethodDelete, RegistrationPath},
		{http.MethodPost, RegistrationStylesheetPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(request.method, request.path, nil))
		if w.Code != http.StatusNotFound || len(s.requests) != 2 {
			t.Fatal("legacy or unsupported route invoked registration service", request)
		}
	}
}

func TestNativeRegistrationStylesheetMatchesEmbeddedBytes(t *testing.T) {
	s := &registrationRouteStub{}
	r := registrationRouteEngine(t, s)
	expected, err := registrationAssets.ReadFile("assets/registration.css")
	if err != nil || len(expected) == 0 || RegistrationStylesheetVersion == "" {
		t.Fatal("registration stylesheet or its version is missing", err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, RegistrationStylesheetPath+"?v="+RegistrationStylesheetVersion, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-cache" || !bytes.Equal(w.Body.Bytes(), expected) ||
		len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || len(s.requests) != 0 {
		t.Fatal("stylesheet route changed bytes, headers or invoked registration business")
	}
}

func TestNativeRegistrationRedirectZeroViewAndAtomicHeaders(t *testing.T) {
	const target = "/wapindex.html?siteid=1000&classid=0"
	valid := RegistrationResult{Status: http.StatusSeeOther, RedirectURL: target, SetCookies: []string{"qa_first=1; Path=/", "qa_second=2; Path=/; HttpOnly"}}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			s := &registrationRouteStub{result: valid}
			s.result.Status = status
			w := httptest.NewRecorder()
			registrationRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, RegistrationPath, nil))
			if w.Code != status || w.Header().Get("Location") != target || w.Header().Get("Cache-Control") != "no-store" ||
				w.Header().Get("Referrer-Policy") != "same-origin" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) ||
				w.Body.Len() != 0 || len(s.requests) != 1 {
				t.Fatal("valid pure registration redirect failed", method, status)
			}
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*RegistrationResult)
		err    error
	}{
		{"view outcome", func(r *RegistrationResult) { r.View.Outcome = RegistrationCreated }, nil},
		{"view context", func(r *RegistrationResult) { r.View.SiteID = "1000" }, nil},
		{"view mode", func(r *RegistrationResult) { r.View.Mode = "0" }, nil},
		{"view override", func(r *RegistrationResult) { r.View.SMSOverride = true }, nil},
		{"view remark", func(r *RegistrationResult) { r.View.Remark = "private probe" }, nil},
		{"view form", func(r *RegistrationResult) { r.View.Form = &RegistrationManualForm{} }, nil},
		{"view SMS", func(r *RegistrationResult) { r.View.SMS = &RegistrationSMSDisplay{} }, nil},
		{"view receipt", func(r *RegistrationResult) { r.View.Receipt = &RegistrationReceipt{} }, nil},
		{"view empty slice", func(r *RegistrationResult) { r.View.ReturnLinks = []BookListLink{} }, nil},
		{"view custom", func(r *RegistrationResult) { r.View.CustomLayout = &NativePageLayout{} }, nil},
		{"page status", func(r *RegistrationResult) { r.Status = http.StatusOK }, nil},
		{"unsupported status", func(r *RegistrationResult) { r.Status = http.StatusTemporaryRedirect }, nil},
		{"missing target", func(r *RegistrationResult) { r.RedirectURL = "" }, nil},
		{"external target", func(r *RegistrationResult) { r.RedirectURL = "https://example.test/wapindex.html" }, nil},
		{"legacy target", func(r *RegistrationResult) { r.RedirectURL = "/wapreg.aspx" }, nil},
		{"late malformed cookie", func(r *RegistrationResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }, nil},
		{"late CRLF cookie", func(r *RegistrationResult) { r.SetCookies = []string{r.SetCookies[0], "qa_second=2\r\nInjected: true"} }, nil},
		{"service error with result", func(*RegistrationResult) {}, errors.New("private dependency error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				s := &registrationRouteStub{result: valid, err: test.err}
				test.mutate(&s.result)
				w := httptest.NewRecorder()
				registrationRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, RegistrationPath, nil))
				assertRegistrationRouteUnavailable(t, w)
				if len(s.requests) != 1 {
					t.Fatal("registration result validation repeated the real service call")
				}
			}
		})
	}
}

func TestNativeRegistrationOutcomeStatusBinding(t *testing.T) {
	allowed := map[RegistrationOutcome][]int{
		RegistrationForm: {200}, RegistrationCreated: {200}, RegistrationWaiting: {200, 429},
		RegistrationClosed: {200, 403}, RegistrationDenied: {401, 403}, RegistrationPending: {503},
		RegistrationReviewRequired:  {200, 409, 503},
		RegistrationInvitationError: {200, 400, 422}, RegistrationRequiredFields: {200, 400, 422},
		RegistrationEmailError: {200, 400, 422}, RegistrationCaptchaError: {200, 400, 422},
		RegistrationUsernameFormat: {200, 400, 422}, RegistrationUsernameLength: {200, 400, 422},
		RegistrationUsernameExists: {200, 400, 422}, RegistrationNicknameExists: {200, 400, 422},
		RegistrationEmailExists: {200, 400, 422},
		RegistrationOutcome(""): nil, RegistrationOutcome("unknown"): nil,
	}
	for outcome, statuses := range allowed {
		for status := 0; status <= 600; status++ {
			want := false
			for _, permitted := range statuses {
				want = want || status == permitted
			}
			if registrationStatusMatches(outcome, status) != want {
				t.Fatal("registration outcome/status contract changed", outcome, status)
			}
		}
	}
}

func TestNativeRegistrationPageRenderingAndAtomicFailure(t *testing.T) {
	valid := RegistrationResult{Status: http.StatusServiceUnavailable, View: registrationRoutePendingView(), SetCookies: []string{"qa_page=1; Path=/"}}
	for _, page := range []struct {
		outcome RegistrationOutcome
		status  int
	}{
		{RegistrationPending, http.StatusServiceUnavailable},
		{RegistrationReviewRequired, http.StatusOK},
		{RegistrationReviewRequired, http.StatusConflict},
		{RegistrationReviewRequired, http.StatusServiceUnavailable},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			s := &registrationRouteStub{result: valid}
			s.result.Status, s.result.View.Outcome = page.status, page.outcome
			if page.outcome == RegistrationReviewRequired {
				s.result.View.Message = "QA committed prefix requires review; do not retry"
				s.result.View.Remark = "private_review_probe"
				s.result.View.Form = &RegistrationManualForm{Username: "private_review_probe"}
				s.result.View.SMS = &RegistrationSMSDisplay{Message: "private_review_probe"}
				s.result.View.Receipt = &RegistrationReceipt{Username: "private_review_probe"}
				s.result.View.CustomLayout = &NativePageLayout{}
			}
			w := httptest.NewRecorder()
			registrationRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, RegistrationPath, nil))
			if w.Code != page.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
				w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" ||
				!reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) || w.Header().Get("Location") != "" ||
				!strings.Contains(w.Body.String(), s.result.View.Message) || strings.Contains(w.Body.String(), "<form") ||
				strings.Contains(w.Body.String(), "private_review_probe") || len(s.requests) != 1 {
				t.Fatal("safe-only page failed, leaked private data or advertised a registration retry", method, page, w.Code, w.Header(), w.Body.String())
			}
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*RegistrationResult)
		err    error
	}{
		{"unknown outcome", func(r *RegistrationResult) { r.View.Outcome = RegistrationOutcome("unknown") }, nil},
		{"pending wrong status", func(r *RegistrationResult) { r.Status = http.StatusOK }, nil},
		{"created wrong status", func(r *RegistrationResult) { r.View.Outcome = RegistrationCreated }, nil},
		{"missing site context", func(r *RegistrationResult) { r.View.SiteID = "" }, nil},
		{"missing safe message", func(r *RegistrationResult) { r.View.Message = "" }, nil},
		{"late malformed cookie", func(r *RegistrationResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }, nil},
		{"late CRLF cookie", func(r *RegistrationResult) { r.SetCookies = []string{r.SetCookies[0], "qa_late=2\r\nInjected: true"} }, nil},
		{"service error with page", func(*RegistrationResult) {}, errors.New("private dependency error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				s := &registrationRouteStub{result: valid, err: test.err}
				test.mutate(&s.result)
				w := httptest.NewRecorder()
				registrationRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, RegistrationPath, nil))
				assertRegistrationRouteUnavailable(t, w)
				if len(s.requests) != 1 {
					t.Fatal("registration page validation repeated the real service call")
				}
			}
		})
	}
}
