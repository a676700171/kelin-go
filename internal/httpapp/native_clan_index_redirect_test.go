package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func nativeClanIndexTestRedirect(t *testing.T, r *http.Request, expected string) {
	t.Helper()
	beforeURL, beforeCookies := r.URL.String(), r.Header.Get("Cookie")
	result, err := (NativeClanIndexRedirectService{}).ResolveClanIndexPage(context.Background(), r)
	if err != nil || result.Status != http.StatusFound || result.IndexRedirect == nil || !result.IndexRedirect.Resolved || result.IndexRedirect.URL != expected ||
		len(result.SetCookies) != 0 || !reflect.DeepEqual(result.View, frontend.ClanPageView{}) {
		t.Fatal("original clan index redirect branch changed", err, result.IndexRedirect)
	}
	if r.URL.String() != beforeURL || r.Header.Get("Cookie") != beforeCookies {
		t.Fatal("index changed incoming URL or cookies")
	}
	if strings.Contains(result.IndexRedirect.URL, ".aspx") {
		t.Fatal("index points to ASPX runtime")
	}
}

func TestNativeClanIndexOriginalFiveActionsAndQueryOrder(t *testing.T) {
	for _, tc := range []struct{ action, target string }{
		{"webAdmin", "info.html?classid=009"},
		{"webAdmin00", "info.html?classid=009"},
		{"wapAdmin", "http://127.0.0.1:8080/clan/info.html?siteid=01000&classid=009&sid=original-2-0-0-0-320"},
		{"wapAdmin00", "http://127.0.0.1:8080/clan/info.html?siteid=01000&classid=009&sid=original-2-0-0-0-320"},
		{"unknown", "http://127.0.0.1:8080/clan/main.html?siteid=01000&classid=009&sid=original-2-0-0-0-320"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+NativeClanIndexPath+"?sid=original-2-0-0-0-320&action="+tc.action+"&classid=009&siteid=01000", nil)
			nativeClanIndexTestRedirect(t, r, tc.target)
		})
	}
}

func TestNativeClanIndexMissingEmptyValuesKeepOriginalExplicitSID(t *testing.T) {
	for _, tc := range []struct{ query, target string }{
		{"", "http://example.test/clan/main.html?siteid=&classid=&sid="},
		{"siteid=&classid=&sid=&action=wapAdmin", "http://example.test/clan/info.html?siteid=&classid=&sid="},
		{"action=webAdmin", "info.html?classid="},
		{"action=webAdmin00&siteid=unused&sid=unused&classid=7", "info.html?classid=7"},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://example.test"+NativeClanIndexPath+"?"+tc.query, nil)
		nativeClanIndexTestRedirect(t, r, tc.target)
	}
}

func TestNativeClanIndexQueryCollectionCaseAndRepeatedValues(t *testing.T) {
	for _, tc := range []struct{ query, target string }{
		{"SITEID=1&ClassID=2&SID=s&Action=wapAdmin", "http://example.test/clan/info.html?siteid=1&classid=2&sid=s"},
		{"siteid=1&SITEID=2&classid=3&CLASSID=4&sid=a&SID=b&action=wapAdmin", "http://example.test/clan/info.html?siteid=1,2&classid=3,4&sid=a,b"},
		{"action=webAdmin&ACTION=webAdmin&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
		{"action=WebAdmin&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
		{"action=wapAdmin%20&classid=2", "http://example.test/clan/main.html?siteid=&classid=2&sid="},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://example.test"+NativeClanIndexPath+"?"+tc.query, nil)
		nativeClanIndexTestRedirect(t, r, tc.target)
	}
}

type nativeClanIndexUnreadBody struct{ reads int }

func (b *nativeClanIndexUnreadBody) Read([]byte) (int, error) {
	b.reads++
	return 0, errors.New("index must not read Form")
}
func (*nativeClanIndexUnreadBody) Close() error { return nil }

func TestNativeClanIndexReadsOnlyQueryWithoutMemberOrAdminGate(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "http://example.test"+NativeClanIndexPath+"?siteid=not-numeric&classid=unchanged&sid=not-a-member-token&action=wapAdmin", nil)
	body := &nativeClanIndexUnreadBody{}
	r.Body = body
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.PostForm = map[string][]string{"action": {"webAdmin"}, "siteid": {"different"}, "classid": {"different"}, "sid": {"different"}}
	r.AddCookie(&http.Cookie{Name: "ASP.NET_SessionId", Value: "not-authentication"})
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: "must-not-replace-query"})
	nativeClanIndexTestRedirect(t, r, "http://example.test/clan/info.html?siteid=not-numeric&classid=unchanged&sid=not-a-member-token")
	if body.reads != 0 {
		t.Fatal("index consumed request body instead of QueryString")
	}
}

func TestNativeClanIndexRetainsDecodedOriginalUTF8Concatenation(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://example.test"+NativeClanIndexPath+"?action=wapAdmin&siteid=1%26extra%3D2&classid=%E6%B5%8B%E8%AF%95&sid=a%2Bb", nil)
	nativeClanIndexTestRedirect(t, r, "http://example.test/clan/info.html?siteid=1&extra=2&classid=\u6d4b\u8bd5&sid=a+b")
}

func TestNativeClanIndexUsesActualHTTPHostNotSchemeOrForwardedOrigin(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "https://original.example:8443"+NativeClanIndexPath+"?siteid=1&classid=2&sid=s", nil)
	r.Header.Set("X-Forwarded-Host", "other.example")
	r.Header.Set("X-Forwarded-Proto", "https")
	nativeClanIndexTestRedirect(t, r, "http://original.example:8443/clan/main.html?siteid=1&classid=2&sid=s")
	r = httptest.NewRequest(http.MethodGet, "http://[::1]:8080"+NativeClanIndexPath+"?action=wapAdmin", nil)
	nativeClanIndexTestRedirect(t, r, "http://[::1]:8080/clan/info.html?siteid=&classid=&sid=")
}

func TestNativeClanIndexBadTransportAndCancellationDoNotReturnSuccess(t *testing.T) {
	for _, scenario := range []string{"nil-request", "nil-url", "wrong-path", "nil-context", "canceled", "host-empty", "host-crlf", "host-path", "host-user", "query-crlf", "query-null"} {
		t.Run(scenario, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://example.test"+NativeClanIndexPath+"?siteid=1&classid=2&sid=s", nil)
			ctx := context.Background()
			switch scenario {
			case "nil-request":
				r = nil
			case "nil-url":
				r.URL = nil
			case "wrong-path":
				r.URL.Path = "/clan/main.html"
			case "nil-context":
				ctx = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "host-empty":
				r.Host = ""
			case "host-crlf":
				r.Host = "example.test\r\nX-Injected: yes"
			case "host-path":
				r.Host = "example.test/other"
			case "host-user":
				r.Host = "name@example.test"
			case "query-crlf":
				r.URL.RawQuery = "action=webAdmin&classid=1%0D%0AX-Injected%3Ayes"
			case "query-null":
				r.URL.RawQuery = "action=webAdmin&classid=1%00"
			}
			result, err := (NativeClanIndexRedirectService{}).ResolveClanIndexPage(ctx, r)
			if err == nil || !reflect.DeepEqual(result, frontend.ClanPageResult{}) {
				t.Fatal("invalid redirect transport returned a success or partial result", err, result)
			}
		})
	}
}
