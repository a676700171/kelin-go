package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativePublicNavigationTestContext(t *testing.T, member bool) frontend.PageContext {
	t.Helper()
	page := frontend.PageContext{SiteID: "1000", ClassID: "9", SID: "confirmed-incoming"}
	navigation, err := PlanNativeMemberNavigation(page, member)
	if err != nil {
		t.Fatal(err)
	}
	page.Navigation = navigation
	return page
}

func nativePublicNavigationAssertQuery(t *testing.T, value, path, site string) {
	t.Helper()
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" || parsed.Path != path ||
		len(parsed.Query()) != 1 || len(parsed.Query()["siteid"]) != 1 || parsed.Query().Get("siteid") != site {
		t.Fatal("public account target changed native path/site or acquired SID/extra parameters")
	}
}

func nativePublicNavigationLoginFixture(t *testing.T, main, member bool) (NativeMemberLoginService, *nativeMemberLoginFixture, *http.Request) {
	t.Helper()
	service, fixture := nativeMemberNavigationTestPage(t, member)
	service.PublicAccountRoutesEnabled = true
	request := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
	if main {
		// Enabled main uses the actual canonical selected-site text. The old
		// disabled fixtures intentionally retain their historical 01000 alias.
		fixture.page.SiteText = legacy.TextFromString("1000")
		request.Host, request.URL.Path = "127.0.0.1:8080", frontend.LoginPath
		request.URL.RawQuery = "siteid=1000&classid=3"
		navigation, err := PlanNativeMemberNavigation(
			frontend.PageContext{SiteID: "1000", SID: fixture.page.SID.String()}, member)
		if err != nil {
			t.Fatal(err)
		}
		fixture.page.Navigation = navigation
	}
	return service, fixture, request
}

func TestNativeMemberPublicAccountFlagDefaultsPreserveOriginalFixtures(t *testing.T) {
	service, fixture := nativeMemberNavigationTestPage(t, false)
	if service.PublicAccountRoutesEnabled || (NativeMemberPages{}).PublicAccountRoutesEnabled {
		t.Fatal("public account routes are silently enabled by default")
	}
	result, err := service.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if err != nil || result.View.Navigation == nil || result.View.Navigation.RegistrationURL != "" ||
		result.View.Navigation.RegistrationPendingReason == "" || result.View.AuxiliaryLinks.RecoveryURL != "" ||
		fixture.page.Navigation.RegistrationURL != "" {
		t.Fatal("false capability changed the prior pending fixture boundary", err)
	}
	if err := frontend.ValidateLoginView(result.View); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberPublicAccountRegistrationPreservesConfirmedIdentityAndClone(t *testing.T) {
	for _, member := range []bool{false, true} {
		page := nativePublicNavigationTestContext(t, member)
		original := *page.Navigation
		result, err := nativeMemberActivatePublicRegistration(page, page.Navigation, nativeMemberPublicRegistrationURL(page.SiteID))
		if err != nil || result == page.Navigation || *page.Navigation != original ||
			result.State != original.State || result.LoginURL != original.LoginURL ||
			result.MyFileURL != original.MyFileURL || result.LogoutURL != original.LogoutURL ||
			result.RegistrationPendingReason != "" {
			t.Fatal("registration capability changed or aliased the original identity plan", err)
		}
		nativePublicNavigationAssertQuery(t, result.RegistrationURL, frontend.RegistrationPath, page.SiteID)
		page.Navigation = result
		if err := frontend.ValidatePageContextNavigation(page); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeMemberPublicAccountRegistrationRejectsUnrelatedOrPrivateTargets(t *testing.T) {
	page := nativePublicNavigationTestContext(t, false)
	for _, target := range []string{
		"/wapreg.html?siteid=9999", "/wapreg.html?siteid=1000&sid=",
		"/wapreg.html?siteid=1000&sid=private", "/wapreg.html?siteid=1000&classid=0",
		"/wapreg.html?siteid=1000&siteid=1000", "/wapreg.aspx?siteid=1000",
		"/wapindex.html?siteid=1000&classid=913", "/wapgetpw.html?siteid=1000",
		"https://outside.test/wapreg.html?siteid=1000",
	} {
		result, err := nativeMemberActivatePublicRegistration(page, page.Navigation, target)
		if result != nil || !errors.Is(err, ErrNativeMemberPublicAccountNavigation) {
			t.Fatal("unregistered/private/cross-site target became a capability")
		}
	}
	result, err := nativeMemberActivatePublicRegistration(page, nil, nativeMemberPublicRegistrationURL(page.SiteID))
	if result != nil || !errors.Is(err, ErrNativeMemberPublicAccountNavigation) {
		t.Fatal("nil admitted navigation guessed an identity")
	}
	page.Navigation.LoginURL = "/waplogin.html?siteid=1000&sid=private"
	result, err = nativeMemberActivatePublicRegistration(page, page.Navigation, nativeMemberPublicRegistrationURL(page.SiteID))
	if result != nil || err == nil {
		t.Fatal("capability update laundered invalid incoming navigation")
	}
}

func TestNativeMemberPublicAccountMainLandingKeepsExactOriginalRegistrationURL(t *testing.T) {
	page := nativePublicNavigationTestContext(t, false)
	target := "/wapindex.html?siteid=1000&classid=912"
	navigation, err := nativeMemberActivatePublicRegistration(page, page.Navigation, target)
	if err != nil || navigation.RegistrationURL != target || navigation.RegistrationPendingReason != "" {
		t.Fatal("main registration landing was normalized or replaced by generic registration", err)
	}
	page.SiteID = "123"
	page.Navigation, err = PlanNativeMemberNavigation(page, false)
	if err != nil {
		t.Fatal(err)
	}
	navigation, err = nativeMemberActivatePublicRegistration(page, page.Navigation, target)
	if navigation != nil || err == nil {
		t.Fatal("main fixed landing silently changed a different selected site")
	}
}

func TestNativeMemberPublicAccountLoginMainAndGeneralInitialViews(t *testing.T) {
	for _, main := range []bool{false, true} {
		service, fixture, request := nativePublicNavigationLoginFixture(t, main, false)
		original := *fixture.page.Navigation
		result, err := service.LoadLoginPage(context.Background(), request)
		expectedRegistration := "/wapreg.html?siteid=01000"
		recovery, site := frontend.PasswordRecoveryGeneralPath, "01000"
		if main {
			expectedRegistration = "/wapindex.html?siteid=1000&classid=912"
			recovery, site = frontend.PasswordRecoveryPath, "1000"
		}
		if err != nil || result.View.Outcome != frontend.LoginForm ||
			result.View.RegistrationURL != expectedRegistration || result.View.Navigation == nil ||
			result.View.Navigation.RegistrationURL != expectedRegistration || result.View.Navigation.RegistrationPendingReason != "" ||
			*fixture.page.Navigation != original {
			t.Fatal("initial login lost original registration target or changed provider navigation", err)
		}
		nativePublicNavigationAssertQuery(t, result.View.AuxiliaryLinks.RecoveryURL, recovery, site)
		if result.View.AuxiliaryLinks.SiteCreationURL != "" || result.View.AuxiliaryLinks.QQAuthorizationURL != "" {
			t.Fatal("registration/recovery capability silently activated site creation or QQ")
		}
		if err := frontend.ValidateLoginView(result.View); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeMemberPublicAccountLoginPreservesAllUnrelatedFlagsAndFields(t *testing.T) {
	page := nativePublicNavigationTestContext(t, false)
	before := frontend.LoginView{
		PageContext: page, Outcome: frontend.LoginForm, Presentation: frontend.LoginGeneral,
		RegistrationURL: "/wapreg.html?siteid=1000", Username: "name", SaveSID: "1", LoginLimit: "0",
		ShowSiteRegistration: true, ShowQQLogin: true, ShowWXLogin: true, ConfigWarning: true,
		AuxiliaryLinks: frontend.NativeLoginAuxiliaryLinks{
			SiteCreationURL:    "/existing-native.html?siteid=1000",
			QQAuthorizationURL: "/existing-qq.html?siteid=1000",
		},
	}
	after, err := nativeMemberLoginActivatePublicAccountRoutes(before, true)
	if err != nil {
		t.Fatal(err)
	}
	expected := before
	expected.PageContext = frontend.ClonePageContext(before.PageContext)
	expected.Navigation.RegistrationURL, expected.Navigation.RegistrationPendingReason = before.RegistrationURL, ""
	expected.AuxiliaryLinks.RecoveryURL = "/wapgetp.html?siteid=1000"
	if !reflect.DeepEqual(after, expected) || before.Navigation.RegistrationURL != "" {
		t.Fatal("public account capability changed body, identity, original flags or unrelated links")
	}
	disabled, err := nativeMemberLoginActivatePublicAccountRoutes(before, false)
	if err != nil || !reflect.DeepEqual(disabled, before) {
		t.Fatal("disabled helper changed original view")
	}
}

func TestNativeMemberPublicAccountLoginSuccessPreflightAndFinalShareCapabilities(t *testing.T) {
	for _, main := range []bool{false, true} {
		service, fixture, request := nativePublicNavigationLoginFixture(t, main, false)
		form := nativeMemberLoginTestForm("0")
		request.Method = http.MethodPost
		request.Body = io.NopCloser(strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		result, err := service.LoadLoginPage(context.Background(), request)
		if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.Navigation == nil ||
			result.View.Navigation.State != frontend.NativeAccountMember || result.View.Navigation.RegistrationURL != result.View.RegistrationURL ||
			result.View.Navigation.RegistrationPendingReason != "" || strings.Contains(result.View.SID, "presentation-plan") ||
			len(fixture.digests) != 1 || len(fixture.visits) != 1 || fixture.visits[0].Key.UserID != 0 {
			t.Fatal("preflight/final capability diverged or bypassed confirmed SID/Visit", err)
		}
		plannedPage := frontend.ClonePageContext(result.View.PageContext)
		plannedPage.SID = "native-login-presentation-plan"
		plan, err := nativeMemberPlanPublicAccountNavigation(plannedPage, true, true, result.View.RegistrationURL)
		if err != nil || plan.RegistrationURL != result.View.Navigation.RegistrationURL ||
			plan.LoginURL != result.View.Navigation.LoginURL || plan.State != result.View.Navigation.State {
			t.Fatal("private and confirmed navigation plans use different route capabilities", err)
		}
		for _, target := range []string{result.View.Navigation.MyFileURL, result.View.Navigation.LogoutURL} {
			parsed, err := url.Parse(target)
			if err != nil || parsed.Query().Get("sid") != result.View.SID {
				t.Fatal("confirmed member navigation lost actual SID")
			}
		}
		path := frontend.PasswordRecoveryGeneralPath
		if main {
			path = frontend.PasswordRecoveryPath
		}
		nativePublicNavigationAssertQuery(t, result.View.AuxiliaryLinks.RecoveryURL, path, result.View.SiteID)
		if err := frontend.ValidateLoginView(result.View); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeMemberPublicAccountLoginWrongPasswordPreservesIncomingMember(t *testing.T) {
	service, fixture, request := nativePublicNavigationLoginFixture(t, false, true)
	form := nativeMemberLoginTestForm("0")
	form.Set("logpass", "wrong")
	request.Method, request.Body = http.MethodPost, io.NopCloser(strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	original := *fixture.page.Navigation
	result, err := service.LoadLoginPage(context.Background(), request)
	if err != nil || result.View.Outcome != frontend.LoginWrongPassword || result.View.Navigation.State != original.State ||
		result.View.Navigation.MyFileURL != original.MyFileURL || result.View.Navigation.LogoutURL != original.LogoutURL ||
		result.View.SID != fixture.page.SID.String() || result.View.Navigation.RegistrationURL != result.View.RegistrationURL ||
		len(fixture.digests) != 0 || *fixture.page.Navigation != original {
		t.Fatal("wrong password changed incoming identity or public route capability", err)
	}
}

func TestNativeMemberPublicAccountLoginUnconfirmedSIDOrVisitReturnsZero(t *testing.T) {
	for _, step := range []string{"sid", "visit"} {
		service, fixture, request := nativePublicNavigationLoginFixture(t, false, false)
		fixture.unconfirmedAt = step
		request.Method, request.Body = http.MethodPost, io.NopCloser(strings.NewReader(nativeMemberLoginTestForm("0").Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		result, err := service.LoadLoginPage(context.Background(), request)
		if err == nil || !reflect.DeepEqual(result, frontend.LoginResult{}) || fixture.page.Navigation.State != frontend.NativeAccountGuest {
			t.Fatal("capability flag promoted incomplete authentication or leaked a result")
		}
	}
}

func TestNativeMemberPublicAccountLoginEnabledNilNavigationFailsBeforeWrites(t *testing.T) {
	service, fixture := nativeMemberLoginTestService(t)
	service.PublicAccountRoutesEnabled = true
	result, err := service.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err == nil || !reflect.DeepEqual(result, frontend.LoginResult{}) || len(fixture.trace) != 1 ||
		fixture.trace[0] != "pages" || len(fixture.digests) != 0 || len(fixture.visits) != 0 {
		t.Fatal("enabled nil capability guessed identity or reached authentication writes")
	}
}

func TestNativeMemberPublicAccountLoginGenericHostRedirectStillHasZeroView(t *testing.T) {
	service, fixture, request := nativePublicNavigationLoginFixture(t, false, false)
	request.URL.Path = frontend.LoginPath
	result, err := service.LoadLoginPage(context.Background(), request)
	if err != nil || result.Status != http.StatusFound || result.RedirectURL == "" ||
		!reflect.DeepEqual(result.View, frontend.LoginView{}) || result.SetCookies != nil || len(fixture.trace) != 0 {
		t.Fatal("public route flag turned original Host redirect into a rendered page", err)
	}
}

func TestNativeMemberPublicAccountPagesResolveActivatesOnlyRegistration(t *testing.T) {
	for _, member := range []bool{false, true} {
		var original NativeMemberLoginPage
		var reads [4]int
		for _, enabled := range []bool{false, true} {
			source, fixture, _, session := nativePageTestSource(t)
			source.PublicAccountRoutesEnabled = enabled
			request, values := nativePageRequest(t, frontend.GeneralLoginPath, member, "")
			page, err := source.PrepareNativeMemberLoginPage(context.Background(), request, values, session)
			if err != nil || page.Navigation == nil {
				t.Fatal("real shared resolver fixture failed", err)
			}
			counts := [4]int{fixture.profileReads, fixture.classReads, fixture.templateReads, fixture.domainReads}
			if !enabled {
				original, reads = page, counts
				if page.Navigation.RegistrationURL != "" || page.Navigation.RegistrationPendingReason == "" {
					t.Fatal("default page flag activated a route")
				}
			} else {
				nativePublicNavigationAssertQuery(t, page.Navigation.RegistrationURL, frontend.RegistrationPath, page.SiteText.String())
				if page.Navigation.RegistrationPendingReason != "" || page.Navigation.State != original.Navigation.State ||
					page.Navigation.LoginURL != original.Navigation.LoginURL || page.Navigation.MyFileURL != original.Navigation.MyFileURL ||
					page.Navigation.LogoutURL != original.Navigation.LogoutURL || page.SID.String() != original.SID.String() ||
					page.CurrentUserID != original.CurrentUserID || counts != reads {
					t.Fatal("public page route changed identity, SID, original targets or repeated source reads")
				}
			}
		}
	}
}
