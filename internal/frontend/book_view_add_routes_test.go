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

// These doubles exercise delegation and projection, never forum writes.
type bookViewAddRouteReadStub struct {
	result       BookViewAddResult
	err          error
	reads        []*http.Request
	readContexts []context.Context
}

func (s *bookViewAddRouteReadStub) LoadBookViewAddPage(ctx context.Context, request *http.Request) (BookViewAddResult, error) {
	s.reads = append(s.reads, request)
	s.readContexts = append(s.readContexts, ctx)
	return s.result, s.err
}

type bookViewAddRouteSubmitStub struct {
	bookViewAddRouteReadStub
	submits        []*http.Request
	submitContexts []context.Context
}

func (s *bookViewAddRouteSubmitStub) SubmitBookViewAddPage(ctx context.Context, request *http.Request) (BookViewAddResult, error) {
	s.submits = append(s.submits, request)
	s.submitContexts = append(s.submitContexts, ctx)
	return s.result, s.err
}

func bookViewAddRouteEngine(t *testing.T, service BookViewAddPageService) *gin.Engine {
	t.Helper()
	f, err := NewBookViewAddFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func bookViewAddRouteUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" ||
		len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
		t.Fatal("rejected ordinary-post result leaked private output or headers", w.Code, w.Header(), w.Body.String())
	}
}

func bookViewAddRouteSignatures(r *gin.Engine) []string {
	var signatures []string
	for _, route := range r.Routes() {
		signatures = append(signatures, route.Method+" "+route.Path+" "+route.Handler)
	}
	return signatures
}

func TestNativeBookViewAddRoutesDelegateExactOriginalRequestAndMultipartBody(t *testing.T) {
	s := &bookViewAddRouteSubmitStub{bookViewAddRouteReadStub: bookViewAddRouteReadStub{err: errors.New("private provider error")}}
	r := bookViewAddRouteEngine(t, s)
	wanted := map[string]bool{
		"GET " + BookViewAddPath: true, "POST " + BookViewAddPath: true,
		"GET " + BookViewAddStylesheetPath: true, "GET " + BookViewAddScriptPath: true,
		"GET " + StylesheetPath: true, "GET " + HeaderInteractionScriptPath: true,
		"GET " + LoginLogoPath: true, "GET " + LoginBackgroundPath: true,
	}
	if len(r.Routes()) != len(wanted) {
		t.Fatal("ordinary post registered unexpected capability count")
	}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !wanted[key] {
			t.Fatal("unexpected native route", key)
		}
		delete(wanted, key)
	}
	type requestContextKey struct{}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		const body = "--qa-boundary\r\nContent-Disposition: form-data; name=\"book_content\"\r\n\r\nActual input\r\n--qa-boundary\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"real.txt\"\r\nContent-Type: text/plain\r\n\r\nactual-file-bytes\r\n--qa-boundary--\r\n"
		const query = "siteid=1000&classid=12&page=2&action=class&key=a%2Bb"
		request := httptest.NewRequest(method, BookViewAddPath+"?"+query, strings.NewReader(body))
		request = request.WithContext(context.WithValue(request.Context(), requestContextKey{}, "actual-context"))
		request.Header.Set("Content-Type", "multipart/form-data; boundary=qa-boundary")
		request.Header.Set("Cookie", "qa_original=1")
		originalBody := request.Body
		w := httptest.NewRecorder()
		r.ServeHTTP(w, request)
		bookViewAddRouteUnavailable(t, w)
		var delegated *http.Request
		var delegatedContext context.Context
		if method == http.MethodGet {
			if len(s.reads) != 1 || len(s.submits) != 0 {
				t.Fatal("GET did not call only the reader")
			}
			delegated, delegatedContext = s.reads[0], s.readContexts[0]
		} else {
			if len(s.reads) != 1 || len(s.submits) != 1 {
				t.Fatal("POST did not call only the submit provider")
			}
			delegated, delegatedContext = s.submits[0], s.submitContexts[0]
		}
		remaining, err := io.ReadAll(request.Body)
		if err != nil || delegated != request || delegatedContext != request.Context() || request.Body != originalBody ||
			request.URL.RawQuery != query || request.Header.Get("Cookie") != "qa_original=1" || string(remaining) != body ||
			request.Form != nil || request.PostForm != nil || request.MultipartForm != nil {
			t.Fatal("frontend parsed, consumed, replaced or altered admission input")
		}
	}
	for _, unsupported := range []struct{ method, path string }{
		{http.MethodGet, "/bbs/Book_View_Add.aspx"}, {http.MethodPost, "/bbs/book_view_add.aspx"},
		{http.MethodPut, BookViewAddPath}, {http.MethodDelete, BookViewAddPath},
		{http.MethodPost, BookViewAddStylesheetPath}, {http.MethodPost, BookViewAddScriptPath},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(unsupported.method, unsupported.path, nil))
		if w.Code != http.StatusNotFound || len(s.reads) != 1 || len(s.submits) != 1 {
			t.Fatal("unsupported route invoked business", unsupported)
		}
	}
}

func TestNativeBookViewAddReadOnlyProviderCannotExposeDeadPostForm(t *testing.T) {
	view := bookViewAddTestView()
	s := &bookViewAddRouteReadStub{result: BookViewAddResult{Status: http.StatusOK, View: view}}
	r := bookViewAddRouteEngine(t, s)
	for _, outcome := range []BookViewAddOutcome{BookViewAddForm, BookViewAddInvalid} {
		s.result.View.Outcome, s.result.View.Message = outcome, "Actual invalid result"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookViewAddPath, nil))
		bookViewAddRouteUnavailable(t, w)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookViewAddPath, strings.NewReader("actual body")))
	if w.Code != http.StatusNotFound || len(s.reads) != 2 {
		t.Fatal("read-only provider exposed a submit route")
	}
	s.result.View.Outcome, s.result.View.Message, s.result.Status = BookViewAddPending, "Real service not installed", http.StatusServiceUnavailable
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookViewAddPath, nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "Real service not installed") || strings.Contains(w.Body.String(), `id="postForm"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("read-only pending page became a form or vanished")
	}
}

func TestNativeBookViewAddKeepsCompleteSiteAssetsAndRegistrationIsAtomic(t *testing.T) {
	assets := []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath}
	f, err := NewBookViewAddFrontend(&bookViewAddRouteSubmitStub{})
	if err != nil {
		t.Fatal(err)
	}
	for count := 0; count <= len(assets); count++ {
		r := gin.New()
		for _, path := range assets[:count] {
			r.GET(path, func(c *gin.Context) { c.Header("X-Site-Owned", "kept"); c.String(http.StatusOK, "site-owned") })
		}
		before := bookViewAddRouteSignatures(r)
		err := f.RegisterNativeRoutes(r)
		if count > 0 && count < len(assets) {
			if err == nil || !reflect.DeepEqual(before, bookViewAddRouteSignatures(r)) {
				t.Fatal("partial common assets mutated the engine", count)
			}
			continue
		}
		if err != nil || len(r.Routes()) != 8 {
			t.Fatal("complete native asset composition failed", count, err)
		}
		if count == len(assets) {
			for _, path := range assets {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusOK || w.Body.String() != "site-owned" || w.Header().Get("X-Site-Owned") != "kept" {
					t.Fatal("ordinary post replaced a Site-owned asset", path)
				}
			}
		}
		before = bookViewAddRouteSignatures(r)
		if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, bookViewAddRouteSignatures(r)) {
			t.Fatal("repeat registrar partially mutated engine")
		}
	}
	for _, withSite := range []bool{false, true} {
		for _, conflict := range []struct{ method, path string }{
			{http.MethodGet, BookViewAddPath}, {http.MethodPost, BookViewAddPath},
			{http.MethodGet, BookViewAddStylesheetPath}, {http.MethodGet, BookViewAddScriptPath},
		} {
			r := gin.New()
			if withSite {
				for _, path := range assets {
					r.GET(path, func(*gin.Context) {})
				}
			}
			r.Handle(conflict.method, conflict.path, func(*gin.Context) {})
			before := bookViewAddRouteSignatures(r)
			if err := f.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, bookViewAddRouteSignatures(r)) {
				t.Fatal("conflicting native batch partially registered", withSite, conflict)
			}
		}
	}
}

func TestNativeBookViewAddConstructorRejectsMissingServiceWithoutMutation(t *testing.T) {
	var readNil *bookViewAddRouteReadStub
	var submitNil *bookViewAddRouteSubmitStub
	for _, service := range []BookViewAddPageService{nil, readNil, submitNil} {
		if f, err := NewBookViewAddFrontend(service); err == nil || f != nil {
			t.Fatal("missing ordinary-post service accepted")
		}
	}
	var nilFrontend *BookViewAddFrontend
	for _, f := range []*BookViewAddFrontend{nilFrontend, {}, {service: readNil}} {
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid frontend changed engine")
		}
	}
	f, err := NewBookViewAddFrontend(&bookViewAddRouteSubmitStub{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
}

func TestNativeBookViewAddAssetsMatchEmbeddedBytesAndNeverCallBusiness(t *testing.T) {
	s := &bookViewAddRouteSubmitStub{}
	r := bookViewAddRouteEngine(t, s)
	for _, asset := range []struct{ path, file, mime string }{
		{BookViewAddStylesheetPath, "assets/book-view-add.css", "text/css; charset=utf-8"},
		{BookViewAddScriptPath, "assets/book-view-add.js", "application/javascript; charset=utf-8"},
	} {
		want, err := bookViewAddAssets.ReadFile(asset.file)
		if err != nil || len(want) == 0 || BookViewAddAssetVersion == "" {
			t.Fatal("embedded post asset missing", err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, asset.path+"?v="+BookViewAddAssetVersion, nil))
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != asset.mime || !bytes.Equal(w.Body.Bytes(), want) ||
			w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
			len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || len(s.reads)+len(s.submits) != 0 {
			t.Fatal("asset bytes, headers or ownership changed", asset.path)
		}
	}
}

func TestNativeBookViewAddValidPageOutcomesAndCookiesAreActualProviderProjection(t *testing.T) {
	for _, sample := range []struct {
		outcome BookViewAddOutcome
		status  int
	}{
		{BookViewAddForm, http.StatusOK}, {BookViewAddInvalid, http.StatusOK},
		{BookViewAddInvalid, http.StatusBadRequest}, {BookViewAddInvalid, http.StatusUnprocessableEntity},
		{BookViewAddCreated, http.StatusOK}, {BookViewAddDenied, http.StatusUnauthorized},
		{BookViewAddDenied, http.StatusForbidden}, {BookViewAddPending, http.StatusServiceUnavailable},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			view := bookViewAddTestView()
			view.Outcome, view.Message = sample.outcome, "Actual backend outcome"
			if view.Outcome == BookViewAddCreated {
				view.Form = nil
				view.Receipt = &BookViewAddReceipt{PostID: "71", Message: "Actual published result", Continue: BookListLink{Key: "created", Label: "Return actual post", URL: BookViewPath + "?siteid=1000&classid=12&id=71"}}
			}
			cookies := []string{"qa_one=1; Path=/", "qa_two=2; Path=/; HttpOnly"}
			s := &bookViewAddRouteSubmitStub{bookViewAddRouteReadStub: bookViewAddRouteReadStub{result: BookViewAddResult{Status: sample.status, View: view, SetCookies: cookies}}}
			w := httptest.NewRecorder()
			bookViewAddRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, BookViewAddPath, nil))
			if w.Code != sample.status || !strings.Contains(w.Body.String(), "Actual backend outcome") ||
				w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" ||
				w.Header().Get("Referrer-Policy") != "same-origin" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), cookies) ||
				w.Header().Get("Location") != "" || len(s.reads)+len(s.submits) != 1 {
				t.Fatal("provider outcome or cookie projection failed", sample, method)
			}
		}
	}
}

func TestNativeBookViewAddRejectsMixedAndInvalidResultsBeforeAnyHeaders(t *testing.T) {
	for name, change := range map[string]func(*BookViewAddResult){
		"status mismatch":  func(r *BookViewAddResult) { r.Status = http.StatusForbidden },
		"unknown outcome":  func(r *BookViewAddResult) { r.View.Outcome = "invented-success" },
		"zero outcome":     func(r *BookViewAddResult) { r.View.Outcome = "" },
		"bad form context": func(r *BookViewAddResult) { r.View.Form.HiddenFields[1].Value = "99" },
		"mixed redirect": func(r *BookViewAddResult) {
			r.Status = http.StatusSeeOther
			r.RedirectURL = HomepagePath + "?siteid=1000&classid=0"
		},
		"redirect missing destination": func(r *BookViewAddResult) { r.Status = http.StatusFound; r.View = BookViewAddView{} },
		"invalid cookie":               func(r *BookViewAddResult) { r.SetCookies = append(r.SetCookies, "invalid-cookie") },
		"cookie newline":               func(r *BookViewAddResult) { r.SetCookies = append(r.SetCookies, "qa_new=1\r\nX-Forged: leaked") },
		"bad header":                   func(r *BookViewAddResult) { r.View.SiteID = "other" },
		"invalid hidden order": func(r *BookViewAddResult) {
			r.View.Form.HiddenFields[0], r.View.Form.HiddenFields[1] = r.View.Form.HiddenFields[1], r.View.Form.HiddenFields[0]
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				result := BookViewAddResult{Status: http.StatusOK, View: bookViewAddTestView(), SetCookies: []string{"qa_safe=1; Path=/"}}
				change(&result)
				s := &bookViewAddRouteSubmitStub{bookViewAddRouteReadStub: bookViewAddRouteReadStub{result: result}}
				w := httptest.NewRecorder()
				bookViewAddRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, BookViewAddPath, nil))
				bookViewAddRouteUnavailable(t, w)
			}
		})
	}
}

func TestNativeBookViewAddRedirectRequiresZeroViewNativeDestinationAndAtomicCookies(t *testing.T) {
	const target = HomepagePath + "?siteid=1000&classid=0"
	for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			cookies := []string{"qa_one=1; Path=/", "qa_two=2; Path=/; HttpOnly"}
			s := &bookViewAddRouteSubmitStub{bookViewAddRouteReadStub: bookViewAddRouteReadStub{result: BookViewAddResult{Status: status, RedirectURL: target, SetCookies: cookies}}}
			w := httptest.NewRecorder()
			bookViewAddRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(method, BookViewAddPath, nil))
			if w.Code != status || w.Header().Get("Location") != target || w.Header().Get("Cache-Control") != "no-store" ||
				w.Header().Get("Referrer-Policy") != "same-origin" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), cookies) || w.Body.Len() != 0 {
				t.Fatal("pure native redirect failed", method, status)
			}
		}
	}
	for name, change := range map[string]func(*BookViewAddResult){
		"form pointer":   func(r *BookViewAddResult) { r.View.Form = &BookViewAddFormData{} },
		"context only":   func(r *BookViewAddResult) { r.View.SiteID = "1000" },
		"legacy target":  func(r *BookViewAddResult) { r.RedirectURL = "/bbs/book_view.aspx?siteid=1000&id=71" },
		"remote target":  func(r *BookViewAddResult) { r.RedirectURL = "https://outside.invalid/path.html" },
		"invalid status": func(r *BookViewAddResult) { r.Status = http.StatusTemporaryRedirect },
		"invalid cookie": func(r *BookViewAddResult) { r.SetCookies = append(r.SetCookies, "bad\r\nX-Forged: leaked") },
	} {
		t.Run(name, func(t *testing.T) {
			result := BookViewAddResult{Status: http.StatusSeeOther, RedirectURL: target, SetCookies: []string{"qa_safe=1; Path=/"}}
			change(&result)
			s := &bookViewAddRouteSubmitStub{bookViewAddRouteReadStub: bookViewAddRouteReadStub{result: result}}
			w := httptest.NewRecorder()
			bookViewAddRouteEngine(t, s).ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookViewAddPath, nil))
			bookViewAddRouteUnavailable(t, w)
		})
	}
}
