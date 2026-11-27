package httpapp

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func globalForumPageSizeSettings(t *testing.T, mode string, source *legacy.AppSettings) *legacy.AppSettings {
	t.Helper()
	values := map[string]*string{"KL_Cookies_Login": &mode}
	if source != nil {
		for _, name := range []string{"KL_In", "KL_Filter_All", "KL_CHECKCODE", "KL_WAPAdmin_NeedPassWord"} {
			value, err := source.Value(legacy.TextFromString(name))
			if err != nil {
				t.Fatal(err)
			}
			if value != nil {
				text := value.String()
				values[name] = &text
			}
		}
	}
	settings, err := legacy.NewAppSettings(values)
	if err != nil || settings == nil {
		t.Fatal("fixture settings unavailable", err)
	}
	return settings
}

func globalForumPageSizeSession(t *testing.T) *ASPNETSession {
	t.Helper()
	store, err := NewASPNETSessionStore(time.Minute, func() time.Time { return time.Unix(100, 0) }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestNativeAdminGlobalForumPageSizeModeGetterUsesActualSettings(t *testing.T) {
	for _, test := range []struct {
		name, mode, cookie, cached string
		want                       int
	}{
		{"mode1-cookie-wins", "1", "Cache:PageSize=50", "25", 50},
		{"mode1-missing-does-not-fall-back", "1", "", "25", 15},
		{"mode0-session-wins", "0", "Cache:PageSize=50", "25", 25},
		{"other-mode-session", "5", "Cache:PageSize=50", "25", 25},
		{"exact-mode-comparison", "1 ", "Cache:PageSize=50", "25", 25},
		{"missing-mode-session", "", "Cache:PageSize=50", "25", 25},
		{"mode0-default", "0", "Cache:PageSize=50", "", 15},
		{"mode1-ignores-invalid-session", "1", "Cache:PageSize=50", "not-a-number", 50},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := globalForumPageSizeSession(t)
			unlock := session.LockRequest()
			defer unlock()
			if !session.SetString(nativeAdminGlobalForumPageSizeKey, test.cached) {
				t.Fatal("fixture session")
			}
			request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/forum.html", nil)
			request.Header.Set("Cookie", test.cookie)
			size, err := nativeAdminGlobalForumPageSizeGet(globalForumPageSizeSettings(t, test.mode, nil), request, session)
			if err != nil || size != test.want {
				t.Fatal("wrong preference source", size, err)
			}
			if value, _ := session.GetString(nativeAdminGlobalForumPageSizeKey); value != test.cached {
				t.Fatal("getter mutated cache")
			}
		})
	}
}

func TestNativeAdminGlobalForumPageSizeRawRequestParserRetainsColonAndFirstCookie(t *testing.T) {
	request, err := http.ReadRequest(bufio.NewReader(strings.NewReader("GET /admin/forum.html HTTP/1.1\r\nHost: fixture.test\r\nCookie: cache:pagesize=50; Cache:PageSize=60\r\nCookie: Cache:PageSize=70\r\n\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	defer request.Body.Close()
	session := globalForumPageSizeSession(t)
	unlock := session.LockRequest()
	defer unlock()
	size, err := nativeAdminGlobalForumPageSizeGet(globalForumPageSizeSettings(t, "1", nil), request, session)
	if err != nil || size != 50 {
		t.Fatal("colon/multiple-header/first-container parser changed", size, err)
	}
	if err := (&http.Cookie{Name: nativeAdminGlobalForumPageSizeKey, Value: "50"}).Valid(); err == nil {
		t.Fatal("recheck toolchain cookie-name restriction before changing raw adapter")
	}
}

func TestNativeAdminGlobalForumPageSizeInvalidPresentCookieCannotFallBack(t *testing.T) {
	settings := globalForumPageSizeSettings(t, "1", nil)
	session := globalForumPageSizeSession(t)
	unlock := session.LockRequest()
	defer unlock()
	if !session.SetString(nativeAdminGlobalForumPageSizeKey, "25") {
		t.Fatal("fixture session")
	}
	for _, value := range []string{"", "zero", "0", "-1", "2147483648", "50&60", "n=50", "50=60", "%35%30", "\"50\""} {
		request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/forum.html", nil)
		request.Header.Set("Cookie", nativeAdminGlobalForumPageSizeKey+"="+value)
		if size, err := nativeAdminGlobalForumPageSizeGet(settings, request, session); size != 0 || !errors.Is(err, ErrNativeAdminGlobalForumInput) {
			t.Fatal("invalid present cookie became default/session", size, err)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/forum.html", nil)
	request.Header.Set("Cookie", nativeAdminGlobalForumPageSizeKey)
	if _, err := nativeAdminGlobalForumPageSizeGet(settings, request, session); !errors.Is(err, ErrNativeAdminGlobalForumInput) {
		t.Fatal("bare cookie became missing default", err)
	}
}

func TestNativeAdminGlobalForumPageSizeSetterWritesOnlyDisplayCookieAndSession(t *testing.T) {
	for _, mode := range []string{"0", "1", "5", "1 "} {
		t.Run(mode, func(t *testing.T) {
			session := globalForumPageSizeSession(t)
			unlock := session.LockRequest()
			defer unlock()
			response := Response{Status: http.StatusOK, Header: http.Header{"Set-Cookie": {"Fixture-Unchanged=1; path=/"}}, Body: []byte("fixture-only")}
			settings := globalForumPageSizeSettings(t, mode, nil)
			if err := nativeAdminGlobalForumPageSizeSet(settings, session, &response, 2147483647); err != nil {
				t.Fatal(err)
			}
			want := []string{"Fixture-Unchanged=1; path=/"}
			if mode == "1" {
				want = append(want, "Cache:PageSize=2147483647; path=/")
			}
			if !reflect.DeepEqual(response.Header.Values("Set-Cookie"), want) || string(response.Body) != "fixture-only" || response.Status != http.StatusOK {
				t.Fatal("setter replaced unrelated response state")
			}
			if value, _ := session.GetString(nativeAdminGlobalForumPageSizeKey); value != "2147483647" {
				t.Fatal("setter did not update same Session")
			}
			recorder := httptest.NewRecorder()
			for _, value := range response.Header.Values("Set-Cookie") {
				recorder.Header().Add("Set-Cookie", value)
			}
			recorder.WriteHeader(response.Status)
			if !reflect.DeepEqual(recorder.Result().Header.Values("Set-Cookie"), want) {
				t.Fatal("raw response writer lost original colon-bearing header")
			}
		})
	}
}

func TestNativeAdminGlobalForumPageSizeSetterValidatesBeforeMutation(t *testing.T) {
	session := globalForumPageSizeSession(t)
	unlock := session.LockRequest()
	defer unlock()
	if !session.SetString(nativeAdminGlobalForumPageSizeKey, "25") {
		t.Fatal("fixture session")
	}
	settings := globalForumPageSizeSettings(t, "1", nil)
	invalid := []int{0, -1}
	if strconv.IntSize == 64 {
		overflow := int64(2147483648)
		invalid = append(invalid, int(overflow))
	}
	for _, size := range invalid {
		response := Response{Header: make(http.Header)}
		if err := nativeAdminGlobalForumPageSizeSet(settings, session, &response, size); !errors.Is(err, ErrNativeAdminGlobalForumInput) || len(response.Header) != 0 {
			t.Fatal("invalid setter mutated response", err)
		}
		if value, _ := session.GetString(nativeAdminGlobalForumPageSizeKey); value != "25" {
			t.Fatal("invalid setter mutated Session")
		}
	}
	response := Response{Header: make(http.Header)}
	if err := nativeAdminGlobalForumPageSizeSet(nil, session, &response, 50); err == nil || len(response.Header) != 0 {
		t.Fatal("missing actual settings defaulted to ready", err)
	}
	if err := nativeAdminGlobalForumPageSizeSet(settings, session, nil, 50); err == nil {
		t.Fatal("missing response defaulted to ready")
	}
	if err := nativeAdminGlobalForumPageSizeSet(settings, session, &Response{}, 50); err == nil {
		t.Fatal("missing response header defaulted to ready")
	}
}

func TestNativeAdminGlobalForumPageSizeGetterRequiresActualAdapters(t *testing.T) {
	settings := globalForumPageSizeSettings(t, "1", nil)
	session := globalForumPageSizeSession(t)
	request := httptest.NewRequest(http.MethodGet, "http://fixture.test/admin/forum.html", nil)
	for _, test := range []struct {
		settings *legacy.AppSettings
		request  *http.Request
		session  *ASPNETSession
	}{{nil, request, session}, {settings, nil, session}, {settings, request, nil}, {settings, request, &ASPNETSession{}}} {
		if size, err := nativeAdminGlobalForumPageSizeGet(test.settings, test.request, test.session); size != 0 || err == nil {
			t.Fatal("missing actual adapter admitted preference", size, err)
		}
	}
}

func TestNativeAdminGlobalForumPageMode1UsesCookieWithoutReplacingAuthority(t *testing.T) {
	for _, condition := range []string{"admitted", "missing-cookie", "no-management-cookie", "no-proof", "wrong-role"} {
		t.Run(condition, func(t *testing.T) {
			calls := 0
			var selected int
			role := "00"
			if condition == "wrong-role" {
				role = "01"
			}
			s, reads, old, _, session := globalForumPageTestService(t, role, globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
				calls++
				selected = f.PageSize
				return globalForumBinderPage(f), nil
			}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
			reads.dependencies.Settings = globalForumPageSizeSettings(t, "1", reads.dependencies.Settings)
			unlock := session.LockRequest()
			if !session.SetString(nativeAdminGlobalForumPageSizeKey, "25") {
				t.Fatal("fixture session")
			}
			if condition == "no-proof" {
				nativeAdminClearLoginProof(session)
			}
			unlock()
			request := nativeAdminReadsRequest("/admin/forum.html", session, condition != "no-management-cookie")
			if condition != "missing-cookie" {
				request.Header.Add("Cookie", "Cache:PageSize=50")
			}
			response, err := s.Handle(context.Background(), request)
			if err != nil || len(old.events) != 0 {
				t.Fatal("mode1 replaced real native path", err)
			}
			switch condition {
			case "admitted", "missing-cookie":
				want := 50
				if condition == "missing-cookie" {
					want = 15
				}
				if calls != 1 || selected != want || response.Status != http.StatusOK || !reflect.DeepEqual(response.Header.Values("Set-Cookie"), []string{"Cache:PageSize=" + strconv.Itoa(want) + "; path=/"}) {
					t.Fatal("mode1 actual getter/setter not connected", calls, selected, response.Status)
				}
			case "no-proof":
				if calls != 0 || response.Status != http.StatusFound || response.Header.Get("Location") != "/admin/login.html" {
					t.Fatal("display cookie supplied completed login")
				}
			case "wrong-role":
				if calls != 0 || response.Status != http.StatusForbidden {
					t.Fatal("display cookie supplied global00 role")
				}
			case "no-management-cookie":
				if calls != 0 || response.Status != http.StatusOK || reflect.DeepEqual(response.Body, []byte("fixture-only")) || len(response.Header.Values("Set-Cookie")) != 0 {
					t.Fatal("display cookie supplied management admission")
				}
			}
		})
	}
}

func TestNativeAdminGlobalForumPageMode1BlankGoCannotUseCookieOrQueryFallback(t *testing.T) {
	calls := 0
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	reads.dependencies.Settings = globalForumPageSizeSettings(t, "1", reads.dependencies.Settings)
	unlock := session.LockRequest()
	page := &adminPageContext{session: session}
	if err := nativeAdminGlobalForumBindTokens(page); err != nil {
		t.Fatal(err)
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil || !session.SetString(nativeAdminGlobalForumPageSizeKey, "25") {
		t.Fatal("fixture state", err)
	}
	unlock()
	for _, blank := range []string{"", " "} {
		for _, field := range []string{"tb_page", "tb_pagecount"} {
			form := url.Values{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {"200"}}
			form.Set(field, blank)
			request := globalForumPageTestPOST(session, form, true)
			request.URL.RawQuery = "page=3&pagesize=500"
			request.Header.Add("Cookie", "Cache:PageSize=50")
			response, err := s.Handle(context.Background(), request)
			if err != nil || response.Status != http.StatusBadRequest || calls != 0 || len(response.Header.Values("Set-Cookie")) != 0 {
				t.Fatal("blank Go used cookie/query fallback", field, response.Status, err, calls)
			}
			if value, _ := session.GetString(nativeAdminGlobalForumPageSizeKey); value != "25" {
				t.Fatal("blank Go updated cache")
			}
		}
	}
}

func TestNativeAdminGlobalForumPageMode1BinderUsesBoundActualRequest(t *testing.T) {
	var selected int
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		selected = f.PageSize
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	reads.dependencies.Settings = globalForumPageSizeSettings(t, "1", reads.dependencies.Settings)
	factory, err := s.ReviewBinderFactory()
	if err != nil {
		t.Fatal(err)
	}
	values := legacy.RequestValues{Form: globalForumTestValues("CommandType", "Check")}
	request := globalForumPageTestPOST(session, nil, true)
	request.Header.Add("Cookie", "Cache:PageSize=50")
	bound := &nativeAdminGlobalForumRequest{service: s, page: &adminPageContext{session: session, values: values}, request: request}
	ctx := context.WithValue(context.Background(), nativeAdminGlobalForumRequestKey{}, bound)
	events := []string{}
	authority := &globalForumBinderAuthority{role: "00", events: &events}
	unlock := session.LockRequest()
	defer unlock()
	binder, err := factory(ctx, values, auth.NativeAdminForumReviewRequest{Command: "check"}, authority)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binder.BindNativeAdminForumReview(ctx); err != nil || selected != 50 {
		t.Fatal("binder lost actual request cache source", selected, err)
	}
}

func TestNativeAdminGlobalForumPageMode1GoKeepsCacheBeforeFailedListAndNoPartialResponse(t *testing.T) {
	for _, failure := range []string{"provider", "presenter"} {
		t.Run(failure, func(t *testing.T) {
			calls := 0
			var selected int
			s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
				calls++
				selected = f.PageSize
				if failure == "provider" {
					return repository.NativeAdminGlobalForumPage{}, errors.New("fixture list failure")
				}
				return globalForumBinderPage(f), nil
			}), func(NativeAdminGlobalForumPresentation) (string, error) {
				return "partial-private-page", errors.New("fixture presenter failure")
			})
			reads.dependencies.Settings = globalForumPageSizeSettings(t, "1", reads.dependencies.Settings)
			unlock := session.LockRequest()
			page := &adminPageContext{session: session}
			if err := nativeAdminGlobalForumBindTokens(page); err != nil {
				t.Fatal(err)
			}
			token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
			if err != nil {
				t.Fatal(err)
			}
			unlock()
			request := globalForumPageTestPOST(session, url.Values{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {"200"}}, true)
			request.Header.Add("Cookie", "Cache:PageSize=50")
			response, err := s.Handle(context.Background(), request)
			if err == nil || !reflect.DeepEqual(response, Response{}) || calls != 1 || selected != 200 {
				t.Fatal("failed request leaked staged response or ignored actual Go", err, calls, selected)
			}
			if value, _ := session.GetString(nativeAdminGlobalForumPageSizeKey); value != "200" {
				t.Fatal("failed List rolled back Go cache")
			}
		})
	}
}
