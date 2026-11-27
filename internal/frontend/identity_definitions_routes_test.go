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

// These doubles prove adapter delegation only, not identity storage/uploads.
type identityDefinitionsRouteReadStub struct {
	result       IdentityDefinitionsResult
	err          error
	reads        []*http.Request
	readContexts []context.Context
}

func (s *identityDefinitionsRouteReadStub) LoadIdentityDefinitionsPage(ctx context.Context, request *http.Request) (IdentityDefinitionsResult, error) {
	s.reads = append(s.reads, request)
	s.readContexts = append(s.readContexts, ctx)
	return s.result, s.err
}

type identityDefinitionsRouteSubmitStub struct {
	identityDefinitionsRouteReadStub
	submits        []*http.Request
	submitContexts []context.Context
}

func (s *identityDefinitionsRouteSubmitStub) SubmitIdentityDefinitionsPage(ctx context.Context, request *http.Request) (IdentityDefinitionsResult, error) {
	s.submits = append(s.submits, request)
	s.submitContexts = append(s.submitContexts, ctx)
	return s.result, s.err
}

func identityDefinitionsRouteEngine(t *testing.T, service IdentityDefinitionsPageService) *gin.Engine {
	t.Helper()
	f, err := NewIdentityDefinitionsFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func identityDefinitionsRouteUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 || w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("invalid identity definition result leaked private HTML or headers", w.Code, w.Header(), w.Body.String())
	}
}

func identityDefinitionsRouteSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func TestNativeIdentityDefinitionsRegistersFourGETAndThreePOSTRoutesWithoutLegacyAliases(t *testing.T) {
	s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{err: errors.New("actual private service failure")}}
	r := identityDefinitionsRouteEngine(t, s)
	want := map[string]bool{
		"GET " + IdentityDefinitionsPath: true, "GET " + IdentityDefinitionsModifyPath: true,
		"GET " + IdentityDefinitionsDeletePath: true, "GET " + IdentityDefinitionsColorPath: true,
		"POST " + IdentityDefinitionsPath: true, "POST " + IdentityDefinitionsModifyPath: true,
		"POST " + IdentityDefinitionsDeletePath: true, "GET " + IdentityDefinitionsCSSPath: true,
		"GET " + StylesheetPath: true, "GET " + HeaderInteractionScriptPath: true,
		"GET " + LoginLogoPath: true, "GET " + LoginBackgroundPath: true,
	}
	if len(r.Routes()) != len(want) {
		t.Fatal("unexpected identity definition registered capability count")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !want[key] {
			t.Fatal("unexpected native identity capability", key)
		}
		delete(want, key)
	}
	for _, unsupported := range []struct{ method, path string }{
		{http.MethodGet, "/bbs/smalltypelist.aspx"}, {http.MethodGet, "/bbs/smalltypelist_mod.aspx"},
		{http.MethodGet, "/bbs/smalltypelist_del.aspx"}, {http.MethodGet, "/bbs/smalltypelist_color.aspx"},
		{http.MethodPost, IdentityDefinitionsColorPath}, {http.MethodPut, IdentityDefinitionsPath},
		{http.MethodPost, IdentityDefinitionsCSSPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(unsupported.method, unsupported.path, nil))
		if w.Code != http.StatusNotFound || len(s.reads)+len(s.submits) != 0 {
			t.Fatal("legacy/unsupported request reached business", unsupported)
		}
	}
}

func TestNativeIdentityDefinitionsDelegatesExactRequestsIncludingAllMultipartBytes(t *testing.T) {
	s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{err: errors.New("actual private service failure")}}
	r := identityDefinitionsRouteEngine(t, s)
	type requestContextKey struct{}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{IdentityDefinitionsPath, IdentityDefinitionsModifyPath, IdentityDefinitionsDeletePath, IdentityDefinitionsColorPath} {
			if method == http.MethodPost && path == IdentityDefinitionsColorPath {
				continue
			}
			const rawQuery = "siteid=1000&classid=0&id=nonnumeric&page=2&favtypeid=4&action=del"
			const body = "--actual-boundary\r\nContent-Disposition: form-data; name=\"subjectname\"\r\n\r\n  actual input  \r\n--actual-boundary\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"actual.png\"\r\nContent-Type: image/png\r\n\r\nactual-first-file-bytes\r\n--actual-boundary\r\nContent-Disposition: form-data; name=\"another_file\"; filename=\"second.gif\"\r\nContent-Type: image/gif\r\n\r\nactual-second-file-bytes\r\n--actual-boundary--\r\n"
			request := httptest.NewRequest(method, path+"?"+rawQuery, strings.NewReader(body))
			request = request.WithContext(context.WithValue(request.Context(), requestContextKey{}, "actual native context"))
			request.Header.Set("Content-Type", "multipart/form-data; boundary=actual-boundary")
			request.Header.Set("Cookie", "actual_auth=original")
			originalBody := request.Body
			beforeRead, beforeSubmit := len(s.reads), len(s.submits)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, request)
			identityDefinitionsRouteUnavailable(t, w)
			var delegated *http.Request
			var delegatedContext context.Context
			if method == http.MethodGet {
				if len(s.reads) != beforeRead+1 || len(s.submits) != beforeSubmit {
					t.Fatal("GET called the wrong native service")
				}
				delegated, delegatedContext = s.reads[len(s.reads)-1], s.readContexts[len(s.readContexts)-1]
			} else {
				if len(s.submits) != beforeSubmit+1 || len(s.reads) != beforeRead {
					t.Fatal("POST called the wrong native service")
				}
				delegated, delegatedContext = s.submits[len(s.submits)-1], s.submitContexts[len(s.submitContexts)-1]
			}
			remaining, err := io.ReadAll(request.Body)
			if err != nil || delegated != request || delegatedContext != request.Context() || request.Body != originalBody || string(remaining) != body ||
				request.URL.RawQuery != rawQuery || request.Header.Get("Cookie") != "actual_auth=original" || request.Form != nil || request.PostForm != nil || request.MultipartForm != nil {
				t.Fatal("frontend consumed/filtered/replaced scalar or actual multipart input")
			}
		}
	}
}

func TestNativeIdentityDefinitionsReadOnlyProviderCannotShowWorkingMutationForms(t *testing.T) {
	s := &identityDefinitionsRouteReadStub{}
	r := identityDefinitionsRouteEngine(t, s)
	if len(r.Routes()) != 9 {
		t.Fatal("read-only provider registered submit routes")
	}
	for _, page := range []IdentityDefinitionsPage{IdentityDefinitionsListPage, IdentityDefinitionsModifyPage, IdentityDefinitionsDeletePage} {
		s.result = IdentityDefinitionsResult{Status: http.StatusOK, View: identityDefinitionsTestView(page)}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, identityDefinitionsPathForPage(page), nil))
		identityDefinitionsRouteUnavailable(t, w)
		before := len(s.reads)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, identityDefinitionsPathForPage(page), nil))
		if w.Code != http.StatusNotFound || len(s.reads) != before {
			t.Fatal("read-only provider exposed a POST mutation")
		}
	}
	s.result = IdentityDefinitionsResult{Status: http.StatusOK, View: identityDefinitionsTestView(IdentityDefinitionsColorPage)}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, IdentityDefinitionsColorPath, nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "000000") {
		t.Fatal("real read-only color projection was lost")
	}
	view := identityDefinitionsTestView(IdentityDefinitionsListPage)
	view.Outcome, view.Message = IdentityDefinitionsPending, "Actual write provider is pending"
	s.result = IdentityDefinitionsResult{Status: http.StatusServiceUnavailable, View: view}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, IdentityDefinitionsPath, nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), view.Message) || strings.Contains(w.Body.String(), "data-identity-form") {
		t.Fatal("honest pending projection became a fake form")
	}
}

func TestNativeIdentityDefinitionsConstructorAndSiteCompositionAreAtomic(t *testing.T) {
	var readNil *identityDefinitionsRouteReadStub
	var submitNil *identityDefinitionsRouteSubmitStub
	for _, service := range []IdentityDefinitionsPageService{nil, readNil, submitNil} {
		if f, err := NewIdentityDefinitionsFrontend(service); err == nil || f != nil {
			t.Fatal("missing identity definition service accepted")
		}
	}
	var nilFrontend *IdentityDefinitionsFrontend
	for _, f := range []*IdentityDefinitionsFrontend{nilFrontend, {}, {service: readNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid frontend changed engine")
		}
	}
	f, err := NewIdentityDefinitionsFrontend(&identityDefinitionsRouteSubmitStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
	assets := []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath}
	for count := 0; count <= len(assets); count++ {
		r := gin.New()
		for _, path := range assets[:count] {
			r.GET(path, func(c *gin.Context) { c.Header("X-Site-Owned", "kept"); c.String(http.StatusOK, "actual-site-asset") })
		}
		before := identityDefinitionsRouteSignatures(r)
		err := f.RegisterNativeRoutes(r)
		if count > 0 && count < len(assets) {
			if err == nil || !reflect.DeepEqual(before, identityDefinitionsRouteSignatures(r)) {
				t.Fatal("partial shared assets partially registered identity definitions", count)
			}
			continue
		}
		if err != nil || len(r.Routes()) != 12 {
			t.Fatal("complete original Site composition failed", err)
		}
		if count == len(assets) {
			for _, path := range assets {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusOK || w.Header().Get("X-Site-Owned") != "kept" || w.Body.String() != "actual-site-asset" {
					t.Fatal("identity definition registrar replaced Site asset", path)
				}
			}
		}
		before = identityDefinitionsRouteSignatures(r)
		if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, identityDefinitionsRouteSignatures(r)) {
			t.Fatal("repeat registration mutated original batch")
		}
	}
	for _, collision := range []struct{ method, path string }{
		{http.MethodGet, IdentityDefinitionsPath}, {http.MethodGet, IdentityDefinitionsModifyPath},
		{http.MethodGet, IdentityDefinitionsDeletePath}, {http.MethodGet, IdentityDefinitionsColorPath},
		{http.MethodPost, IdentityDefinitionsPath}, {http.MethodPost, IdentityDefinitionsModifyPath},
		{http.MethodPost, IdentityDefinitionsDeletePath}, {http.MethodGet, IdentityDefinitionsCSSPath},
	} {
		for _, withSite := range []bool{false, true} {
			r := gin.New()
			if withSite {
				for _, path := range assets {
					r.GET(path, func(*gin.Context) {})
				}
			}
			r.Handle(collision.method, collision.path, func(*gin.Context) {})
			before := identityDefinitionsRouteSignatures(r)
			if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, identityDefinitionsRouteSignatures(r)) {
				t.Fatal("route collision partially registered batch", collision)
			}
		}
	}
}

func TestNativeIdentityDefinitionsCSSMatchesExactEmbeddedBytes(t *testing.T) {
	s := &identityDefinitionsRouteSubmitStub{}
	r := identityDefinitionsRouteEngine(t, s)
	want, err := identityDefinitionsAssets.ReadFile("assets/identity-definitions.css")
	if err != nil || len(want) == 0 {
		t.Fatal("identity definition CSS missing", err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, IdentityDefinitionsCSSPath+"?v="+IdentityDefinitionsVersion, nil))
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || len(s.reads)+len(s.submits) != 0 {
		t.Fatal("identity CSS bytes/headers changed or called business")
	}
}

func TestNativeIdentityDefinitionsPageStatusAndHeadersMatchActualProducer(t *testing.T) {
	for _, page := range []IdentityDefinitionsPage{IdentityDefinitionsListPage, IdentityDefinitionsModifyPage, IdentityDefinitionsDeletePage, IdentityDefinitionsColorPage} {
		view := identityDefinitionsTestView(page)
		view.Message = "Actual provider projection"
		cookies := []string{"qa_native=1; Path=/; HttpOnly", "qa_second=2; Path=/"}
		s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{result: IdentityDefinitionsResult{Status: http.StatusOK, View: view, SetCookies: cookies}}}
		w := httptest.NewRecorder()
		identityDefinitionsRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, identityDefinitionsPathForPage(page), nil))
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" ||
			!reflect.DeepEqual(w.Header().Values("Set-Cookie"), cookies) || !strings.Contains(w.Body.String(), view.Message) || len(s.reads) != 1 {
			t.Fatal("actual four-page projection failed", page)
		}
	}
	for _, sample := range []struct {
		outcome IdentityDefinitionsOutcome
		status  int
	}{{IdentityDefinitionsDenied, http.StatusUnauthorized}, {IdentityDefinitionsDenied, http.StatusForbidden}, {IdentityDefinitionsPending, http.StatusServiceUnavailable}} {
		view := identityDefinitionsTestView(IdentityDefinitionsListPage)
		view.Outcome, view.Message = sample.outcome, "Actual admission outcome"
		s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{result: IdentityDefinitionsResult{Status: sample.status, View: view}}}
		w := httptest.NewRecorder()
		identityDefinitionsRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, IdentityDefinitionsPath, nil))
		if w.Code != sample.status || !strings.Contains(w.Body.String(), view.Message) || strings.Contains(w.Body.String(), "data-identity-form") {
			t.Fatal("admission denial became working private forms", sample)
		}
	}
}

func TestNativeIdentityDefinitionsOriginalEndAndRedirectRequireZeroView(t *testing.T) {
	for _, result := range []IdentityDefinitionsResult{
		{Status: http.StatusOK, Ended: true, SetCookies: []string{"qa_real=1; Path=/"}},
		{Status: http.StatusSeeOther, RedirectURL: IdentityDefinitionsPath + "?siteid=1000&classid=0", SetCookies: []string{"qa_real=1; Path=/"}},
	} {
		s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{result: result}}
		w := httptest.NewRecorder()
		identityDefinitionsRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, IdentityDefinitionsModifyPath, nil))
		if w.Code != result.Status || w.Body.Len() != 0 || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), result.SetCookies) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != result.RedirectURL {
			t.Fatal("real End/redirect projection was replaced by a page")
		}
	}
	for _, result := range []IdentityDefinitionsResult{
		{Status: http.StatusOK, Ended: true, View: identityDefinitionsTestView(IdentityDefinitionsModifyPage)},
		{Status: http.StatusNoContent, Ended: true},
		{Status: http.StatusOK, Ended: true, RedirectURL: IdentityDefinitionsPath + "?siteid=1000"},
		{Status: http.StatusSeeOther, RedirectURL: IdentityDefinitionsPath + "?siteid=1000", View: identityDefinitionsTestView(IdentityDefinitionsListPage)},
		{Status: http.StatusFound},
		{Status: http.StatusSeeOther, RedirectURL: "/bbs/smalltypelist.aspx?siteid=1000"},
		{Status: http.StatusSeeOther, RedirectURL: IdentityDefinitionsPath + "?siteid=1000&sid="},
		{Status: http.StatusOK, Ended: true, SetCookies: []string{"qa_safe=1; Path=/", "bad\r\nX-Forged: leaked"}},
	} {
		s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{result: result}}
		w := httptest.NewRecorder()
		identityDefinitionsRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, IdentityDefinitionsModifyPath, nil))
		identityDefinitionsRouteUnavailable(t, w)
	}
}

func TestNativeIdentityDefinitionsInvalidResultsCannotLeakCookiesOrHalfPage(t *testing.T) {
	for name, change := range map[string]func(*IdentityDefinitionsResult){
		"wrong page":       func(r *IdentityDefinitionsResult) { r.View = identityDefinitionsTestView(IdentityDefinitionsColorPage) },
		"wrong status":     func(r *IdentityDefinitionsResult) { r.Status = http.StatusForbidden },
		"unknown outcome":  func(r *IdentityDefinitionsResult) { r.View.Outcome = "invented" },
		"unknown INFO":     func(r *IdentityDefinitionsResult) { r.View.INFO = "MODOK" },
		"bad cookie":       func(r *IdentityDefinitionsResult) { r.SetCookies = append(r.SetCookies, "not-a-cookie") },
		"cookie injection": func(r *IdentityDefinitionsResult) { r.SetCookies = append(r.SetCookies, "bad=1\r\nX-Forged: leaked") },
		"incomplete DTO":   func(r *IdentityDefinitionsResult) { r.View.List.InfoForm = nil },
		"SID hidden": func(r *IdentityDefinitionsResult) {
			r.View.Form.HiddenFields = append(r.View.Form.HiddenFields, NativeHiddenField{Name: "sid", Value: "private"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				result := IdentityDefinitionsResult{Status: http.StatusOK, View: identityDefinitionsTestView(IdentityDefinitionsListPage), SetCookies: []string{"qa_safe=1; Path=/"}}
				change(&result)
				s := &identityDefinitionsRouteSubmitStub{identityDefinitionsRouteReadStub: identityDefinitionsRouteReadStub{result: result}}
				w := httptest.NewRecorder()
				identityDefinitionsRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, IdentityDefinitionsPath, nil))
				identityDefinitionsRouteUnavailable(t, w)
			}
		})
	}
}
