package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func accountNavigationFixture(state NativeAccountState) *NativeAccountNavigation {
	nav := &NativeAccountNavigation{State: state, LoginURL: "/waplogin.html?siteid=1000",
		RegistrationPendingReason: "Registration <not connected>"}
	if state == NativeAccountMember {
		nav.MyFileURL, nav.LogoutURL = "/myfile.html?siteid=1000&sid=test-only", "/waplogout.html?siteid=1000&sid=test-only"
	}
	return nav
}

func accountHeader(t *testing.T, text string) string {
	t.Helper()
	start, end := strings.Index(text, "<header "), strings.Index(text, "</header>")
	if start < 0 || end <= start {
		t.Fatal("native account header missing")
	}
	return text[start : end+len("</header>")]
}

func TestNativeAccountNavigationDefaultAndCustomHeaders(t *testing.T) {
	for _, state := range []NativeAccountState{NativeAccountGuest, NativeAccountMember} {
		for _, custom := range []bool{false, true} {
			view := homepageTestView()
			view.SID, view.Navigation = "test-only", accountNavigationFixture(state)
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var body bytes.Buffer
			if err := RenderHomepage(&body, view); err != nil {
				t.Fatal(err)
			}
			header := accountHeader(t, body.String())
			if state == NativeAccountGuest {
				if !strings.Contains(header, `data-account-link="login"`) || strings.Contains(header, `data-account-link="myfile"`) ||
					!strings.Contains(header, `aria-disabled="true"`) || strings.Contains(header, "/wapreg.html") ||
					!strings.Contains(header, "&lt;not connected&gt;") {
					t.Fatal("guest navigation guessed SID identity or advertised unregistered registration")
				}
			} else if !strings.Contains(header, `data-account-link="myfile"`) || !strings.Contains(header, `data-account-link="logout"`) ||
				strings.Contains(header, `data-account-link="login"`) || strings.Contains(header, `data-account-link="register"`) {
				t.Fatal("confirmed member header missing or mixed with guest navigation")
			}
			if strings.Count(header, `class="kl-native-search"`) != 1 || strings.Count(header, "<svg ") != 1 {
				t.Fatal("public search control was removed or duplicated")
			}
		}
	}
}

func TestNativeAccountNavigationValidationAndFreeze(t *testing.T) {
	if ValidateNativeAccountNavigation(nil) != nil || CloneNativeAccountNavigation(nil) != nil {
		t.Fatal("nil existing caller semantics changed")
	}
	page := PageContext{SiteID: "1000", SID: "test-only", Stylesheets: []string{"/skin.css"}, Navigation: accountNavigationFixture(NativeAccountMember)}
	frozen := ClonePageContext(page)
	frozen.Navigation.LogoutURL, frozen.Stylesheets[0] = "/changed.html", "/changed.css"
	if page.Navigation.LogoutURL == frozen.Navigation.LogoutURL || page.Stylesheets[0] == frozen.Stylesheets[0] {
		t.Fatal("context clone retained mutable navigation or stylesheet aliases")
	}
	for _, mutate := range []func(*NativeAccountNavigation){
		func(n *NativeAccountNavigation) { n.State = "guessed-from-SID" },
		func(n *NativeAccountNavigation) { n.LoginURL = "/waplogin.aspx?siteid=1000" },
		func(n *NativeAccountNavigation) { n.LoginURL += "&SID=private" },
		func(n *NativeAccountNavigation) { n.LoginURL += "&backurl=%2Fmyfile.html%3Fsid%3Dprivate" },
		func(n *NativeAccountNavigation) { n.MyFileURL = "" },
		func(n *NativeAccountNavigation) { n.LogoutURL = "/other.html?siteid=1000" },
		func(n *NativeAccountNavigation) { n.RegistrationPendingReason = "" },
		func(n *NativeAccountNavigation) { n.RegistrationURL = "/wapreg.html?siteid=1000" },
	} {
		nav := accountNavigationFixture(NativeAccountMember)
		mutate(nav)
		if ValidateNativeAccountNavigation(nav) == nil {
			t.Fatal("invalid native account navigation accepted")
		}
	}
	for _, target := range []string{"/myfile.html?siteid=1001", "/myfile.html?siteid=1000&SiteID=1001", "/myfile.html?siteid=1000&sid=other"} {
		bad := ClonePageContext(page)
		bad.Navigation.MyFileURL = target
		if ValidatePageContextNavigation(bad) == nil {
			t.Fatal("account navigation changed selected site/member")
		}
	}
	guest := accountNavigationFixture(NativeAccountGuest)
	guest.MyFileURL = "/myfile.html?siteid=1000"
	if ValidateNativeAccountNavigation(guest) == nil {
		t.Fatal("guest was supplied member capability")
	}
}

func TestNativeAccountNavigationLoginAndLogoutTransitions(t *testing.T) {
	view := fixtureLoginView()
	view.Navigation = accountNavigationFixture(NativeAccountGuest)
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "/wapreg.html") || !strings.Contains(body.String(), `data-account-link="login"`) ||
		strings.Count(body.String(), `title="Registration &lt;not connected&gt;"`) != 2 {
		t.Fatal("login body/header advertises unavailable registration or omits login")
	}
	view.Outcome, view.ContinueURL = LoginAuthenticated, "/myfile.html?siteid=1000"
	if RenderLogin(io.Discard, view) == nil {
		t.Fatal("authenticated login retained guest state")
	}
	view.Navigation, view.SID = accountNavigationFixture(NativeAccountMember), "test-only"
	if err := RenderLogin(io.Discard, view); err != nil {
		t.Fatal(err)
	}
	logout := nativeLogoutTestView()
	logout.Navigation = accountNavigationFixture(NativeAccountGuest)
	if RenderLogout(io.Discard, logout) == nil {
		t.Fatal("logout confirmation accepted guest navigation")
	}
	logout.Navigation = accountNavigationFixture(NativeAccountMember)
	logout.Navigation.MyFileURL, logout.Navigation.LogoutURL = "/myfile.html?siteid=1000", "/waplogout.html?siteid=1000"
	if err := RenderLogout(io.Discard, logout); err != nil {
		t.Fatal(err)
	}
	registered := fixtureLoginView()
	registered.Navigation = accountNavigationFixture(NativeAccountGuest)
	registered.Navigation.RegistrationPendingReason, registered.Navigation.RegistrationURL = "", "/member/register.html?siteid=1000"
	body.Reset()
	if err := RenderLogin(&body, registered); err != nil || strings.Count(body.String(), "/member/register.html?") != 2 {
		t.Fatal("explicit registered capability was not used consistently")
	}
}

func TestNativeAccountNavigationDeniedPrivacyAndResponseAtomicity(t *testing.T) {
	member := fixtureMyFileView()
	member.Navigation = accountNavigationFixture(NativeAccountMember)
	before := ClonePageContext(member.PageContext)
	member.Outcome, member.Message = MyFileDenied, "Denied"
	var body bytes.Buffer
	if err := RenderMyFile(&body, member); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "test-only") || strings.Contains(body.String(), `data-account-link="logout"`) ||
		!strings.Contains(body.String(), `data-account-link="login"`) || !reflect.DeepEqual(before, member.PageContext) {
		t.Fatal("denial leaked/modified member navigation or failed to show guest login")
	}
	login := fixtureLoginView()
	login.Navigation = accountNavigationFixture(NativeAccountGuest)
	login.Navigation.LoginURL = "/waplogin.aspx"
	router := fixtureRouter(t, loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
		return LoginResult{Status: http.StatusOK, View: login, SetCookies: []string{"staged=1; Path=/"}}, nil
	}))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, LoginPath, nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" ||
		strings.TrimSpace(w.Body.String()) != "FUNCTION_UNAVAILABLE" {
		t.Fatal("invalid navigation emitted a page/cookie or implied authentication")
	}
}

func TestNativeAccountLoginAuxiliaryCapabilities(t *testing.T) {
	for _, presentation := range []LoginPresentation{LoginMainSite, LoginGeneral} {
		view := fixtureLoginView()
		view.Navigation = accountNavigationFixture(NativeAccountGuest)
		view.Presentation, view.ShowQQLogin = presentation, true
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"recovery", "site-creation", "qq"} {
			if !strings.Contains(body.String(), `<span data-login-capability="`+key+`"`) {
				t.Fatal("unregistered login capability was hidden or enabled")
			}
		}
		for _, path := range []string{"/wapgetpw.html", "/wapregsite.html", "/oauth/qq/qqlogin.html"} {
			if strings.Contains(body.String(), path) {
				t.Fatal("unregistered login auxiliary route was advertised")
			}
		}
		view.AuxiliaryLinks = NativeLoginAuxiliaryLinks{
			RecoveryURL:        "/member/recovery.html?siteid=1000",
			SiteCreationURL:    "/site/create.html?siteid=1000",
			QQAuthorizationURL: "/oauth/qq/start.html?siteid=1000",
		}
		body.Reset()
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"recovery", "site-creation", "qq"} {
			if !strings.Contains(body.String(), `<a data-login-capability="`+key+`"`) {
				t.Fatal("explicit registered login capability was not enabled")
			}
		}
	}
}

func TestNativeAccountLoginAuxiliaryCapabilitiesRejectInvalidTargets(t *testing.T) {
	for _, value := range []string{
		"/wapgetpw.aspx?siteid=1000", "https://example.invalid/recovery.html?siteid=1000",
		"/recovery.html?siteid=1001", "/recovery.html?siteid=1000&SiteID=1001",
		"/recovery.html?siteid=1000&sid=private", "/recovery.html?siteid=1000&backurl=%2Fmyfile.html%3Fsid%3Dprivate",
	} {
		view := fixtureLoginView()
		view.Navigation = accountNavigationFixture(NativeAccountGuest)
		view.AuxiliaryLinks.RecoveryURL = value
		if RenderLogin(io.Discard, view) == nil {
			t.Fatal("invalid auxiliary login target was accepted")
		}
	}
}
