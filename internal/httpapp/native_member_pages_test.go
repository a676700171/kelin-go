package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Repository fixtures test the new real source's composition, not live SQL or
// a deployed account. No test-only source is registered in the application.
type nativePageFixture struct {
	envelope                                             *nativeEnvelopeFixture
	profile                                              auth.UserInfo
	class                                                *auth.ClassInfo
	template                                             *auth.WAPWebTemplateModel
	domain                                               *auth.WAPAdminDomainModel
	profileReads, classReads, templateReads, domainReads int
	readError                                            error
}

func (f *nativePageFixture) GetUserInfo(_ context.Context, user, site int64, at time.Time) (*auth.UserInfo, error) {
	f.profileReads++
	if user != f.profile.UserID || site != f.profile.SiteID || !at.Equal(f.envelope.clock) {
		return nil, errors.New("fixture profile scope mismatch")
	}
	return &f.profile, f.readError
}

func (f *nativePageFixture) GetClassInfo(_ context.Context, site, class int64) (*auth.ClassInfo, error) {
	f.classReads++
	if site != 1000 || class != 9 {
		return nil, errors.New("fixture class scope mismatch")
	}
	return f.class, f.readError
}

func (f *nativePageFixture) GetWAPWebTemplate(_ context.Context, site, class int64) (*auth.WAPWebTemplateModel, error) {
	f.templateReads++
	if site != 1000 || class != 0 {
		return nil, errors.New("fixture template scope mismatch")
	}
	return f.template, f.readError
}

func (f *nativePageFixture) GetWAPAdminDomain(_ context.Context, id int64) (*auth.WAPAdminDomainModel, error) {
	f.domainReads++
	if id != 1 {
		return nil, errors.New("fixture domain scope mismatch")
	}
	return f.domain, f.readError
}

func nativePageTestSettings(t *testing.T, entries map[string]string) *legacy.AppSettings {
	t.Helper()
	values := map[string]*string{}
	for key, value := range entries {
		copy := value
		values[key] = &copy
	}
	s, err := legacy.NewAppSettings(values)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func nativePageTestSource(t *testing.T) (NativeMemberPages, *nativePageFixture, *ASPNETSessionStore, *ASPNETSession) {
	t.Helper()
	resolver, envelope := nativeEnvelopeTestResolver()
	version := make([]string, 68)
	version[0], version[1], version[2] = "1", "0", "invalid"
	envelope.site.Version = strings.Join(version, "|")
	f := &nativePageFixture{envelope: envelope, profile: auth.UserInfo{SiteID: 1000, UserID: 1001, Username: "real fixture row", Nickname: "fixture member", Password: "secret",
		ManagerLevel: "02", SIDTimeOut: envelope.member.SIDTimeOut.String(), EndTime: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}}
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return envelope.clock }, func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil }}
	return NativeMemberPages{Requests: resolver, Profiles: f, Classes: f, Domains: f, Templates: f, Matching: matching,
		Prelude: nativeCommonTestPrelude(&nativeCommonTestStore{}), Application: &auth.WAPApplicationState{},
		Settings: nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0"})}, f, sessions, session
}

func nativePageRequest(t *testing.T, path string, member bool, query string) (*http.Request, legacy.RequestValues) {
	t.Helper()
	r := httptest.NewRequest("GET", "http://example.test"+path+"?siteid=1000"+query, nil)
	r.RemoteAddr = "198.51.100.7:3210"
	if member {
		r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
	}
	return r, nativeEnvelopeValues(t, r.URL.RawQuery, "")
}

func TestNativeMemberPagesRootAnonymousUsesActualDefaults(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	login, err := s.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil || login.Access != NativeMemberLoginAllowed || login.Ver.String() != "2" || login.Width.String() != "0" || login.CurrentUserID != 0 {
		t.Fatalf("login defaults: %+v %v", login, err)
	}
	r, values = nativePageRequest(t, frontend.MyFilePath, false, "")
	myfile, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || myfile.Identity != nil || myfile.User != nil || myfile.Context.SID != "-2-0-0-0-0" {
		t.Fatalf("anonymous MyFile: %+v %v", myfile, err)
	}
	r, values = nativePageRequest(t, frontend.LogoutPath, false, "")
	logout, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || logout.Identity != nil || logout.Access != NativeMemberLoginAllowed {
		t.Fatalf("anonymous logout: %+v %v", logout, err)
	}
	if f.profileReads+f.classReads+f.templateReads+f.domainReads != 0 || f.envelope.site.MaxPerPageDefault != 0 {
		t.Fatal("root/anonymous queried private rows or mutated repository site")
	}
}

func TestNativeMemberPagesConfirmedProfileIsScopedAndCopied(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	r, values := nativePageRequest(t, frontend.MyFilePath, true, "&userid=9999&managerlvl=00")
	page, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || page.Identity == nil || page.User == nil || page.User.UserID != 1001 || page.Filter.Manager01 || page.Filter.Manager04 || !strings.HasPrefix(page.Context.SID, nativeEnvelopeToken(t, "1000")+"-") {
		t.Fatalf("scoped profile: %+v %v", page, err)
	}
	if page.Identity.PasswordIdentity().UserIDText.String() != "01001" || f.profileReads != 1 {
		t.Fatal("original principal text/read lost")
	}
	f.profile.Nickname = "changed"
	if page.User.Nickname != "fixture member" {
		t.Fatal("profile aliases repository")
	}
	r, values = nativePageRequest(t, frontend.LogoutPath, true, "")
	logout, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || logout.Identity == nil {
		t.Fatalf("confirmed logout source: %v", err)
	}
}

func TestNativeMemberPagesInvalidIdentityNeverQueriesProfile(t *testing.T) {
	for _, outcome := range []string{"expired", "locked"} {
		t.Run(outcome, func(t *testing.T) {
			s, f, _, session := nativePageTestSource(t)
			if outcome == "expired" {
				f.envelope.member.SIDTimeOut = legacy.Text{}
			} else {
				f.envelope.member.LockUser = 1
			}
			r, values := nativePageRequest(t, frontend.MyFilePath, true, "&c=o")
			page, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
			if err != nil || page.Access != NativeMemberLoginDenied || page.Identity != nil || page.User != nil || page.Context.SID != "" || f.profileReads != 0 || len(page.SetCookies) != 2 {
				t.Fatalf("identity rejection: %+v %v", page, err)
			}
			guid, err := http.ParseSetCookie(page.SetCookies[0])
			if err != nil || guid.Name != "GUID" || len(guid.Value) != 16 || guid.Path != "/" || guid.Expires.Year() != f.envelope.clock.Year()+1 {
				t.Fatalf("GUID before identity rejection: %+v %v", guid, err)
			}
			cookie, err := http.ParseSetCookie(page.SetCookies[1])
			if err != nil || cookie.Name != "sidexample" || cookie.Value != "" || cookie.Path != "/" {
				t.Fatalf("SID clear: %+v %v", cookie, err)
			}
		})
	}
}

func TestNativeMemberPagesSiteRejectionHasNoPrivateLayoutRead(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	f.envelope.site.UAFilter = "bot"
	r, values := nativePageRequest(t, frontend.LogoutPath, true, "")
	r.Header.Set("User-Agent", "unit-BOT")
	page, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || page.Access != NativeMemberLoginDenied || page.Identity != nil || page.CustomLayout != nil || !strings.Contains(page.DenialMessage, "unit-bot") || f.profileReads+f.templateReads != 0 {
		t.Fatalf("site gate: %+v %v", page, err)
	}
}

func TestNativeMemberPagesDomainNoticeUsesGlobalRowOnly(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	f.envelope.site.IsValid = -1
	f.domain = &auth.WAPAdminDomainModel{ID: 1, InfoClose: legacy.TextFromString("<b>Closed</b><br/>global contact")}
	r, values := nativePageRequest(t, frontend.LogoutPath, true, "")
	page, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || page.Access != NativeMemberLoginDenied || !strings.Contains(page.DenialMessage, "Closed\nglobal contact") || strings.Contains(page.DenialMessage, "<b>") || f.domainReads != 1 || f.profileReads != 0 {
		t.Fatalf("global notice: %+v %v", page, err)
	}
	s.Domains = nil
	_, err = s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err == nil {
		t.Fatal("missing domain notice provider silently passed")
	}
}

func TestNativeMemberPagesProfileRaceAndReadFailuresAreNotAllowed(t *testing.T) {
	for _, field := range []string{"password", "sid", "level", "site", "read"} {
		t.Run(field, func(t *testing.T) {
			s, f, _, session := nativePageTestSource(t)
			switch field {
			case "password":
				f.profile.Password = "changed"
			case "sid":
				f.profile.SIDTimeOut = "changed"
			case "level":
				f.profile.ManagerLevel = "00"
			case "site":
				f.profile.SiteID = 9999
			case "read":
				f.readError = errors.New("private SQL detail")
			}
			r, values := nativePageRequest(t, frontend.MyFilePath, true, "")
			_, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
			if err == nil || strings.Contains(err.Error(), "private SQL detail") || f.templateReads != 0 {
				t.Fatalf("profile race escaped: %v", err)
			}
		})
	}
}

func TestNativeMemberPagesMissingClassAndRootDoNotInterchange(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	r, values := nativePageRequest(t, frontend.LogoutPath, true, "&classid=9")
	page, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || page.Access != NativeMemberLoginDenied || f.classReads != 1 || page.Context.ClassID != "9" {
		t.Fatalf("missing class fabricated root: %+v %v", page, err)
	}
	f.class = &auth.ClassInfo{UserID: 9999, ClassID: 9}
	if _, err = s.PrepareNativeLogoutPage(context.Background(), r, values, session); err == nil {
		t.Fatal("foreign class accepted")
	}
}

func TestNativeMemberPagesActualRolesRemainIndependent(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	f.envelope.member.ManagerLevel, f.profile.ManagerLevel = legacy.TextFromString("03"), "03"
	r, values := nativePageRequest(t, frontend.MyFilePath, true, "&managerlvl=01")
	page, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || !page.Filter.Manager04 || page.Filter.Manager01 {
		t.Fatalf("roles collapsed: %+v %v", page.Filter, err)
	}
}

func TestNativeMemberPagesRealTemplateSelectionAndUnsupportedNoFallback(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	parts := strings.Split(f.envelope.site.Version, "|")
	parts[0] = "4"
	f.envelope.site.Version = strings.Join(parts, "|")
	s.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1"})
	f.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0, HTML4View: legacy.TextFromString("<div class=\"stored-shell\">[view]</div>"), Config4View: legacy.Text{}}
	r, values := nativePageRequest(t, frontend.LogoutPath, true, "")
	page, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if err != nil || page.CustomLayout == nil || f.templateReads != 1 {
		t.Fatalf("real template selection: %+v %v", page, err)
	}
	view := frontend.LogoutView{PageContext: page.Context, Outcome: frontend.LogoutForm, CustomLayout: page.CustomLayout,
		HiddenFields: []frontend.NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "sid", Value: page.Context.SID}, {Name: "isGO", Value: "OK"}}}
	if err := frontend.ValidateLogoutView(view); err != nil {
		t.Fatal(err)
	}
	f.template.HTML4View = legacy.TextFromString("[unknown][view]")
	if _, err = s.PrepareNativeLogoutPage(context.Background(), r, values, session); !errors.Is(err, ErrNativeMemberLayoutUnsupported) {
		t.Fatalf("unsupported layout silently used default: %v", err)
	}
}

func TestNativeMemberPagesGlobalPasswordStopsBeforeUnboundVisit(t *testing.T) {
	s, _, _, session := nativePageTestSource(t)
	s.Settings = nativePageTestSettings(t, map[string]string{"KL_Site_NeedPassWord": "site password"})
	r, values := nativePageRequest(t, frontend.LogoutPath, true, "")
	_, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	var sourceErr *NativeMemberPageSourceError
	if !errors.Is(err, ErrNativeMemberPagePending) || !errors.As(err, &sourceErr) || sourceErr.Decision == nil || len(sourceErr.Decision.Effects) != 1 || sourceErr.Decision.Effects[0].Kind != auth.NativeMemberAdmissionPasswordVisit {
		t.Fatalf("global root password skipped: %v", err)
	}
}

func TestNativeMemberPagesMandatoryLoginExemptsRealLoginRoute(t *testing.T) {
	s, _, _, session := nativePageTestSource(t)
	s.Settings = nativePageTestSettings(t, map[string]string{"KL_Mast_Login_INFO": "<b>Sign in first</b>"})
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	login, err := s.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil || login.Access != NativeMemberLoginAllowed {
		t.Fatalf("login route denied: %+v %v", login, err)
	}
	r, values = nativePageRequest(t, frontend.MyFilePath, false, "")
	page, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || page.Access != NativeMemberLoginDenied || page.DenialMessage != "Sign in first" {
		t.Fatalf("mandatory login not applied: %+v %v", page, err)
	}
}

func TestNativeMemberPagesLogoutServiceUsesSourceAndRevokedIdentity(t *testing.T) {
	s, f, sessions, _ := nativePageTestSource(t)
	service, persistence := nativeLogoutTestService(t)
	service.Pages, service.Sessions = s, sessions
	persistence.onApply = func() { f.envelope.member.SIDTimeOut = legacy.Text{} }
	r, _ := nativePageRequest(t, frontend.LogoutPath, true, "")
	result, err := service.LoadLogoutPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.LogoutForm || persistence.calls != 0 {
		t.Fatalf("real source confirmation: %+v %v", result, err)
	}
	body := url.Values{"siteid": {"1000"}, "isGO": {"OK"}}.Encode()
	r = httptest.NewRequest("POST", "http://example.test"+frontend.LogoutPath, strings.NewReader(body))
	r.RemoteAddr = "198.51.100.7:3210"
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
	result, err = service.LoadLogoutPage(context.Background(), r)
	if err != nil || result.RedirectURL == "" || persistence.calls != 1 || len(result.SetCookies) < 2 {
		t.Fatalf("source logout transition: %+v %v", result, err)
	}
	r, _ = nativePageRequest(t, frontend.LogoutPath, true, "")
	result, err = service.LoadLogoutPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.LogoutDenied || persistence.calls != 1 {
		t.Fatalf("revoked SID was accepted again: %+v %v", result, err)
	}
}

func TestNativeMemberPagesMissingSessionAndClosedConfigurationFailEarly(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	r, values := nativePageRequest(t, frontend.LogoutPath, false, "")
	if _, err := s.PrepareNativeLogoutPage(context.Background(), r, values, nil); err == nil {
		t.Fatal("missing same request Session allowed")
	}
	s.Settings = nativePageTestSettings(t, map[string]string{"KL_CloseWeb_Tip": "Maintenance"})
	_, err := s.PrepareNativeLogoutPage(context.Background(), r, values, session)
	if !errors.Is(err, ErrNativeMemberPagePending) || len(f.envelope.siteReads) != 0 {
		t.Fatalf("closed config reached data work: %v", err)
	}
}
