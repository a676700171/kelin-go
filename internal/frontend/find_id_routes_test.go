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

// This double checks adapter boundaries, never real mailbox or account lookup.
type findIDRouteStub struct {
	result   FindIDResult
	err      error
	requests []*http.Request
	contexts []context.Context
}

func (s *findIDRouteStub) LoadFindIDPage(ctx context.Context, request *http.Request) (FindIDResult, error) {
	s.requests = append(s.requests, request)
	s.contexts = append(s.contexts, ctx)
	return s.result, s.err
}

func findIDRouteEngine(t *testing.T, service FindIDPageService) *gin.Engine {
	t.Helper()
	f, err := NewFindIDFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func findIDRouteSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func findIDRouteView() FindIDView {
	return FindIDView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "QA", Lang: "0"},
		Outcome:     FindIDPending,
		Message:     "QA native lookup dependencies pending",
		ReturnLinks: []BookListLink{
			{Key: "login", Label: "QA login", URL: "/waplogin.html?siteid=1000"},
			{Key: "home", Label: "QA home", URL: "/wapindex.html?siteid=1000"},
			{Key: "recovery", Label: "QA recovery", URL: "/wapgetpw.html?siteid=1000"},
		},
	}
}

func assertFindIDRouteUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != "FUNCTION_UNAVAILABLE\n" ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != "" ||
		len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("rejected ID lookup committed identity headers or private output", w.Code, w.Header(), w.Body.String())
	}
}

func TestNativeFindIDConstructorAndAtomicThreeRouteBatch(t *testing.T) {
	var typedNil *findIDRouteStub
	for _, service := range []FindIDPageService{nil, typedNil} {
		if f, err := NewFindIDFrontend(service); err == nil || f != nil {
			t.Fatal("missing ID lookup service accepted")
		}
	}
	var nilFrontend *FindIDFrontend
	for _, f := range []*FindIDFrontend{nilFrontend, {}, {service: typedNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid ID lookup frontend mutated engine")
		}
	}
	f, err := NewFindIDFrontend(&findIDRouteStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil ID lookup engine accepted")
	}
	for _, collision := range []struct{ method, path string }{
		{http.MethodGet, FindIDPath}, {http.MethodPost, FindIDPath}, {http.MethodGet, FindIDStylesheetPath},
	} {
		r := gin.New()
		r.Handle(collision.method, collision.path, func(*gin.Context) {})
		before := findIDRouteSignatures(r)
		if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, findIDRouteSignatures(r)) {
			t.Fatal("ID lookup conflict left a partial three-route batch", collision)
		}
	}
	r := gin.New()
	for _, path := range []string{StylesheetPath, LoginLogoPath, LoginBackgroundPath} {
		r.GET(path, func(*gin.Context) {})
	}
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 6 {
		t.Fatal("ID lookup duplicated Site-owned common assets", err)
	}
	before := findIDRouteSignatures(r)
	if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, findIDRouteSignatures(r)) {
		t.Fatal("second ID lookup registration changed existing routes")
	}
}

func TestNativeFindIDExactRoutesDelegateOriginalRequests(t *testing.T) {
	s := &findIDRouteStub{err: errors.New("QA private lookup dependency error")}
	r := findIDRouteEngine(t, s)
	want := map[string]bool{
		http.MethodGet + " " + FindIDPath: true, http.MethodPost + " " + FindIDPath: true,
		http.MethodGet + " " + FindIDStylesheetPath: true,
	}
	if len(r.Routes()) != len(want) {
		t.Fatal("ID lookup registered outside its three-route batch")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !want[key] {
			t.Fatal("unexpected ID lookup route", key)
		}
		delete(want, key)
	}
	for index, method := range []string{http.MethodGet, http.MethodPost} {
		const body = "siteid=1000&sid=QA_context&action=query&txtEmail=qa%40example.test&btnQuery=1&csrf=QA_binding"
		request := httptest.NewRequest(method, FindIDPath+"?siteid=1000&action=probe", strings.NewReader(body))
		request.Host = "alternate.test:8080"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Cookie", "qa_context=original")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		assertFindIDRouteUnavailable(t, w)
		remaining, err := io.ReadAll(request.Body)
		if len(s.requests) != index+1 || len(s.contexts) != index+1 || err != nil ||
			s.requests[index] != request || s.contexts[index] != request.Context() || string(remaining) != body ||
			request.Form != nil || request.PostForm != nil || request.Host != "alternate.test:8080" ||
			request.URL.RawQuery != "siteid=1000&action=probe" || request.Header.Get("Cookie") != "qa_context=original" {
			t.Fatal("ID lookup adapter parsed, changed or repeated the original request")
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/id.aspx"}, {http.MethodPost, "/id.aspx"},
		{http.MethodGet, "/wapgetpw.html"}, {http.MethodPost, "/wapgetpw.html"},
		{http.MethodPut, FindIDPath}, {http.MethodPost, FindIDStylesheetPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
		if w.Code != http.StatusNotFound || len(s.requests) != 2 {
			t.Fatal("legacy, recovery or unsupported route reached ID lookup", route)
		}
	}
}

func TestNativeFindIDStylesheetMatchesEmbeddedBytes(t *testing.T) {
	s := &findIDRouteStub{}
	expected, err := findIDAssets.ReadFile("assets/find-id.css")
	if err != nil || len(expected) == 0 || FindIDStylesheetVersion == "" {
		t.Fatal("ID lookup stylesheet or version missing", err)
	}
	w := httptest.NewRecorder()
	findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, FindIDStylesheetPath+"?v="+FindIDStylesheetVersion, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-cache" || !bytes.Equal(w.Body.Bytes(), expected) ||
		len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || len(s.requests) != 0 {
		t.Fatal("ID lookup stylesheet changed bytes, identity or invoked business")
	}
}

func TestNativeFindIDRedirectZeroViewAndAtomicHeaders(t *testing.T) {
	const target = "/waplogin.html?siteid=1000"
	valid := FindIDResult{Status: http.StatusSeeOther, RedirectURL: target, SetCookies: []string{"qa_first=1; Path=/", "qa_second=2; Path=/; HttpOnly"}}
	for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
		s := &findIDRouteStub{result: valid}
		s.result.Status = status
		w := httptest.NewRecorder()
		findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, FindIDPath, nil))
		if w.Code != status || w.Header().Get("Location") != target || w.Body.Len() != 0 ||
			w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" ||
			!reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) || len(s.requests) != 1 {
			t.Fatal("valid pure ID lookup redirect failed")
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*FindIDResult)
	}{
		{"nonzero context", func(r *FindIDResult) { r.View.SiteID = "1000" }},
		{"nonzero form", func(r *FindIDResult) { r.View.Form = &FindIDManualForm{} }},
		{"nonzero receipt", func(r *FindIDResult) { r.View.Receipt = &FindIDQueryReceipt{} }},
		{"empty nonnil links", func(r *FindIDResult) { r.View.ReturnLinks = []BookListLink{} }},
		{"unsupported status", func(r *FindIDResult) { r.Status = http.StatusTemporaryRedirect }},
		{"missing target", func(r *FindIDResult) { r.RedirectURL = "" }},
		{"external target", func(r *FindIDResult) { r.RedirectURL = "https://example.test/id.html" }},
		{"legacy target", func(r *FindIDResult) { r.RedirectURL = "/id.aspx" }},
		{"late malformed cookie", func(r *FindIDResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }},
		{"late CRLF cookie", func(r *FindIDResult) { r.SetCookies = []string{r.SetCookies[0], "qa_late=2\r\nInjected: true"} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &findIDRouteStub{result: valid}
			test.mutate(&s.result)
			w := httptest.NewRecorder()
			findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, FindIDPath, nil))
			assertFindIDRouteUnavailable(t, w)
			if len(s.requests) != 1 {
				t.Fatal("ID lookup redirect validation repeated the service")
			}
		})
	}
}

func TestNativeFindIDOutcomeStatusBinding(t *testing.T) {
	allowed := map[FindIDOutcome][]int{
		FindIDForm: {200}, FindIDRequired: {200, 400, 422}, FindIDNotFound: {200, 400, 422},
		FindIDQueryConfirmed: {200}, FindIDDenied: {401, 403}, FindIDPending: {503},
		FindIDReviewRequired: {200, 409, 503}, FindIDOutcome(""): nil, FindIDOutcome("unknown"): nil,
	}
	statuses := []int{-1, 0, 199, 200, 201, 204, 205, 302, 303, 307, 400, 401, 403, 409, 422, 503, 599, 600}
	for outcome, permitted := range allowed {
		for _, status := range statuses {
			want := false
			for _, value := range permitted {
				want = want || status == value
			}
			if findIDStatusMatches(outcome, status) != want {
				t.Fatal("ID lookup typed outcome/status contract changed", outcome, status)
			}
		}
	}
}

func TestNativeFindIDConfirmedReceiptAndAtomicPageFailure(t *testing.T) {
	for _, page := range []struct {
		outcome FindIDOutcome
		status  int
	}{{FindIDPending, http.StatusServiceUnavailable}, {FindIDReviewRequired, http.StatusConflict}} {
		s := &findIDRouteStub{result: FindIDResult{Status: page.status, View: findIDRouteView()}}
		s.result.View.Outcome = page.outcome
		w := httptest.NewRecorder()
		findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, FindIDPath, nil))
		if w.Code != page.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
			w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != "" ||
			!strings.Contains(w.Body.String(), s.result.View.Message) || strings.Contains(w.Body.String(), "<form") ||
			len(w.Header().Values("Set-Cookie")) != 0 || len(s.requests) != 1 {
			t.Fatal("safe ID lookup state rendered a retry form or lost safe output")
		}
	}
	view := findIDRouteView()
	view.Outcome, view.Message = FindIDQueryConfirmed, "QA confirmed public result"
	view.Receipt = &FindIDQueryReceipt{ResultText: "QA_ID<&>", QueryConfirmed: true}
	valid := FindIDResult{Status: http.StatusOK, View: view, SetCookies: []string{"qa_page=1; Path=/"}}
	s := &findIDRouteStub{result: valid}
	w := httptest.NewRecorder()
	findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, FindIDPath, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" ||
		!reflect.DeepEqual(w.Header().Values("Set-Cookie"), valid.SetCookies) || w.Header().Get("Location") != "" ||
		strings.Count(w.Body.String(), "QA_ID&lt;&amp;&gt;") != 1 || strings.Contains(w.Body.String(), "QA_ID<&>") || len(s.requests) != 1 {
		t.Fatal("confirmed ID result was duplicated, unsafe or not atomic", w.Code, w.Header(), w.Body.String())
	}
	for _, test := range []struct {
		name   string
		mutate func(*FindIDResult)
		err    error
	}{
		{"missing receipt", func(r *FindIDResult) { r.View.Receipt = nil }, nil},
		{"unconfirmed receipt", func(r *FindIDResult) {
			r.View.Receipt = &FindIDQueryReceipt{ResultText: "QA private unconfirmed result"}
		}, nil},
		{"empty confirmed result", func(r *FindIDResult) {
			r.View.Receipt = &FindIDQueryReceipt{QueryConfirmed: true}
		}, nil},
		{"wrong success status", func(r *FindIDResult) { r.Status = http.StatusUnprocessableEntity }, nil},
		{"unknown outcome", func(r *FindIDResult) { r.View.Outcome = FindIDOutcome("unknown") }, nil},
		{"missing site", func(r *FindIDResult) { r.View.SiteID = "" }, nil},
		{"late malformed cookie", func(r *FindIDResult) { r.SetCookies = []string{r.SetCookies[0], "not-a-cookie"} }, nil},
		{"service error with success", func(*FindIDResult) {}, errors.New("QA private dependency error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &findIDRouteStub{result: valid, err: test.err}
			test.mutate(&s.result)
			w := httptest.NewRecorder()
			findIDRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, FindIDPath, nil))
			assertFindIDRouteUnavailable(t, w)
			if len(s.requests) != 1 {
				t.Fatal("ID lookup page validation repeated the service")
			}
		})
	}
}
