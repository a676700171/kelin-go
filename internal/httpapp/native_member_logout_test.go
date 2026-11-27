package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"

	"github.com/gin-gonic/gin"
)

// Fixed admission/persistence are test-only; real production wiring is separate.
type nativeLogoutFixture struct {
	page      NativeLogoutPage
	session   *ASPNETSession
	input     auth.NativeMemberLogoutInput
	result    auth.NativeMemberLogoutResult
	calls     int
	failure   error
	onApply   func()
	pageError error
}

type nativeLogoutIdentityFixture struct {
	record auth.NativeMemberIdentityRecord
}

func (f nativeLogoutIdentityFixture) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if site != f.record.SiteID || user != f.record.UserID {
		return nil, nil
	}
	r := f.record
	return &r, nil
}

func (f *nativeLogoutFixture) PrepareNativeLogoutPage(_ context.Context, _ *http.Request, _ legacy.RequestValues, session *ASPNETSession) (NativeLogoutPage, error) {
	f.session = session
	return f.page, f.pageError
}

func (f *nativeLogoutFixture) Apply(_ context.Context, input auth.NativeMemberLogoutInput) (auth.NativeMemberLogoutResult, error) {
	f.calls++
	f.input = input
	if f.onApply != nil {
		f.onApply()
	}
	return f.result, f.failure
}

func nativeLogoutTestService(t *testing.T) (NativeLogoutService, *nativeLogoutFixture) {
	t.Helper()
	digest := legacy.TextFromString("1111111111111111")
	token, err := legacy.EncodeSIDPayload("1000_8_01001_unused_" + digest.String())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := (auth.NativeMemberIdentityService{Store: nativeLogoutIdentityFixture{auth.NativeMemberIdentityRecord{
		SiteID: 1000, UserID: 1001, Password: legacy.TextFromString("secret"),
		ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: digest,
	}}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || verified.Member == nil {
		t.Fatalf("test identity: %v", err)
	}
	f := &nativeLogoutFixture{page: NativeLogoutPage{
		Context:  frontend.PageContext{SiteID: "1000", ClassID: "0", SID: token + "-5-0-0-0-320", SiteName: "Example", Lang: "0"},
		Identity: verified.Member, Access: NativeMemberLoginAllowed, Filter: legacy.NativeMemberInputFilter{HasSite: true},
	}, result: auth.NativeMemberLogoutResult{State: "complete", RetryForbidden: true,
		Receipts: []auth.NativeMemberLogoutReceipt{
			{Stage: auth.NativeMemberLogoutDeleteOnline, Attempted: true, Confirmed: true, Affected: 2},
			{Stage: auth.NativeMemberLogoutClearSID, Attempted: true, Confirmed: true, Affected: 1, SIDCleared: true},
		}}}
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) },
		func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"sid1": "old", "check_userid": "1001", "KL_LOGIN_IS_ADMIN01001": "old", "unrelated": "keep"} {
		if !session.SetString(key, value) {
			t.Fatal("test session setup")
		}
	}
	return NativeLogoutService{Pages: f, Persistence: f, Sessions: sessions}, f
}

func nativeLogoutRequest(method, query, body string) *http.Request {
	r := httptest.NewRequest(method, "http://example.test"+frontend.LogoutPath+"?"+query, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func TestNativeLogoutOnlyExactOKAfterAdmission(t *testing.T) {
	for _, tc := range []struct {
		name, method, query, body string
		applied                   bool
	}{
		{"confirmation", "GET", "", "", false},
		{"getOK", "GET", "isGO=OK", "", true},
		{"postOK", "POST", "", "isGO=OK", true},
		{"lowercase", "GET", "isGO=ok", "", false},
		{"whitespace", "GET", "isGO=+OK+", "", false},
		{"formWins", "POST", "isGO=OK", "isGO=no", false},
		{"formOK", "POST", "isGO=no", "isGO=OK", true},
		{"emptyFallsBack", "POST", "isGO=OK", "isGO=", true},
		{"queryDuplicate", "GET", "isGO=OK&isGO=OK", "", false},
		{"formDuplicate", "POST", "", "isGO=OK&isGO=OK", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeLogoutTestService(t)
			r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest(tc.method, tc.query, tc.body))
			if err != nil || (f.calls == 1) != tc.applied {
				t.Fatalf("wrong branch: result=%+v calls=%d err=%v", r, f.calls, err)
			}
			if tc.applied {
				if r.Status != 302 || r.RedirectURL != "/wapindex.html?siteid=1000" || !reflect.DeepEqual(r.View, frontend.LogoutView{}) {
					t.Fatalf("wrong logout redirect: %+v", r)
				}
			} else if r.Status != 200 || r.View.Outcome != frontend.LogoutForm || r.RedirectURL != "" || len(r.SetCookies) != 0 {
				t.Fatalf("confirmation mutated result: %+v", r)
			}
		})
	}
}

func TestNativeLogoutAnonymousDeniedAndPrincipalMismatchNeverWrite(t *testing.T) {
	t.Run("anonymous", func(t *testing.T) {
		s, f := nativeLogoutTestService(t)
		f.page.Identity = nil
		r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("GET", "isGO=OK&userid=9999&backurl=%2Fevil.html", ""))
		if err != nil || f.calls != 0 || r.Status != 302 {
			t.Fatalf("anonymous performed logout: %+v %v", r, err)
		}
		u, _ := url.Parse(r.RedirectURL)
		if u.Path != "/waplogin.html" || u.Query().Get("backurl") != "/waplogout.html?siteid=1000" || strings.Contains(r.RedirectURL, "isGO") {
			t.Fatalf("anonymous return auto-executes or trusts caller: %s", r.RedirectURL)
		}
	})
	t.Run("denied", func(t *testing.T) {
		s, f := nativeLogoutTestService(t)
		f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "Access denied"
		r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("GET", "isGO=OK", ""))
		if err != nil || f.calls != 0 || r.Status != 403 || r.View.Outcome != frontend.LogoutDenied || r.View.SID != "" {
			t.Fatalf("denial leaked member or wrote: %+v %v", r, err)
		}
	})
	for _, mutation := range []func(*nativeLogoutFixture){
		func(f *nativeLogoutFixture) { f.page.Context.SiteID = "9999" },
		func(f *nativeLogoutFixture) { f.page.Context.SID = "forged-5-0-0-0-320" },
		func(f *nativeLogoutFixture) { f.page.Context.ClassID = "-1" },
		func(f *nativeLogoutFixture) { f.page.Context.SiteName = "" },
	} {
		s, f := nativeLogoutTestService(t)
		mutation(f)
		r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("POST", "", "isGO=OK&userid=9999"))
		if err == nil || f.calls != 0 || !reflect.DeepEqual(r, frontend.LogoutResult{}) {
			t.Fatal("unverified principal wrote or returned cookies")
		}
	}
}

func TestNativeLogoutPersistenceBeforeCookieAndExactSessionCleanup(t *testing.T) {
	s, f := nativeLogoutTestService(t)
	f.onApply = func() {
		if value, _ := f.session.GetString("sid1"); value != "old" {
			t.Fatal("session was cleared before persistence")
		}
	}
	r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("POST", "userid=9999&backurl=%2Fevil.html", "isGO=OK"))
	if err != nil || f.calls != 1 || f.input.SiteID != 1000 || f.input.UserID != 1001 || f.input.SIDTimeOut.String() != "1111111111111111" {
		t.Fatalf("not admitted identity: %+v %v", f.input, err)
	}
	for _, key := range []string{"sid1", "check_userid", "KL_LOGIN_IS_ADMIN01001"} {
		value, ok := f.session.GetText(key)
		if !ok || len(value) != 0 || (key == "sid1") != (value != nil) {
			t.Fatalf("incorrect null/empty cleanup for %s: %#v %v", key, value, ok)
		}
	}
	if value, _ := f.session.GetString("unrelated"); value != "keep" {
		t.Fatal("unrelated session cleared")
	}
	if len(r.SetCookies) != 2 {
		t.Fatalf("wrong cookie count: %v", r.SetCookies)
	}
	for i, name := range []string{"sidexample", "GET01001"} {
		cookie, err := http.ParseSetCookie(r.SetCookies[i])
		if err != nil || cookie.Name != name || cookie.Value != "" || cookie.Path != "/" || cookie.Domain != "" || cookie.MaxAge != -1 || !cookie.Expires.Before(time.Now()) {
			t.Fatalf("wrong deletion scope: %+v %v", cookie, err)
		}
	}
}

func TestNativeLogoutIncompleteReceiptsAndSessionFailureNoHTTPResult(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*nativeLogoutFixture)
	}{
		{"deleteFailure", func(f *nativeLogoutFixture) {
			f.result.State = "unconfirmed"
			f.result.Receipts = f.result.Receipts[:1]
			f.failure = errors.New("private SQL failure")
		}},
		{"clearFailure", func(f *nativeLogoutFixture) {
			f.result.State = "partial"
			f.result.Partial = true
			f.result.Receipts[1].Confirmed = false
		}},
		{"fakeComplete", func(f *nativeLogoutFixture) { f.result.Receipts[1].SIDCleared = false }},
		{"onlineRemaining", func(f *nativeLogoutFixture) { f.result.Receipts[0].OnlineRemaining = 1 }},
		{"wrongOrder", func(f *nativeLogoutFixture) { slices.Reverse(f.result.Receipts) }},
		{"missingSession", func(f *nativeLogoutFixture) {
			f.onApply = func() {
				f.session.store.mu.Lock()
				delete(f.session.store.entries, f.session.ID())
				f.session.store.mu.Unlock()
			}
		}},
		{"replacedSession", func(f *nativeLogoutFixture) {
			f.onApply = func() {
				f.session.store.mu.Lock()
				f.session.store.entries[f.session.ID()] = &aspnetSessionEntry{values: map[string]legacy.Text{"sid1": legacy.TextFromString("new")}}
				f.session.store.mu.Unlock()
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeLogoutTestService(t)
			tc.mutate(f)
			r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("POST", "", "isGO=OK"))
			var detail *NativeLogoutError
			if !errors.As(err, &detail) || f.calls != 1 || !detail.RetryForbidden || detail.SessionChanged || !reflect.DeepEqual(r, frontend.LogoutResult{}) {
				t.Fatalf("partial result became success: %+v %#v", r, err)
			}
			if strings.Contains(err.Error(), "private SQL") {
				t.Fatal("error text exposes private persistence failure")
			}
		})
	}
}

func TestNativeLogoutFullPreflightBeforePersistence(t *testing.T) {
	for _, mutate := range []func(*nativeLogoutFixture){
		func(f *nativeLogoutFixture) {
			f.page.CustomLayout = &frontend.NativePageLayout{Template: "<script>bad()</script>"}
		},
		func(f *nativeLogoutFixture) { f.page.Context.Stylesheets = []string{"https://example.test/remote.css"} },
		func(f *nativeLogoutFixture) { f.page.SetCookies = []string{"bad\r\nInjected: true"} },
		func(f *nativeLogoutFixture) { f.pageError = errors.New("admission failure") },
	} {
		s, f := nativeLogoutTestService(t)
		mutate(f)
		r, err := s.LoadLogoutPage(context.Background(), nativeLogoutRequest("GET", "isGO=OK", ""))
		if err == nil || f.calls != 0 || !reflect.DeepEqual(r, frontend.LogoutResult{}) {
			t.Fatal("invalid presentation/cookie/admission attempted persistence")
		}
	}
}

func TestNativeLogoutCookieJarClearsPersistentOnlyOwnScopes(t *testing.T) {
	s, f := nativeLogoutTestService(t)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	front, err := frontend.NewLogoutFrontend(s)
	if err != nil || front.RegisterNativeRoutes(router) != nil {
		t.Fatal("native logout registration")
	}
	request := nativeLogoutRequest("POST", "", "isGO=OK")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 302 || f.calls != 1 || response.Header().Get("Location") != "/wapindex.html?siteid=1000" {
		t.Fatalf("native frontend did not redirect: %d %s", response.Code, response.Body.String())
	}
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse("http://example.test/myfile.html")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "sidexample", Value: "persistent", Path: "/", Expires: time.Now().AddDate(1, 0, 0)},
		{Name: "GET01001", Value: "password-grant", Path: "/", Expires: time.Now().Add(time.Hour)},
		{Name: "GUID", Value: "preserve", Path: "/"},
		{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24), Path: "/"},
	})
	jar.SetCookies(u, response.Result().Cookies())
	got := map[string]string{}
	for _, cookie := range jar.Cookies(u) {
		got[cookie.Name] = cookie.Value
	}
	if !reflect.DeepEqual(got, map[string]string{"GUID": "preserve", ASPNETSessionCookieName: strings.Repeat("c", 24)}) {
		t.Fatalf("persistent browser scopes not cleared exactly: %v", got)
	}
}

func TestNativeLogoutLocal8080ClearsTheSameValidatedSIDScope(t *testing.T) {
	for _, host := range []string{"localhost:8080", "127.0.0.1:8080"} {
		t.Run(host, func(t *testing.T) {
			service, fixture := nativeLogoutTestService(t)
			gin.SetMode(gin.TestMode)
			router := gin.New()
			front, err := frontend.NewLogoutFrontend(service)
			if err != nil || front.RegisterNativeRoutes(router) != nil {
				t.Fatal("native local logout registration", err)
			}
			request := nativeLogoutRequest(http.MethodPost, "", "isGO=OK")
			request.Host, request.URL.Host = host, host
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusFound || fixture.calls != 1 || response.Header().Get("Location") != "/wapindex.html?siteid=1000" {
				t.Fatal("local logout did not complete the controlled persistence flow", response.Code, fixture.calls, response.Body.String())
			}
			name, err := nativeMemberSIDCookieName(host)
			if err != nil {
				t.Fatal(err)
			}
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			target, err := url.Parse("http://" + host + frontend.MyFilePath)
			if err != nil {
				t.Fatal(err)
			}
			jar.SetCookies(target, []*http.Cookie{
				{Name: name, Value: "original-persistent-sid", Path: "/", Expires: time.Now().Add(time.Hour)},
				{Name: "GET01001", Value: "password-grant", Path: "/", Expires: time.Now().Add(time.Hour)},
				{Name: "GUID", Value: "preserve", Path: "/"},
				{Name: "sidunrelated", Value: "other-scope", Path: "/"},
				{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24), Path: "/"},
			})
			jar.SetCookies(target, response.Result().Cookies())
			remaining := map[string]string{}
			for _, cookie := range jar.Cookies(target) {
				remaining[cookie.Name] = cookie.Value
			}
			if !reflect.DeepEqual(remaining, map[string]string{"GUID": "preserve", "sidunrelated": "other-scope", ASPNETSessionCookieName: strings.Repeat("c", 24)}) {
				t.Fatal("local login and logout SID scopes differ or unrelated cookies were cleared", remaining)
			}
		})
	}
}

func TestNativeLogoutInvalidHostCookieScopeFailsBeforePersistence(t *testing.T) {
	service, fixture := nativeLogoutTestService(t)
	request := nativeLogoutRequest(http.MethodPost, "", "isGO=OK")
	request.Host, request.URL.Host = "[::1]:8080", "[::1]:8080"
	result, err := service.LoadLogoutPage(context.Background(), request)
	if !errors.Is(err, ErrNativeLogoutDependencies) || fixture.calls != 0 || !reflect.DeepEqual(result, frontend.LogoutResult{}) {
		t.Fatal("invalid cookie authority reached logout persistence", result, fixture.calls, err)
	}
}
