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

// This double tests delegation and rendering, never mail or password writes.
type passwordRecoveryRouteStub struct {
	result   PasswordRecoveryResult
	err      error
	requests []*http.Request
	contexts []context.Context
}

func (s *passwordRecoveryRouteStub) LoadPasswordRecoveryPage(ctx context.Context, request *http.Request) (PasswordRecoveryResult, error) {
	s.requests = append(s.requests, request)
	s.contexts = append(s.contexts, ctx)
	return s.result, s.err
}

func passwordRecoveryRouteEngine(t *testing.T, service PasswordRecoveryPageService) *gin.Engine {
	t.Helper()
	f, err := NewPasswordRecoveryFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func passwordRecoveryRouteSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func passwordRecoveryRouteRequests() []struct{ method, path string } {
	return []struct{ method, path string }{
		{http.MethodGet, PasswordRecoveryPath}, {http.MethodPost, PasswordRecoveryPath},
		{http.MethodGet, PasswordRecoveryGeneralPath}, {http.MethodPost, PasswordRecoveryGeneralPath},
	}
}

func passwordRecoveryRoutePendingView() PasswordRecoveryView {
	return PasswordRecoveryView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "QA", Lang: "0"},
		Variant:     PasswordRecoveryMain,
		Outcome:     PasswordRecoveryPending,
		Message:     "QA real recovery dependencies pending",
		ReturnLinks: []BookListLink{{Key: "home", Label: "QA return", URL: "/wapindex.html?siteid=1000&classid=0"}},
	}
}

func assertPasswordRecoveryRouteUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 ||
		w.Header().Get("Location") != "" || w.Header().Get("Cache-Control") != "no-store" ||
		w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("rejected recovery result committed headers or private output", w.Code, w.Header(), w.Body.String())
	}
}

func TestNativePasswordRecoveryConstructorAndAtomicFiveRouteBatch(t *testing.T) {
	var typedNil *passwordRecoveryRouteStub
	for _, service := range []PasswordRecoveryPageService{nil, typedNil} {
		if f, err := NewPasswordRecoveryFrontend(service); err == nil || f != nil {
			t.Fatal("missing recovery service accepted")
		}
	}
	var nilFrontend *PasswordRecoveryFrontend
	for _, f := range []*PasswordRecoveryFrontend{nilFrontend, {}, {service: typedNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid recovery frontend mutated the engine")
		}
	}
	f, err := NewPasswordRecoveryFrontend(&passwordRecoveryRouteStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil recovery engine accepted")
	}
	collisions := append(passwordRecoveryRouteRequests(), struct{ method, path string }{http.MethodGet, PasswordRecoveryStylesheetPath})
	for _, collision := range collisions {
		t.Run(collision.method+" "+collision.path, func(t *testing.T) {
			r := gin.New()
			r.Handle(collision.method, collision.path, func(*gin.Context) {})
			before := passwordRecoveryRouteSignatures(r)
			if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, passwordRecoveryRouteSignatures(r)) {
				t.Fatal("conflicting recovery batch left partial routes")
			}
		})
	}
	r := gin.New()
	for _, path := range []string{StylesheetPath, LoginLogoPath, LoginBackgroundPath} {
		r.GET(path, func(*gin.Context) {})
	}
	before := passwordRecoveryRouteSignatures(r)
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != len(before)+5 {
		t.Fatal("recovery duplicated or replaced the Site-owned common asset routes", err)
	}
	for _, original := range before {
		found := false
		for _, signature := range passwordRecoveryRouteSignatures(r) {
			found = found || signature == original
		}
		if !found {
			t.Fatal("Site-owned route was replaced")
		}
	}
	before = passwordRecoveryRouteSignatures(r)
	if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, passwordRecoveryRouteSignatures(r)) {
		t.Fatal("second registration changed the existing batch")
	}
}

func TestNativePasswordRecoveryExactRoutesDelegateOriginalRequests(t *testing.T) {
	s := &passwordRecoveryRouteStub{err: errors.New("QA private dependency error")}
	r := passwordRecoveryRouteEngine(t, s)
	want := map[string]bool{
		http.MethodGet + " " + PasswordRecoveryPath:           true,
		http.MethodPost + " " + PasswordRecoveryPath:          true,
		http.MethodGet + " " + PasswordRecoveryGeneralPath:    true,
		http.MethodPost + " " + PasswordRecoveryGeneralPath:   true,
		http.MethodGet + " " + PasswordRecoveryStylesheetPath: true,
	}
	if len(r.Routes()) != len(want) {
		t.Fatal("recovery registered capabilities outside its five-route batch")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !want[key] {
			t.Fatal("unexpected or repeated recovery route", key)
		}
		delete(want, key)
	}
	for _, route := range passwordRecoveryRouteRequests() {
		const body = "action=gomod&totype=0&toname=1000&toemail=qa%40example.test&csrf=private_probe"
		request := httptest.NewRequest(route.method, route.path+"?siteid=1000&classid=0&action=probe", strings.NewReader(body))
		request.Host = "alternate.test:8080"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Cookie", "qa_context=original")
		before := len(s.requests)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		assertPasswordRecoveryRouteUnavailable(t, w)
		if len(s.requests) != before+1 || len(s.contexts) != before+1 {
			t.Fatal("recovery adapter did not call the real service exactly once")
		}
		remaining, err := io.ReadAll(request.Body)
		if err != nil || s.requests[before] != request || s.contexts[before] != request.Context() ||
			request.Host != "alternate.test:8080" || request.URL.RawQuery != "siteid=1000&classid=0&action=probe" ||
			request.Header.Get("Cookie") != "qa_context=original" || string(remaining) != body || request.Form != nil || request.PostForm != nil {
			t.Fatal("adapter selected Host policy, parsed fields or changed the actual request")
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/wapgetpw.aspx"}, {http.MethodPost, "/wapgetpw.aspx"},
		{http.MethodGet, "/wapgetp.aspx"}, {http.MethodPost, "/wapgetp.aspx"},
		{http.MethodGet, "/id.html"}, {http.MethodPost, "/id.html"},
		{http.MethodPut, PasswordRecoveryPath}, {http.MethodDelete, PasswordRecoveryGeneralPath},
		{http.MethodPost, PasswordRecoveryStylesheetPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
		if w.Code != http.StatusNotFound || len(s.requests) != 4 {
			t.Fatal("legacy, unimplemented ID lookup or unsupported route reached recovery business", route)
		}
	}
}

func TestNativePasswordRecoveryStylesheetMatchesEmbeddedBytes(t *testing.T) {
	s := &passwordRecoveryRouteStub{}
	r := passwordRecoveryRouteEngine(t, s)
	expected, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil || len(expected) == 0 || PasswordRecoveryStylesheetVersion == "" {
		t.Fatal("recovery stylesheet or version missing", err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, PasswordRecoveryStylesheetPath+"?v="+PasswordRecoveryStylesheetVersion, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-cache" || !bytes.Equal(w.Body.Bytes(), expected) ||
		len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || len(s.requests) != 0 {
		t.Fatal("recovery stylesheet changed bytes, emitted identity or invoked business")
	}
}

func TestNativePasswordRecoveryRedirectZeroViewAndAtomicHeaders(t *testing.T) {
	const target = "/wapgetp.html?siteid=1000&classid=0"
	valid := PasswordRecoveryResult{Status: http.StatusSeeOther, RedirectURL: target, SetCookies: []string{"qa_first=1; Path=/", "qa_second=2; Path=/; HttpOnly"}}
	for _, route := range passwordRecoveryRouteRequests() {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			s := &passwordRecoveryRouteStub{result: valid}
			s.result.Status = status
			w := httptest.NewRecorder()
			passwordRecoveryRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
			if w.Code != status || w.Header().Get("Location") != target || w.Header().Get("Cache-Control") != "no-store" ||
				w.Header().Get("Referrer-Policy") != "same-origin" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) ||
				w.Body.Len() != 0 || len(s.requests) != 1 {
				t.Fatal("valid pure recovery redirect failed", route, status)
			}
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*PasswordRecoveryResult)
		err    error
	}{
		{"view outcome", func(r *PasswordRecoveryResult) { r.View.Outcome = PasswordRecoveryResetConfirmed }, nil},
		{"view context", func(r *PasswordRecoveryResult) { r.View.SiteID = "1000" }, nil},
		{"view variant", func(r *PasswordRecoveryResult) { r.View.Variant = PasswordRecoveryMain }, nil},
		{"view message", func(r *PasswordRecoveryResult) { r.View.Message = "private probe" }, nil},
		{"view form", func(r *PasswordRecoveryResult) { r.View.Form = &PasswordRecoveryManualForm{} }, nil},
		{"view receipt", func(r *PasswordRecoveryResult) { r.View.Receipt = &PasswordRecoveryReceipt{} }, nil},
		{"view registration", func(r *PasswordRecoveryResult) { r.View.Registration = &BookListLink{} }, nil},
		{"view FindID", func(r *PasswordRecoveryResult) { r.View.FindID = &BookListLink{} }, nil},
		{"view empty slice", func(r *PasswordRecoveryResult) { r.View.ReturnLinks = []BookListLink{} }, nil},
		{"view custom", func(r *PasswordRecoveryResult) { r.View.CustomLayout = &NativePageLayout{} }, nil},
		{"page status", func(r *PasswordRecoveryResult) { r.Status = http.StatusOK }, nil},
		{"unsupported redirect status", func(r *PasswordRecoveryResult) { r.Status = http.StatusTemporaryRedirect }, nil},
		{"missing target", func(r *PasswordRecoveryResult) { r.RedirectURL = "" }, nil},
		{"external target", func(r *PasswordRecoveryResult) { r.RedirectURL = "https://example.test/wapgetp.html" }, nil},
		{"legacy target", func(r *PasswordRecoveryResult) { r.RedirectURL = "/wapgetp.aspx" }, nil},
		{"late malformed cookie", func(r *PasswordRecoveryResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }, nil},
		{"late CRLF cookie", func(r *PasswordRecoveryResult) {
			r.SetCookies = []string{r.SetCookies[0], "qa_second=2\r\nInjected: true"}
		}, nil},
		{"service error with redirect", func(*PasswordRecoveryResult) {}, errors.New("private dependency error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, route := range passwordRecoveryRouteRequests() {
				s := &passwordRecoveryRouteStub{result: valid, err: test.err}
				test.mutate(&s.result)
				w := httptest.NewRecorder()
				passwordRecoveryRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
				assertPasswordRecoveryRouteUnavailable(t, w)
				if len(s.requests) != 1 {
					t.Fatal("recovery redirect validation repeated the service call")
				}
			}
		})
	}
}

func TestNativePasswordRecoveryOutcomeStatusBinding(t *testing.T) {
	allowed := map[PasswordRecoveryOutcome][]int{
		PasswordRecoveryForm: {200}, PasswordRecoveryMailAttempted: {200}, PasswordRecoveryResetConfirmed: {200},
		PasswordRecoveryRequired: {200, 400, 422}, PasswordRecoveryNotFound: {200, 400, 422},
		PasswordRecoveryExpired: {200, 400, 410}, PasswordRecoveryDenied: {401, 403}, PasswordRecoveryPending: {503},
		PasswordRecoveryReviewRequired: {200, 409, 503},
		PasswordRecoveryOutcome(""):    nil, PasswordRecoveryOutcome("unknown"): nil,
	}
	for outcome, permitted := range allowed {
		for status := 0; status <= 600; status++ {
			want := false
			for _, value := range permitted {
				want = want || status == value
			}
			if passwordRecoveryStatusMatches(outcome, status) != want {
				t.Fatal("recovery outcome/status contract changed", outcome, status)
			}
		}
	}
}

func TestNativePasswordRecoverySafePageAndAtomicFailure(t *testing.T) {
	valid := PasswordRecoveryResult{Status: http.StatusServiceUnavailable, View: passwordRecoveryRoutePendingView(), SetCookies: []string{"qa_page=1; Path=/"}}
	for _, page := range []struct {
		outcome PasswordRecoveryOutcome
		status  int
	}{
		{PasswordRecoveryPending, http.StatusServiceUnavailable},
		{PasswordRecoveryReviewRequired, http.StatusOK},
		{PasswordRecoveryReviewRequired, http.StatusConflict},
		{PasswordRecoveryReviewRequired, http.StatusServiceUnavailable},
	} {
		for _, route := range passwordRecoveryRouteRequests() {
			s := &passwordRecoveryRouteStub{result: valid}
			s.result.Status, s.result.View.Outcome = page.status, page.outcome
			if page.outcome == PasswordRecoveryReviewRequired {
				s.result.View.Message = "QA recovery attempt requires review; do not retry"
				s.result.View.Form = &PasswordRecoveryManualForm{Identity: "private_review_probe"}
				s.result.View.Receipt = &PasswordRecoveryReceipt{Status: "private_review_probe"}
				s.result.View.Registration = &BookListLink{Label: "private_review_probe", URL: "/private.aspx"}
				s.result.View.FindID = &BookListLink{Label: "private_review_probe", URL: "/private.aspx"}
				s.result.View.CustomLayout = &NativePageLayout{}
			}
			w := httptest.NewRecorder()
			passwordRecoveryRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
			if w.Code != page.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
				w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" ||
				!reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) || w.Header().Get("Location") != "" ||
				!strings.Contains(w.Body.String(), s.result.View.Message) || strings.Contains(w.Body.String(), "<form") ||
				strings.Contains(w.Body.String(), "private_review_probe") || len(s.requests) != 1 {
				t.Fatal("safe recovery page leaked private data or offered a retry form", route, page, w.Code, w.Header(), w.Body.String())
			}
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*PasswordRecoveryResult)
		err    error
	}{
		{"unknown outcome", func(r *PasswordRecoveryResult) { r.View.Outcome = PasswordRecoveryOutcome("unknown") }, nil},
		{"pending wrong status", func(r *PasswordRecoveryResult) { r.Status = http.StatusOK }, nil},
		{"reset wrong status", func(r *PasswordRecoveryResult) { r.View.Outcome = PasswordRecoveryResetConfirmed }, nil},
		{"missing site context", func(r *PasswordRecoveryResult) { r.View.SiteID = "" }, nil},
		{"missing safe message", func(r *PasswordRecoveryResult) { r.View.Message = "" }, nil},
		{"late malformed cookie", func(r *PasswordRecoveryResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }, nil},
		{"late CRLF cookie", func(r *PasswordRecoveryResult) {
			r.SetCookies = []string{r.SetCookies[0], "qa_late=2\r\nInjected: true"}
		}, nil},
		{"review recovery retry", func(r *PasswordRecoveryResult) {
			r.View.Outcome = PasswordRecoveryReviewRequired
			r.View.ReturnLinks = []BookListLink{{Key: "return", Label: "Retry", URL: PasswordRecoveryPath + "?siteid=1000"}}
		}, nil},
		{"service error with page", func(*PasswordRecoveryResult) {}, errors.New("private dependency error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, route := range passwordRecoveryRouteRequests() {
				s := &passwordRecoveryRouteStub{result: valid, err: test.err}
				test.mutate(&s.result)
				w := httptest.NewRecorder()
				passwordRecoveryRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
				assertPasswordRecoveryRouteUnavailable(t, w)
				if len(s.requests) != 1 {
					t.Fatal("recovery page validation repeated the service call")
				}
			}
		})
	}
}
