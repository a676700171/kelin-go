package frontend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type bookRepliesRouteStub struct {
	result BookRepliesResult
	err    error
	calls  int
}

func (s *bookRepliesRouteStub) LoadBookRepliesPage(context.Context, *http.Request) (BookRepliesResult, error) {
	s.calls++
	return s.result, s.err
}

func TestNativeBookRepliesConstructorAndAtomicRegistration(t *testing.T) {
	var typedNil *bookRepliesRouteStub
	for _, service := range []BookRepliesPageService{nil, typedNil} {
		if _, err := NewBookRepliesFrontend(service); err == nil {
			t.Fatal("missing replies service accepted")
		}
	}
	f, err := NewBookRepliesFrontend(&bookRepliesRouteStub{})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET(BookRepliesStylesheetPath, func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(r); err == nil {
		t.Fatal("asset collision accepted")
	}
	for _, route := range r.Routes() {
		if route.Path == BookRepliesPath {
			t.Fatal("failed batch left a partial page registration")
		}
	}
}

func TestNativeBookRepliesReadOnlyRouteSet(t *testing.T) {
	s := &bookRepliesRouteStub{err: errors.New("unavailable")}
	f, _ := NewBookRepliesFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		BookRepliesPath: true, BookRepliesStylesheetPath: true,
		StylesheetPath: true, LoginLogoPath: true, LoginBackgroundPath: true,
		HeaderInteractionScriptPath: true,
	}
	if len(r.Routes()) != len(want) {
		t.Fatal("unexpected replies route count")
	}
	for _, route := range r.Routes() {
		if route.Method != http.MethodGet || !want[route.Path] {
			t.Fatal("unexpected or repeated capability registered by a read-only service", route.Method, route.Path)
		}
		delete(want, route.Path)
	}
	for _, request := range []struct{ method, path string }{
		{http.MethodPost, BookRepliesPath},
		{http.MethodGet, "/bbs/book_re.aspx"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(request.method, request.path, nil))
		if w.Code != http.StatusNotFound || s.calls != 0 {
			t.Fatal("old or write route invoked the native read service")
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookRepliesPath+"?action=add", nil))
	if w.Code != http.StatusServiceUnavailable || s.calls != 1 {
		t.Fatal("GET action query did not remain a read-only request")
	}
}

func TestNativeBookRepliesRedirectValidationAndNoPartialCookies(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		s := &bookRepliesRouteStub{result: BookRepliesResult{
			Status:      http.StatusSeeOther,
			RedirectURL: "/wapindex.html?siteid=1000",
			SetCookies:  []string{"route_probe=1; Path=/"},
		}}
		if dirty {
			s.result.View.PostTitle = "must not leak"
		}
		f, _ := NewBookRepliesFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookRepliesPath, nil))
		if dirty {
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
				t.Fatal("dirty redirect committed partial output")
			}
		} else if w.Code != http.StatusSeeOther || w.Header().Get("Location") != s.result.RedirectURL || w.Header().Get("Cache-Control") != "no-store" ||
			len(w.Header().Values("Set-Cookie")) != 1 || w.Header().Get("Set-Cookie") != s.result.SetCookies[0] {
			t.Fatal("valid native redirect failed")
		}
	}
}

func TestNativeBookRepliesRedirectRejectsInvalidHeadersAtomically(t *testing.T) {
	const nativeTarget = "/wapindex.html?siteid=1000"
	goodCookies := []string{"first_probe=1; Path=/"}
	for _, test := range []struct {
		name    string
		status  int
		target  string
		cookies []string
		err     error
	}{
		{"unsupported redirect status", http.StatusTemporaryRedirect, nativeTarget, goodCookies, nil},
		{"page status with redirect", http.StatusOK, nativeTarget, goodCookies, nil},
		{"missing target", http.StatusFound, "", goodCookies, nil},
		{"external target", http.StatusSeeOther, "https://example.test/wapindex.html", goodCookies, nil},
		{"legacy target", http.StatusSeeOther, "/bbs/book_re.aspx", goodCookies, nil},
		{"late malformed cookie", http.StatusSeeOther, nativeTarget, []string{goodCookies[0], "not-a-cookie"}, nil},
		{"late CRLF cookie", http.StatusSeeOther, nativeTarget, []string{goodCookies[0], "second_probe=1\r\nInjected: true"}, nil},
		{"service failure with result", http.StatusSeeOther, nativeTarget, goodCookies, errors.New("private dependency failure")},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &bookRepliesRouteStub{result: BookRepliesResult{Status: test.status, RedirectURL: test.target, SetCookies: test.cookies}, err: test.err}
			f, err := NewBookRepliesFrontend(s)
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookRepliesPath, nil))
			if s.calls != 1 || w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" ||
				w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
				t.Fatal("invalid result committed a partial redirect or private output", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestNativeBookRepliesOutcomeStatusBinding(t *testing.T) {
	for _, pair := range []struct {
		outcome BookViewOutcome
		status  int
	}{
		{BookViewReady, 200}, {BookViewDenied, 401}, {BookViewDenied, 403},
		{BookViewLocked, 403}, {BookViewPending, 503}, {BookViewNotFound, 404},
	} {
		if !bookRepliesStatusMatches(pair.outcome, pair.status) || bookRepliesStatusMatches(pair.outcome, 201) {
			t.Fatal("outcome/status mismatch")
		}
	}
	if bookRepliesStatusMatches(BookViewConfirm, 200) {
		t.Fatal("unsupported confirmation accepted by read-only replies page")
	}
}
