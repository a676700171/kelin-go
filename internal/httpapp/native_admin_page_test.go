package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeAdminPageTestStore(t *testing.T) *ASPNETSessionStore {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	return store
}

type nativeAdminPageReadFailure struct{}

func (nativeAdminPageReadFailure) Read([]byte) (int, error) {
	return 0, errors.New("fixture body failure")
}

func TestNativeAdminPageRejectsMalformedInputsBeforeOpeningSession(t *testing.T) {
	for _, scenario := range []string{"method", "nil-url", "query-repeat", "query-case-repeat", "form-repeat", "form-case-repeat", "query-escape", "form-escape", "query-utf8", "form-utf8", "key-utf8", "cookie-repeat", "body-limit", "body-read"} {
		t.Run(scenario, func(t *testing.T) {
			store := nativeAdminPageTestStore(t)
			request := httptest.NewRequest(http.MethodPost, "http://fixture.test/admin/login.html", strings.NewReader("UserName=fixture"))
			switch scenario {
			case "method":
				request.Method = http.MethodPut
			case "nil-url":
				request.URL = nil
			case "query-repeat":
				request.URL.RawQuery = "x=1&x=2"
			case "query-case-repeat":
				request.URL.RawQuery = "UserName=a&username=b"
			case "form-repeat":
				request.Body = io.NopCloser(strings.NewReader("x=1&x=2"))
			case "form-case-repeat":
				request.Body = io.NopCloser(strings.NewReader("UserName=a&username=b"))
			case "query-escape":
				request.URL.RawQuery = "x=%xx"
			case "form-escape":
				request.Body = io.NopCloser(strings.NewReader("x=%xx"))
			case "query-utf8":
				request.URL.RawQuery = "x=%ff"
			case "form-utf8":
				request.Body = io.NopCloser(strings.NewReader("x=%ff"))
			case "key-utf8":
				request.URL.RawQuery = "%ff=valid"
			case "cookie-repeat":
				request.Header.Set("Cookie", ASPNETSessionCookieName+"=bbbbbbbbbbbbbbbbbbbbbbbb; "+ASPNETSessionCookieName+"=cccccccccccccccccccccccc")
			case "body-limit":
				request.Body = io.NopCloser(strings.NewReader(strings.Repeat("a", maxLegacyFormSize+1)))
			case "body-read":
				request.Body = io.NopCloser(nativeAdminPageReadFailure{})
			}
			page, err := openNativeAdminPage(store, request)
			if !errors.Is(err, errNativeAdminRequest) || page != nil || len(store.entries) != 0 {
				t.Fatal("malformed input reached Session", page, err, len(store.entries))
			}
		})
	}
	if page, err := openNativeAdminPage(nil, httptest.NewRequest(http.MethodGet, "http://fixture.test/", nil)); !errors.Is(err, errNativeAdminRequest) || page != nil {
		t.Fatal("missing store accepted")
	}
	if page, err := openNativeAdminPage(nativeAdminPageTestStore(t), nil); !errors.Is(err, errNativeAdminRequest) || page != nil {
		t.Fatal("missing request accepted")
	}
}

func TestNativeAdminPageUTF8CollectionsAndSessionCookieRemainDistinct(t *testing.T) {
	store := nativeAdminPageTestStore(t)
	request := httptest.NewRequest(http.MethodPost, "http://fixture.test/admin/login.html?UserName=query&note=%E4%B8%AD%E6%96%87", strings.NewReader("UserName=form&note=%E6%B5%8B%E8%AF%95&empty="))
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "bbbbbbbbbbbbbbbbbbbbbbbb"})
	request.AddCookie(&http.Cookie{Name: "GET7", Value: "fixture-password-cookie"})
	page, err := openNativeAdminPage(store, request)
	if err != nil || page.emitSessionCookie || page.session.ID() != "bbbbbbbbbbbbbbbbbbbbbbbb" || page.values.Query.Get("UserName").String() != "query" || page.values.Form.Get("UserName").String() != "form" ||
		page.values.Query.Get("note").String() != "\u4e2d\u6587" || page.values.Form.Get("note").String() != "\u6d4b\u8bd5" || page.values.Form.Get("empty") == nil {
		t.Fatal("UTF8, collection boundary, or existing cookie changed", page, err)
	}
	if got := page.values.RawValue("UserName").String(); got != "form" {
		t.Fatal("query replaced a nonempty form value", got)
	}
	if !page.session.SetString("front-state", "preserved") {
		t.Fatal("session fixture failed")
	}
	get := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/login.html", nil)
	get.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: page.session.ID()})
	next, err := openNativeAdminPage(store, get)
	if err != nil || next.emitSessionCookie {
		t.Fatal(err)
	}
	if value, _ := next.session.GetString("front-state"); value != "preserved" {
		t.Fatal("opener replaced an existing Session")
	}
	fresh, err := openNativeAdminPage(nativeAdminPageTestStore(t), httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/login.html", nil))
	if err != nil || !fresh.emitSessionCookie || !legacy.ValidASPNETSessionID(fresh.session.ID()) {
		t.Fatal("missing cookie did not establish a valid native Session", err)
	}
}

func TestNativeAdminMethodRejectsWithoutOpeningOrMutatingState(t *testing.T) {
	for _, request := range []*http.Request{nil, {Method: http.MethodPut}, {Method: http.MethodHead}} {
		response, ok := nativeAdminMethod(request, http.MethodGet, http.MethodPost)
		if ok || response.Status != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, POST" || response.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("method guard changed", response, ok)
		}
	}
	if _, ok := nativeAdminMethod(&http.Request{Method: http.MethodGet}, http.MethodGet); !ok {
		t.Fatal("allowed method rejected")
	}
}
