package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeMemberNavigationTestPage(t *testing.T, member bool) (NativeMemberLoginService, *nativeMemberLoginFixture) {
	t.Helper()
	s, fixture := nativeMemberLoginTestService(t)
	fixture.page.ClientIP = "127.0.0.1"
	if member {
		fixture.page.CurrentUserID = 42
	}
	navigation, err := PlanNativeMemberNavigation(frontend.PageContext{SiteID: fixture.page.SiteText.String(), SID: fixture.page.SID.String()}, member)
	if err != nil {
		t.Fatal(err)
	}
	fixture.page.Navigation = navigation
	return s, fixture
}

func TestNativeMemberNavigationGuestNeverInfersIdentityFromSID(t *testing.T) {
	page := frontend.PageContext{SiteID: "01000", SID: "untrusted-incoming-value"}
	navigation, err := PlanNativeMemberNavigation(page, false)
	if err != nil || navigation.State != frontend.NativeAccountGuest || navigation.MyFileURL != "" || navigation.LogoutURL != "" ||
		navigation.RegistrationURL != "" || navigation.RegistrationPendingReason == "" {
		t.Fatal("guest navigation inferred a member or fake registration capability")
	}
	login, err := url.Parse(navigation.LoginURL)
	if err != nil || login.Path != frontend.LoginPath || login.Query().Get("siteid") != "01000" || login.Query().Has("sid") {
		t.Fatal("unsafe login navigation")
	}
	back, err := url.Parse(login.Query().Get("backurl"))
	if err != nil || back.Path != frontend.MyFilePath || back.Query().Get("siteid") != "01000" || back.Query().Has("sid") {
		t.Fatal("login return leaked incoming SID")
	}
}

func TestNativeMemberNavigationMemberUsesOnlySuppliedConfirmedContext(t *testing.T) {
	page := frontend.PageContext{SiteID: "01000", SID: "confirmed-context-only"}
	navigation, err := PlanNativeMemberNavigation(page, true)
	if err != nil || navigation.State != frontend.NativeAccountMember {
		t.Fatal("confirmed backend member plan unavailable")
	}
	for path, target := range map[string]string{frontend.MyFilePath: navigation.MyFileURL, frontend.LogoutPath: navigation.LogoutURL} {
		parsed, err := url.Parse(target)
		if err != nil || parsed.Path != path || parsed.Query().Get("siteid") != page.SiteID || parsed.Query().Get("sid") != page.SID ||
			parsed.Query().Get("classid") != "0" || strings.Contains(target, ".aspx") {
			t.Fatal("member target lost confirmed scope")
		}
	}
	page.Navigation = navigation
	if err := frontend.ValidatePageContextNavigation(page); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberNavigationInvalidPlansDoNotDowngradeOrGuess(t *testing.T) {
	for _, test := range []struct {
		site, sid string
		member    bool
	}{
		{"", "", false}, {"0", "", false}, {"-1", "", false}, {"invalid", "", false},
		{"1000", "", true}, {"1000", "value\r\n", true}, {"1000", "value\x00", false},
	} {
		if got, err := PlanNativeMemberNavigation(frontend.PageContext{SiteID: test.site, SID: test.sid}, test.member); got != nil || !errors.Is(err, ErrNativeMemberNavigation) {
			t.Fatal("invalid backend plan became a fake capability")
		}
	}
}

func TestNativeMemberLoginNavigationClonesGuestAndValidatesBeforeWrites(t *testing.T) {
	s, fixture := nativeMemberNavigationTestPage(t, false)
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if err != nil || result.View.Navigation == nil || result.View.Navigation.State != frontend.NativeAccountGuest {
		t.Fatal("real guest navigation was not carried to login form", err)
	}
	fixture.page.Navigation.LoginURL = "/waplogin.html?siteid=other"
	if result.View.Navigation.LoginURL == fixture.page.Navigation.LoginURL {
		t.Fatal("provider retained ownership of result navigation")
	}
	s, fixture = nativeMemberNavigationTestPage(t, false)
	fixture.page.Navigation.LoginURL = "/waplogin.html?siteid=01000&sid=private"
	_, err = s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err == nil || !slices.Equal(fixture.trace, []string{"pages"}) || len(fixture.digests) != 0 || len(fixture.flagWrites) != 0 {
		t.Fatal("unsafe navigation reached authentication writes")
	}
}

func TestNativeMemberLoginNavigationPromotesOnlyAfterSIDAndCompleteVisit(t *testing.T) {
	s, fixture := nativeMemberNavigationTestPage(t, false)
	original := *fixture.page.Navigation
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.Navigation == nil || result.View.Navigation.State != frontend.NativeAccountMember ||
		len(fixture.digests) != 1 || len(fixture.visits) != 1 || fixture.visits[0].Key.UserID != 0 {
		t.Fatal("confirmed login navigation or incoming Visit identity missing", err)
	}
	if *fixture.page.Navigation != original || result.View.Navigation == fixture.page.Navigation {
		t.Fatal("successful login modified the incoming page capabilities")
	}
	for _, target := range []string{result.View.Navigation.MyFileURL, result.View.Navigation.LogoutURL} {
		parsed, err := url.Parse(target)
		if err != nil || parsed.Query().Get("sid") != result.View.SID {
			t.Fatal("successful navigation retained stale incoming SID")
		}
	}
	if err := frontend.ValidatePageContextNavigation(result.View.PageContext); err != nil {
		t.Fatal(err)
	}
	s, fixture = nativeMemberNavigationTestPage(t, false)
	fixture.unconfirmedAt = "visit"
	failed, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err == nil || failed.View.Navigation != nil || failed.View.SID != "" || failed.SetCookies != nil || fixture.page.Navigation.State != frontend.NativeAccountGuest {
		t.Fatal("failed complete Visit leaked newly confirmed identity")
	}
	s, fixture = nativeMemberNavigationTestPage(t, false)
	fixture.page.SID = legacy.Text{}
	result, err = s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.Navigation.State != frontend.NativeAccountMember ||
		result.View.SID == "native-login-presentation-plan" {
		t.Fatal("private success preflight blocked an empty guest SID or escaped to result", err)
	}
}

func TestNativeMemberLoginNavigationFailurePreservesIncomingIdentityAndDeniedDowngrades(t *testing.T) {
	for _, member := range []bool{false, true} {
		s, fixture := nativeMemberNavigationTestPage(t, member)
		form := nativeMemberLoginTestForm("0")
		form.Set("logpass", "wrong")
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if err != nil || result.View.Outcome != frontend.LoginWrongPassword || result.View.Navigation.State != fixture.page.Navigation.State ||
			result.View.SID != fixture.page.SID.String() || len(fixture.digests) != 0 {
			t.Fatal("failed credentials changed the incoming navigation identity", err)
		}
	}
	s, fixture := nativeMemberNavigationTestPage(t, true)
	fixture.page.Access, fixture.page.DenialMessage = NativeMemberLoginDenied, "controlled admission denial"
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if err != nil || result.View.Outcome != frontend.LoginDenied || result.View.Navigation.State != frontend.NativeAccountGuest ||
		result.View.Navigation.MyFileURL != "" || result.View.Navigation.LogoutURL != "" || result.View.SID != "" ||
		fixture.page.Navigation.State != frontend.NativeAccountMember {
		t.Fatal("denied view leaked member capabilities or changed provider ownership", err)
	}
}

func TestNativeMemberLoginNavigationRejectsGuestMemberMismatch(t *testing.T) {
	s, fixture := nativeMemberNavigationTestPage(t, false)
	fixture.page.CurrentUserID = 42
	_, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if !errors.Is(err, ErrNativeMemberNavigation) || !slices.Equal(fixture.trace, []string{"pages"}) {
		t.Fatal("identity/navigation mismatch accepted")
	}
	s, fixture = nativeMemberNavigationTestPage(t, true)
	fixture.page.CurrentUserID, fixture.page.CurrentNickname = 0, legacy.TextFromString("controlled visitor")
	_, err = s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if !errors.Is(err, ErrNativeMemberNavigation) || !slices.Equal(fixture.trace, []string{"pages"}) {
		t.Fatal("guest input granted member capabilities")
	}
}
