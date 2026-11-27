package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminAddFixture struct {
	page          NativeAdminUserAddPage
	trace         []string
	input         repository.RegistrationInput
	source        *auth.SiteInfo
	policy        repository.RegistrationConfig
	failWrite     bool
	nicknameScope int64
}

func (f *nativeAdminAddFixture) PrepareNativeAdminUserAddPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeAdminUserAddPage, error) {
	f.trace = append(f.trace, "page")
	return f.page, nil
}
func (f *nativeAdminAddFixture) AdminUserAddPolicy(_ context.Context, site int64) (repository.RegistrationConfig, error) {
	if site != 1000 {
		return repository.RegistrationConfig{}, errors.New("wrong source")
	}
	f.trace = append(f.trace, "policy")
	return f.policy, nil
}
func (f *nativeAdminAddFixture) RegistrationNameExists(context.Context, string) (bool, error) {
	f.trace = append(f.trace, "username")
	return false, nil
}
func (f *nativeAdminAddFixture) RegistrationNicknameExists(_ context.Context, site int64, nickname string) (bool, error) {
	want := f.nicknameScope
	if want == 0 {
		want = 2000
	}
	if site != want || nickname != "newnick" {
		return false, errors.New("wrong nickname scope")
	}
	f.trace = append(f.trace, "nickname")
	return false, nil
}
func (f *nativeAdminAddFixture) AddAdminUser(_ context.Context, in repository.RegistrationInput, site *auth.SiteInfo) (repository.NativeAdminUserAddWriteResult, error) {
	f.trace = append(f.trace, "write")
	f.input, f.source = in, site
	out := repository.NativeAdminUserAddWriteResult{UserID: 2042, Attempted: true}
	if f.failWrite {
		return out, errors.New("controlled continuation failure")
	}
	out.Completed = true
	out.User = &repository.AdminManagedUser{UserID: 2042, SiteID: in.SiteID, Values: map[string]string{"managerlvl": "02"}}
	return out, nil
}

type nativeAdminAddIdentityFixture struct {
	record auth.NativeMemberIdentityRecord
}

func (f nativeAdminAddIdentityFixture) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if site != f.record.SiteID || user != f.record.UserID {
		return nil, nil
	}
	r := f.record
	return &r, nil
}

func nativeAdminAddTestService(t *testing.T) (NativeAdminUserAddService, *nativeAdminAddFixture) {
	t.Helper()
	password, err := legacy.MD5Text(legacy.TextFromString("admin-pass"))
	if err != nil {
		t.Fatal(err)
	}
	sid, err := legacy.EncodeSIDPayload("1000_8_01001_unused_ABCD1234EFGH5678")
	if err != nil {
		t.Fatal(err)
	}
	verified, err := (auth.NativeMemberIdentityService{Store: nativeAdminAddIdentityFixture{auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: password, ManagerLevel: legacy.TextFromString("00"), SIDTimeOut: legacy.TextFromString("ABCD1234EFGH5678")}}}).Verify(context.Background(), 1000, legacy.TextFromString(sid))
	if err != nil || verified.Member == nil {
		t.Fatalf("sealed identity: %v", err)
	}
	f := &nativeAdminAddFixture{policy: repository.RegistrationConfig{IsClose: 1, MinimumUsernameSize: 3}}
	f.page = NativeAdminUserAddPage{Context: frontend.PageContext{SiteID: "1000", ClassID: "0", SiteName: "source", Lang: "0", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember, LoginURL: frontend.LoginPath + "?siteid=1000", MyFileURL: frontend.MyFilePath + "?siteid=1000", LogoutURL: frontend.LogoutPath + "?siteid=1000", RegistrationPendingReason: "not registered in this fixture"}}, Site: &auth.SiteInfo{UserID: 1000, SiteName: "source", MailServerPassWord: "7", MaxPerPageContent: 20}, User: &auth.UserInfo{UserID: 1001, SiteID: 1000, ManagerLevel: "00", Password: password.String()}, Identity: verified.Member, Access: NativeMemberLoginAllowed, Filter: legacy.NativeMemberInputFilter{HasSite: true, Manager01: true, Manager04: true}, ClientIP: "127.0.0.1", HTTPStart: "http://example.test/", DeploymentVersion: "2"}
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	var sessionNumber int
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { sessionNumber++; return fmt.Sprintf("%024x", sessionNumber), nil })
	if err != nil {
		t.Fatal(err)
	}
	zero, version := "0", "2"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_RegUser_CheckCode": &zero, "KL_VERSION": &version})
	if err != nil {
		t.Fatal(err)
	}
	s := NativeAdminUserAddService{Pages: f, Store: f, Sessions: sessions, Settings: settings, TickCount: func() (int32, error) { return 123, nil }, Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}, Gate: auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return now, nil }, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}}, PasswordPresentation: func(page frontend.PageContext, custom *frontend.NativePageLayout, prompt *frontend.MemberPasswordPrompt, rejected bool) (frontend.AdminUserAddResult, error) {
		status, outcome := http.StatusOK, frontend.AdminUserAddOutcome("PASSWORD_REQUIRED")
		if rejected {
			status, outcome = http.StatusForbidden, frontend.AdminUserAddOutcome("PASSWORD_REJECTED")
		}
		return frontend.AdminUserAddResult{Status: status, View: frontend.AdminUserAddView{PageContext: page, CustomLayout: custom, Outcome: outcome, PasswordPrompt: prompt}}, nil
	}, SendEmail: func(email, nickname, site, title, content string, html bool) string {
		if email != "opaque-email" || nickname != "newnick" || site != "source" || !strings.Contains(content, " pass ") || html {
			t.Fatal("mail input drift")
		}
		f.trace = append(f.trace, "mail")
		return "controlled-dispatch-result"
	}}
	return s, f
}

func nativeAdminAddTestRequest(method string, form url.Values, cookies []*http.Cookie) *http.Request {
	r := httptest.NewRequest(method, "http://example.test/admin/add-user.html?siteid=1000&classid=0", strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	return r
}

func nativeAdminAddTestForm(t *testing.T, s NativeAdminUserAddService) (url.Values, []*http.Cookie) {
	t.Helper()
	required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
	if err != nil || required.View.PasswordPrompt == nil {
		t.Fatalf("required password: %v", err)
	}
	password := url.Values{"needpassword": {"admin-pass"}, "go": {"confirm"}}
	for _, field := range required.View.PasswordPrompt.HiddenFields {
		password.Set(field.Name, field.Value)
	}
	cookies := nativeAdminAddFinalCookies(t, required.SetCookies)
	r := nativeAdminAddTestRequest(http.MethodPost, password, cookies)
	r.URL.RawQuery = ""
	authorized, err := s.LoadAdminUserAddPage(context.Background(), r)
	if err != nil || authorized.Status != http.StatusSeeOther || !reflect.DeepEqual(authorized.View, frontend.AdminUserAddView{}) {
		t.Fatalf("password-only POST: %v", err)
	}
	cookies = append(cookies, nativeAdminAddFinalCookies(t, authorized.SetCookies)...)
	out, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, cookies))
	if err != nil || out.View.Form == nil {
		t.Fatalf("admitted form: %v", err)
	}
	cookies = append(cookies, nativeAdminAddFinalCookies(t, out.SetCookies)...)
	form := url.Values{"action": {"goadd"}, "csrf": {out.View.Form.CSRF}, "tousername": {"newuser"}, "tonickname": {"newnick"}, "topassword": {" pass "}, "tomobile": {"13"}, "tosex": {"2"}, "toemail": {"opaque-email"}, "tositeid": {"2000"}, "codecheck": {out.View.Form.Challenge[:4]}, "codechecks": {out.View.Form.Challenge}}
	return form, cookies
}

func TestNativeAdminUserAddRealAdmissionToOneResponseReceipt(t *testing.T) {
	s, f := nativeAdminAddTestService(t)
	form, cookies := nativeAdminAddTestForm(t, s)
	f.trace = nil
	out, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodPost, form, cookies))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.trace, []string{"page", "policy", "username", "nickname", "write", "mail"}) {
		t.Fatalf("trace %v", f.trace)
	}
	if f.input.SiteID != 2000 || f.source.UserID != 1000 || f.input.Password != " pass " || f.input.Sex != "2" || f.input.InviteMode || f.input.Mobile != "13" {
		t.Fatal("original admin write drift")
	}
	if out.View.Outcome != frontend.AdminUserAddCreated || out.View.Form != nil || out.View.Receipt == nil || out.View.Receipt.CreatedPassword != " pass " || out.View.Receipt.MailResult != "controlled-dispatch-result" {
		t.Fatal("receipt is not current successful submission")
	}
	if out.RedirectURL != "" {
		t.Fatal("password-bearing success redirected")
	}
	for _, cookie := range out.SetCookies {
		if strings.Contains(cookie, "pass") {
			t.Fatal("password persisted to cookie")
		}
	}
}

func TestNativeAdminUserAddPartialWriteHasNoFormReceiptMailOrRetry(t *testing.T) {
	s, f := nativeAdminAddTestService(t)
	form, cookies := nativeAdminAddTestForm(t, s)
	f.trace, f.failWrite = nil, true
	out, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodPost, form, cookies))
	var failure *NativeAdminUserAddError
	if !errors.As(err, &failure) || !failure.RetryForbidden || failure.UserID != 2042 {
		t.Fatalf("partial write: %v", err)
	}
	if !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) {
		t.Fatal("failed write exposed retry form or receipt")
	}
	if !reflect.DeepEqual(f.trace, []string{"page", "policy", "username", "nickname", "write"}) {
		t.Fatalf("trace %v", f.trace)
	}
}

func TestNativeAdminUserAddCSRFAndPasswordGatePrecedePrivatePolicy(t *testing.T) {
	s, f := nativeAdminAddTestService(t)
	prompt, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
	if err != nil || prompt.View.Outcome != frontend.AdminUserAddOutcome("PASSWORD_REQUIRED") || prompt.View.PasswordPrompt == nil || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatalf("password gate: %v %v", err, f.trace)
	}
	form, cookies := nativeAdminAddTestForm(t, s)
	f.trace = nil
	form.Set("csrf", "wrong")
	_, err = s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodPost, form, cookies))
	if !errors.Is(err, ErrNativeAdminUserAddDenied) || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatalf("CSRF: %v %v", err, f.trace)
	}
}

func TestNativeAdminUserAddTargetNonNumericAndNameOrder(t *testing.T) {
	if target, err := nativeAdminUserAddTarget(1000, "00", "not-a-number"); err != nil || target != 1000 {
		t.Fatalf("target=%d err=%v", target, err)
	}
	if target, err := nativeAdminUserAddTarget(1000, "01", "2000"); err != nil || target != 1000 {
		t.Fatalf("deputy target=%d err=%v", target, err)
	}
	called := false
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { called = true; return 0, nil }}
	if out, err := nativeAdminUserAddNameOutcome("\u4e2d", repository.RegistrationConfig{MinimumUsernameSize: 2}, matching); err != nil || out != "MAXLEN" || called {
		t.Fatal("length did not precede character/culture gates")
	}
	if out, err := nativeAdminUserAddNameOutcome("abc", repository.RegistrationConfig{}, matching); err != nil || out != "HASEXISTUSERNAME" || !called {
		t.Fatal("original culture filter not called")
	}
}

func TestNativeAdminUserAddCookieNavigationRemovesOnlySID(t *testing.T) {
	value, err := nativeAdminUserAddPublicURL("/myfile.html?siteid=1000&classid=0&SID=private&action=actual")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(value)
	if err != nil || u.Query().Get("SID") != "" || u.Query().Get("siteid") != "1000" || u.Query().Get("action") != "actual" {
		t.Fatalf("public URL: %s %v", value, err)
	}
}
