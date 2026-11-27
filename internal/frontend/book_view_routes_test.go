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

type bookViewRouteServiceFunc func(context.Context, *http.Request) (BookViewResult, error)

func (f bookViewRouteServiceFunc) LoadBookViewPage(ctx context.Context, r *http.Request) (BookViewResult, error) {
	return f(ctx, r)
}

type bookViewRouteSubmitService struct{ get, post bookViewRouteServiceFunc }

func (s bookViewRouteSubmitService) LoadBookViewPage(ctx context.Context, r *http.Request) (BookViewResult, error) {
	return s.get(ctx, r)
}

func (s bookViewRouteSubmitService) SubmitBookViewPage(ctx context.Context, r *http.Request) (BookViewResult, error) {
	return s.post(ctx, r)
}

func bookViewRouteTestView() BookViewView {
	return BookViewView{
		PageContext: PageContext{SiteID: "1000", ClassID: "12", SiteName: "ACTUAL TEST SITE", Lang: "0"},
		Outcome:     BookViewReady, ID: "7", Title: "Dynamic route title", Date: "2026-11-16", Views: "19", ClassName: "Actual column",
		Body:       &BookViewContent{HTML: "<p>Actual ordered <strong>body</strong></p>"},
		Author:     &BookViewAuthor{ID: "9", Nickname: "Actual poster"},
		ReplyState: BookViewRepliesEmpty, ReplyMessage: "Actual query returned no replies", ReplyPendingReason: "Reply writing is not yet migrated",
		ReturnLinks: []BookListLink{{Key: "return-list", Label: "Back to query", URL: BookListPath + "?siteid=1000&classid=12&action=search&type=title&key=actual&page=2"}},
	}
}

func bookViewRouteEngine(t *testing.T, service BookViewPageService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f, err := NewBookViewFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeBookViewRequestPassthroughAndNoStore(t *testing.T) {
	key := struct{}{}
	request := httptest.NewRequest(http.MethodGet, BookViewPath+"?siteid=1000&classid=12&id=7&key=%E6%B5%8B%E8%AF%95&lpage=2", nil)
	request = request.WithContext(context.WithValue(request.Context(), key, "actual request"))
	called := 0
	r := bookViewRouteEngine(t, bookViewRouteServiceFunc(func(ctx context.Context, actual *http.Request) (BookViewResult, error) {
		called++
		if actual != request || ctx.Value(key) != "actual request" || actual.URL.Query().Get("key") != "\u6d4b\u8bd5" || actual.URL.Query().Get("lpage") != "2" {
			t.Fatal("detail route substituted the original query or context")
		}
		return BookViewResult{Status: 200, View: bookViewRouteTestView(), SetCookies: []string{"native-test=actual; Path=/; HttpOnly"}}, nil
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if w.Code != 200 || called != 1 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" || len(w.Header().Values("Set-Cookie")) != 1 || !strings.Contains(w.Body.String(), "Actual ordered") {
		t.Fatalf("detail page was not fully rendered: status=%d calls=%d", w.Code, called)
	}
	for _, path := range []string{"/bbs/view.aspx", "/bbs/Book_View.aspx"} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal("legacy alias introduced")
		}
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", BookViewStylesheetPath, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/css") || !strings.Contains(w.Body.String(), ".kl-book-view") {
		t.Fatal("actual embedded detail CSS missing")
	}
}

func TestNativeBookViewOutcomeStatusContracts(t *testing.T) {
	for _, outcome := range []BookViewOutcome{BookViewReady, BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound, "UNKNOWN"} {
		for _, status := range []int{0, 200, 201, 204, 302, 401, 403, 404, 500, 503} {
			want := outcome == BookViewReady && status == 200 || outcome == BookViewConfirm && status == 200 || outcome == BookViewDenied && (status == 401 || status == 403) || outcome == BookViewLocked && status == 403 || outcome == BookViewPending && status == 503 || outcome == BookViewNotFound && status == 404
			if got := bookViewStatusMatches(outcome, status); got != want {
				t.Fatalf("outcome %s status %d: %v", outcome, status, got)
			}
		}
	}
	for outcome, status := range map[BookViewOutcome]int{BookViewDenied: 403, BookViewLocked: 403, BookViewConfirm: 200, BookViewPending: 503, BookViewNotFound: 404} {
		t.Run(string(outcome), func(t *testing.T) {
			view := bookViewRouteTestView()
			view.Outcome, view.Message = outcome, "Actual admission explanation"
			r := bookViewRouteEngine(t, bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) {
				return BookViewResult{Status: status, View: view}, nil
			}))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", BookViewPath, nil))
			if w.Code != status || !strings.Contains(w.Body.String(), "Actual admission explanation") || strings.Contains(w.Body.String(), "Actual ordered") || strings.Contains(w.Body.String(), "Actual poster") {
				t.Fatal("non-ready outcome lost its explanation or leaked private data")
			}
		})
	}
}

func TestNativeBookViewInvalidResultsEmitNoSideEffectHeaders(t *testing.T) {
	unsafe := bookViewRouteTestView()
	unsafe.Body = &BookViewContent{HTML: "<p>private body</p><script>bad()</script>"}
	noPost := bookViewRouteTestView()
	noPost.ReplyForm = &BookViewForm{ActionURL: BookViewPath, SubmitLabel: "Native submit", Hidden: map[string]string{"siteid": "1000", "classid": "12", "id": "7", "action": "reply", "csrf": "TEST-NOT-A-CREDENTIAL"}, ContentLabel: "Content"}
	noPost.ReplyPendingReason = ""
	for name, result := range map[string]BookViewResult{
		"unsafe body":       {Status: 200, View: unsafe},
		"status mismatch":   {Status: 403, View: bookViewRouteTestView()},
		"redirect and view": {Status: 303, View: bookViewRouteTestView(), RedirectURL: LoginPath},
		"legacy redirect":   {Status: 303, RedirectURL: "/waplogin.aspx"},
		"bad cookie":        {Status: 200, View: bookViewRouteTestView(), SetCookies: []string{"x=y\r\nLocation: /"}},
		"no post service":   {Status: 200, View: noPost},
	} {
		t.Run(name, func(t *testing.T) {
			if len(result.SetCookies) == 0 {
				result.SetCookies = []string{"native-test=must-not-emit; Path=/"}
			}
			r := bookViewRouteEngine(t, bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) { return result, nil }))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", BookViewPath, nil))
			if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "private body") {
				t.Fatal("invalid detail result emitted private or side-effect output")
			}
		})
	}
	r := bookViewRouteEngine(t, bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) {
		return BookViewResult{}, errors.New("storage unavailable")
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", BookViewPath, nil))
	if w.Code != 503 {
		t.Fatal("missing provider became fake empty success")
	}
}

func TestNativeBookViewPostRequiresActualSeparateCapability(t *testing.T) {
	get := bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) {
		return BookViewResult{Status: 200, View: bookViewRouteTestView()}, nil
	})
	r := bookViewRouteEngine(t, get)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", BookViewPath, strings.NewReader("content=actual")))
	if w.Code != 404 {
		t.Fatal("read-only provider registered fake POST")
	}
	called := 0
	request := httptest.NewRequest("POST", BookViewPath+"?siteid=1000", strings.NewReader("content=actual%20reply"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r = bookViewRouteEngine(t, bookViewRouteSubmitService{get: func(context.Context, *http.Request) (BookViewResult, error) {
		t.Fatal("POST dispatched to read provider")
		return BookViewResult{}, nil
	}, post: func(_ context.Context, actual *http.Request) (BookViewResult, error) {
		called++
		if actual != request || actual.FormValue("content") != "actual reply" {
			t.Fatal("POST did not preserve native request")
		}
		return BookViewResult{Status: 303, RedirectURL: BookViewPath + "?siteid=1000&id=7"}, nil
	}})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if called != 1 || w.Code != 303 || w.Header().Get("Location") != BookViewPath+"?siteid=1000&id=7" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("native submit service result not preserved")
	}
}

func TestNativeBookViewCombinedRegistrationAtomicAndP0Unchanged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stop := errors.New("routing only, not a real business operation")
	h := homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) { return HomepageResult{}, stop })
	l := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, stop })
	m := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, stop })
	o := logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return LogoutResult{}, stop })
	b := bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) { return BookListResult{}, stop })
	v := bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) { return BookViewResult{}, stop })
	var nilView bookViewRouteServiceFunc
	for _, missing := range []BookViewPageService{nil, nilView} {
		if _, err := NewBookViewFrontend(missing); err == nil {
			t.Fatal("missing detail service accepted")
		}
		if _, err := NewForumDetailFrontend(searchServiceFixture{}, b, missing); err == nil {
			t.Fatal("combined registrar invented a detail provider")
		}
	}
	forum, err := NewForumDetailFrontend(searchServiceFixture{}, b, v)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewSiteFrontend(h, l, m, o, forum)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{BookViewPath, BookViewStylesheetPath, BookViewScriptPath, SearchPath, BookListPath, StylesheetPath, HomepagePath} {
		r := gin.New()
		r.GET(path, func(*gin.Context) {})
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
			t.Fatal("detail conflict partially registered combined site")
		}
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, route := range r.Routes() {
		counts[route.Method+" "+route.Path]++
	}
	for _, path := range []string{BookViewPath, BookViewStylesheetPath, BookViewScriptPath, BookListPath, SearchPath, HomepagePath, MyFilePath, LogoutPath, StylesheetPath} {
		if counts["GET "+path] != 1 {
			t.Fatalf("combined route missing/duplicated %s", path)
		}
	}
	if counts["POST "+BookViewPath] != 0 {
		t.Fatal("combined read provider invented write capability")
	}
	forum.view.service = nil
	if _, err := NewSiteFrontend(h, l, m, o, forum); err == nil || f.RegisterNativeRoutes(gin.New()) == nil {
		t.Fatal("mutated missing detail provider accepted")
	}
	oldForum, _ := NewForumFrontend(searchServiceFixture{}, b)
	oldSite, _ := NewSiteFrontend(h, l, m, o, oldForum)
	r = gin.New()
	if err := oldSite.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", BookViewPath, nil))
	if w.Code != 404 {
		t.Fatal("P0 constructor unexpectedly registered detail")
	}
}
