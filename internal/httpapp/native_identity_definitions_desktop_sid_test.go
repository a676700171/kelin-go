package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Ordinary in-process composition tests: the real page resolver, verifier,
// business and presenter run against existing repository/effects fixtures.
func nativeDesktopIdentityService(t *testing.T, role string) (NativeIdentityDefinitionsService, *nativePageFixture, *nativeEditorRoutesFixture, *ASPNETSession, *nativeCommonTestStore) {
	t.Helper()
	pages, profile, sessions, session := nativePageTestSource(t)
	profile.profile.ManagerLevel = role
	profile.envelope.member.ManagerLevel = legacy.TextFromString(role)
	pages.Requests.Deployment = &auth.NativeMemberSiteDeployment{Version: "2", SiteID: "1000"}
	_, store, _ := nativeEditorRoutesTestBusiness(t, role)
	common := &nativeCommonTestStore{}
	pages.Prelude = nativeCommonTestPrelude(common)
	installed := map[string]bool{
		frontend.IdentityDefinitionsPath: true, frontend.IdentityDefinitionsModifyPath: true,
		frontend.IdentityDefinitionsDeletePath: true, frontend.IdentityDefinitionsColorPath: true,
		frontend.HomepagePath: true, "/admin/site-settings.html": true,
		NativeGroupInfoPath: true, frontend.GroupViewPermissionPath: true,
	}
	service := NativeIdentityDefinitionsService{Pages: pages, Sessions: sessions, Store: store,
		Gate:       auth.NativeMemberPasswordGate{CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}, Now: func() (time.Time, error) { return profile.envelope.clock, nil }},
		Upload:     *nativeIdentityBusinessUploadSteps(store),
		Navigation: NativeIdentityDefinitionsNavigation{LegacyAdminPath: "admin", AdminReturnPath: "/admin/site-settings.html", Installed: func(_ context.Context, path string) (bool, error) { return installed[path], nil }},
		ShowImg:    func(raw string) (string, *frontend.BookViewImage, error) { return strings.Split(raw, "#")[0], nil, nil },
	}
	return service, profile, store, session, common
}

func nativeDesktopIdentityGET(t *testing.T, session *ASPNETSession, sid string) *http.Request {
	t.Helper()
	query := url.Values{"siteid": {"1000"}, "classid": {"0"}, "systype": {"card"}, "sid": {sid}}
	r := httptest.NewRequest(http.MethodGet, "http://example.test"+frontend.IdentityDefinitionsPath+"?"+query.Encode(), nil)
	r.RemoteAddr = "198.51.100.7:3210"
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	return r
}

func nativeDesktopIdentityApplyCookies(t *testing.T, r *http.Request, cookies map[string]*http.Cookie, lines []string) {
	t.Helper()
	for _, line := range lines {
		cookie, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatal(err)
		}
		cookies[cookie.Name] = cookie
	}
	for _, cookie := range cookies {
		r.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
}

func nativeDesktopIdentityBodyHasSID(body, token string) bool {
	if token == "" || strings.Contains(body, token) {
		return true
	}
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return true
	}
	var walk func(*html.Node) bool
	walk = func(node *html.Node) bool {
		for _, attribute := range node.Attr {
			if attribute.Key == "name" && strings.EqualFold(attribute.Val, "sid") {
				return true
			}
			switch attribute.Key {
			case "href", "action", "src", "formaction":
				u, err := url.Parse(attribute.Val)
				if err != nil {
					return true
				}
				query, err := url.ParseQuery(u.RawQuery)
				if err != nil {
					return true
				}
				for key := range query {
					if strings.EqualFold(key, "sid") {
						return true
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if walk(child) {
				return true
			}
		}
		return false
	}
	return walk(root)
}

func nativeDesktopIdentityRenderClean(t *testing.T, result frontend.IdentityDefinitionsResult, token string) string {
	t.Helper()
	var body bytes.Buffer
	if err := frontend.RenderIdentityDefinitions(&body, result.View); err != nil {
		t.Fatal(err)
	}
	if nativeDesktopIdentityBodyHasSID(body.String(), token) {
		t.Fatal("native identity body or downstream URL leaked SID")
	}
	return body.String()
}

func TestNativeIdentityDesktopPrivacyChecksExactSIDKeys(t *testing.T) {
	for _, scenario := range []struct {
		name, body string
		private    bool
	}{
		{"classid", `<a href="/bbs/smalltypelist.html?classid=0&amp;siteid=1000">List</a>`, false},
		{"clean form", `<form action="/bbs/smalltypelist.html"><input name="classid" value="0"></form>`, false},
		{"empty SID", `<a href="/bbs/smalltypelist.html?sid=&amp;classid=0">List</a>`, true},
		{"uppercase SID", `<a href="/bbs/smalltypelist.html?SID=other">List</a>`, true},
		{"encoded SID key", `<form action="/bbs/smalltypelist.html?%73id=other"></form>`, true},
		{"SID input", `<input name="SID" value="">`, true},
		{"literal token", `<div>sensitive-fixture-token</div>`, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if nativeDesktopIdentityBodyHasSID(scenario.body, "sensitive-fixture-token") != scenario.private {
				t.Fatal("privacy check confused a query key with a substring")
			}
		})
	}
}

func TestNativeIdentityDesktopAdminOnlyGETCookiePasswordPOSTList(t *testing.T) {
	for _, role := range []string{"00", "01"} {
		t.Run(role, func(t *testing.T) {
			service, profile, store, session, _ := nativeDesktopIdentityService(t, role)
			token := nativeEnvelopeToken(t, "1000")
			originalSID := token + "-2-0-0-0-320"
			session.SetString("Cache:SID", originalSID)
			session.SetString("sid1", "untrusted-history-not-an-identity")
			request := nativeDesktopIdentityGET(t, session, originalSID)
			beforeCookie, beforeURL := request.Header.Get("Cookie"), request.URL.String()
			if _, err := request.Cookie("sidexample"); !errors.Is(err, http.ErrNoCookie) {
				t.Fatal("fixture is not admin-only")
			}
			prompt, err := service.LoadIdentityDefinitionsPage(context.Background(), request)
			if err != nil || prompt.Status != http.StatusOK || prompt.View.Outcome != frontend.IdentityDefinitionsPasswordRequired || prompt.View.PasswordPrompt == nil ||
				profile.profileReads != 1 || len(profile.envelope.siteReads) != 1 || len(profile.envelope.identityReads) != 1 || len(store.trace) != 0 {
				t.Fatal("original desktop GET did not reach actual independent password gate exactly once", err, profile.profileReads, store.trace)
			}
			if request.Header.Get("Cookie") != beforeCookie || request.URL.String() != beforeURL {
				t.Fatal("consumer rewrote incoming request")
			}
			nativeDesktopIdentityRenderClean(t, prompt, token)
			cookies := map[string]*http.Cookie{ASPNETSessionCookieName: {Name: ASPNETSessionCookieName, Value: session.ID()}}
			form := url.Values{}
			for _, hidden := range prompt.View.PasswordPrompt.HiddenFields {
				form.Add(hidden.Name, hidden.Value)
			}
			if form.Get("csrf") == "" || form.Get("sid") != "" || prompt.View.PasswordPrompt.ActionURL != frontend.IdentityDefinitionsPath {
				t.Fatal("password continuation is not the original clean form")
			}
			form.Set("needpassword", "wrong-password")
			post := httptest.NewRequest(http.MethodPost, "http://example.test"+prompt.View.PasswordPrompt.ActionURL, strings.NewReader(form.Encode()))
			post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			post.RemoteAddr = request.RemoteAddr
			nativeDesktopIdentityApplyCookies(t, post, cookies, prompt.SetCookies)
			if cookie := cookies["sidexample"]; cookie == nil || cookie.Value != originalSID || cookie.Path != "/" {
				t.Fatal("original resolver did not issue continuation SID cookie")
			}
			rejected, err := service.SubmitIdentityDefinitionsPage(context.Background(), post)
			if err != nil || rejected.View.Outcome != frontend.IdentityDefinitionsPasswordRejected || len(store.trace) != 0 || profile.profileReads != 2 {
				t.Fatal("wrong password bypassed original gate", err, store.trace)
			}
			nativeDesktopIdentityRenderClean(t, rejected, token)
			form.Set("needpassword", "secret")
			post = httptest.NewRequest(http.MethodPost, "http://example.test"+prompt.View.PasswordPrompt.ActionURL, strings.NewReader(form.Encode()))
			post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			post.RemoteAddr = request.RemoteAddr
			nativeDesktopIdentityApplyCookies(t, post, cookies, rejected.SetCookies)
			cookieBefore := post.Header.Get("Cookie")
			var observed NativeAdminUserEditorRouteResult
			service.Observe = func(result NativeAdminUserEditorRouteResult, _ error) { observed = result }
			ready, err := service.SubmitIdentityDefinitionsPage(context.Background(), post)
			if err != nil || ready.Status != http.StatusOK || ready.View.Outcome != frontend.IdentityDefinitionsReady || ready.View.List == nil || len(ready.View.List.Rows) != 1 ||
				observed.PasswordGate.Outcome != auth.NativeMemberPasswordGranted || observed.WriteStarted || !slices.Equal(store.trace, []string{"list", "info"}) ||
				profile.profileReads != 3 || len(profile.envelope.siteReads) != 3 || len(profile.envelope.identityReads) != 3 {
				t.Fatal("clean password POST did not reach actual list once without member login", err, store.trace)
			}
			if post.URL.RawQuery != "" || form.Get("sid") != "" || post.Header.Get("Cookie") != cookieBefore {
				t.Fatal("POST continuation invented SID transport")
			}
			nativeDesktopIdentityRenderClean(t, ready, token)
			if got, _ := session.GetString("Cache:SID"); got != originalSID {
				t.Fatal("original admin session SID changed")
			}
			if got, _ := session.GetString("sid1"); got != "untrusted-history-not-an-identity" {
				t.Fatal("historical SID became new identity state")
			}
			session.store.mu.Lock()
			defer session.store.mu.Unlock()
			for key, value := range session.entry.values {
				if key != aspnetSessionASCIIKey("Cache:SID") && strings.Contains(value.String(), token) {
					t.Fatal("new session state leaked SID")
				}
			}
		})
	}
}

func TestNativeIdentityDesktopOriginalGETKeepsOneCommonEffectsSequence(t *testing.T) {
	service, profile, store, session, common := nativeDesktopIdentityService(t, "00")
	profile.envelope.site.Version = nativeMedalVersion().String()
	profile.profile.Money, profile.profile.Expr = 11, 11
	profile.profile.MoneyName = "old"
	service.Gate.PasswordPromptDisabled = legacy.TextFromString("1")
	nonces := 0
	service.Pages.Nonce = func() (int, error) { nonces++; return 5001, nil }
	request := nativeDesktopIdentityGET(t, session, nativeEnvelopeToken(t, "1000")+"-2-0-0-0-320")
	result, err := service.LoadIdentityDefinitionsPage(context.Background(), request)
	if err != nil || result.View.Outcome != frontend.IdentityDefinitionsReady || nonces != 1 || profile.profileReads != 1 ||
		!slices.Equal(common.stages, []string{"money-medal", "experience-medal"}) || !slices.Equal(store.trace, []string{"list", "info"}) {
		t.Fatal("desktop consumer skipped or repeated existing resolve/common effects", err, common.stages, nonces, store.trace)
	}
}

func TestNativeIdentityDesktopNarrowShapeRejectsSIDBeforePageReads(t *testing.T) {
	token := nativeEnvelopeToken(t, "1000") + "-2-0-0-0-320"
	for _, scenario := range []string{"post-query", "post-form", "modify", "delete", "color", "extra", "duplicate", "case", "site-leading-zero", "class", "type", "empty"} {
		t.Run(scenario, func(t *testing.T) {
			service, profile, store, session, common := nativeDesktopIdentityService(t, "00")
			r := nativeDesktopIdentityGET(t, session, token)
			q := r.URL.Query()
			switch scenario {
			case "post-query":
				r.Method = http.MethodPost
			case "post-form":
				r.Method = http.MethodPost
				q.Del("sid")
				body := url.Values{"sid": {token}}.Encode()
				r.Body = http.NoBody
				r = httptest.NewRequest(http.MethodPost, "http://example.test"+frontend.IdentityDefinitionsPath+"?"+q.Encode(), strings.NewReader(body))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			case "modify":
				r.URL.Path = frontend.IdentityDefinitionsModifyPath
			case "delete":
				r.URL.Path = frontend.IdentityDefinitionsDeletePath
			case "color":
				r.URL.Path = frontend.IdentityDefinitionsColorPath
			case "extra":
				q.Set("action", "goadd")
			case "duplicate":
				q.Add("sid", token)
			case "case":
				q.Del("sid")
				q.Set("SID", token)
			case "site-leading-zero":
				q.Set("siteid", "01000")
			case "class":
				q.Set("classid", "9")
			case "type":
				q.Set("systype", "other")
			case "empty":
				q.Set("sid", "")
			}
			r.URL.RawQuery = q.Encode()
			var err error
			if r.Method == http.MethodPost {
				_, err = service.SubmitIdentityDefinitionsPage(context.Background(), r)
			} else {
				_, err = service.LoadIdentityDefinitionsPage(context.Background(), r)
			}
			if !errors.Is(err, ErrNativeAdminUserEditorRoutesDenied) || profile.profileReads != 0 || len(profile.envelope.siteReads) != 0 || len(store.trace) != 0 || len(common.stages) != 0 {
				t.Fatal("SID exception expanded beyond exact desktop list GET", err, store.trace)
			}
		})
	}
}

func TestNativeIdentityDesktopWrongSIDSiteAndMemberNeverReachList(t *testing.T) {
	for _, scenario := range []string{"wrong-site", "expired", "locked", "ordinary-role", "arbitrary-display-suffix", "invalid-token"} {
		t.Run(scenario, func(t *testing.T) {
			service, profile, store, session, _ := nativeDesktopIdentityService(t, "00")
			service.Gate.PasswordPromptDisabled = legacy.TextFromString("1")
			token := nativeEnvelopeToken(t, "1000")
			sid := token + "-2-0-0-0-320"
			switch scenario {
			case "expired":
				profile.envelope.member.SIDTimeOut = legacy.Text{}
			case "locked":
				profile.envelope.member.LockUser = 1
			case "ordinary-role":
				profile.envelope.member.ManagerLevel = legacy.TextFromString("02")
				profile.profile.ManagerLevel = "02"
			case "arbitrary-display-suffix":
				sid = token + "-2-0-0-0-321"
			case "invalid-token":
				sid = "invalid-token"
			}
			r := nativeDesktopIdentityGET(t, session, sid)
			if scenario == "wrong-site" {
				q := r.URL.Query()
				q.Set("siteid", "2000")
				r.URL.RawQuery = q.Encode()
			}
			result, err := service.LoadIdentityDefinitionsPage(context.Background(), r)
			if err == nil && (result.Status != http.StatusForbidden || result.View.Outcome != frontend.IdentityDefinitionsDenied) || len(store.trace) != 0 {
				t.Fatal("wrong identity/suffix/site reached list", err, result.Status, store.trace)
			}
			if err == nil {
				nativeDesktopIdentityRenderClean(t, result, token)
			}
			if scenario == "expired" || scenario == "locked" {
				if err != nil || profile.profileReads != 0 {
					t.Fatal("original identity rejection changed", err)
				}
				cleared := false
				for _, line := range result.SetCookies {
					c, e := http.ParseSetCookie(line)
					if e == nil && c.Name == "sidexample" && c.Value == "" {
						cleared = true
					}
				}
				if !cleared {
					t.Fatal("consumer dropped original denied SID-clear cookie")
				}
			}
		})
	}
}

func TestNativeIdentityDesktopInputDeepCopiesVerifierAndBusinessValues(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://example.test"+frontend.IdentityDefinitionsPath+"?siteid=1000&classid=0&systype=card&sid=original", nil)
	values := nativeEnvelopeValues(t, r.URL.RawQuery, "")
	f := &nativeIdentityDefinitionsFrame{values: values}
	if err := nativeIdentityDefinitionsDesktopReadInput(r, f); err != nil {
		t.Fatal(err)
	}
	if f.desktopRead == nil || f.values.Query.Get("sid") != nil || f.desktopRead.resolverValues.Query.Get("sid").String() != "original" || len(f.values.Query) != 3 {
		t.Fatal("verifier/business inputs were not separated")
	}
	if err := nativeAdminUserEditorRouteScalarInput(f.values); err != nil {
		t.Fatal("normalized business input fails original scalar", err)
	}
	if !errors.Is(nativeAdminUserEditorRouteScalarInput(f.desktopRead.resolverValues), ErrNativeAdminUserEditorRoutesDenied) {
		t.Fatal("shared scalar was relaxed")
	}
	before := f.desktopRead.resolverValues.Query.Get("siteid").String()
	values.Query.Get("siteid")[0] = '9'
	f.values.Query.Get("siteid")[0] = '8'
	if f.desktopRead.resolverValues.Query.Get("siteid").String() != before {
		t.Fatal("resolver input aliases original/business buffers")
	}
}

func TestNativeIdentityDesktopWithoutSIDPreservesExistingInput(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "http://example.test"+frontend.IdentityDefinitionsPath+"?siteid=1000", nil)
	values := nativeEnvelopeValues(t, r.URL.RawQuery, "csrf=existing&action=goadd")
	f := &nativeIdentityDefinitionsFrame{values: values}
	if err := nativeIdentityDefinitionsDesktopReadInput(r, f); err != nil || f.desktopRead != nil || !reflect.DeepEqual(f.values, values) {
		t.Fatal("normal cookie-only request changed", err)
	}
}

func TestNativeIdentityDesktopBareVerifiedSIDUsesSameActualGate(t *testing.T) {
	service, profile, store, session, _ := nativeDesktopIdentityService(t, "00")
	result, err := service.LoadIdentityDefinitionsPage(context.Background(), nativeDesktopIdentityGET(t, session, nativeEnvelopeToken(t, "1000")))
	if err != nil || result.View.Outcome != frontend.IdentityDefinitionsPasswordRequired || profile.profileReads != 1 || len(store.trace) != 0 {
		t.Fatal("bare real SID did not use existing verifier and gate", err, store.trace)
	}
}
