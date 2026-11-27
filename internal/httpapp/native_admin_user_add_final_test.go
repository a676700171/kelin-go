package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeAdminAddFinalCookies(t *testing.T, headers []string) []*http.Cookie {
	t.Helper()
	var cookies []*http.Cookie
	for _, header := range headers {
		cookie, err := http.ParseSetCookie(header)
		if err != nil {
			t.Fatal(err)
		}
		cookies = append(cookies, cookie)
	}
	return cookies
}

func TestNativeAdminUserAddFinalOrdinaryManagerCannotChangeWriteSite(t *testing.T) {
	s, fixture := nativeAdminAddTestService(t)
	record := fixture.page.Identity.Record()
	record.ManagerLevel = legacy.TextFromString("01")
	fixture.page.User.ManagerLevel = "01"
	sid, err := legacy.EncodeSIDPayload("1000_8_01001_unused_ABCD1234EFGH5678")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeAdminAddIdentityFixture{record}}).Verify(context.Background(), 1000, legacy.TextFromString(sid))
	if err != nil || identity.Member == nil {
		t.Fatalf("actual verified manager identity: %v", err)
	}
	fixture.page.Identity, fixture.nicknameScope = identity.Member, 1000
	form, cookies := nativeAdminAddTestForm(t, s)
	fixture.trace = nil
	result, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodPost, form, cookies))
	if err != nil || result.View.Outcome != frontend.AdminUserAddCreated || fixture.input.SiteID != 1000 || fixture.source.UserID != 1000 {
		t.Fatalf("manager site escape: %+v %v", result, err)
	}
}

func TestNativeAdminUserAddFinalFreshRoleLockAndIdentityAreRequired(t *testing.T) {
	for _, mode := range []string{"locked", "changed-role", "different-user", "different-site"} {
		t.Run(mode, func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			switch mode {
			case "locked":
				fixture.page.User.LockUser = 1
			case "changed-role":
				fixture.page.User.ManagerLevel = "02"
			case "different-user":
				fixture.page.User.UserID++
			case "different-site":
				fixture.page.User.SiteID++
			}
			result, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
			if !errors.Is(err, ErrNativeAdminUserAddDenied) || !reflect.DeepEqual(result, frontend.AdminUserAddResult{}) || !reflect.DeepEqual(fixture.trace, []string{"page"}) {
				t.Fatal("unconfirmed actor read private policy or obtained form")
			}
		})
	}
}

func TestNativeAdminUserAddFinalPasswordPromptAndIsolatedAuthorize(t *testing.T) {
	s, fixture := nativeAdminAddTestService(t)
	required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
	if err != nil || required.Status != http.StatusOK || required.View.PasswordPrompt == nil {
		t.Fatalf("required prompt: %v", err)
	}
	prompt := required.View.PasswordPrompt
	if prompt.FormActionURL != frontend.AdminUserAddPath || prompt.ClientIP != fixture.page.ClientIP || !prompt.ShowDisableHint {
		t.Fatal("original common prompt context changed")
	}
	form := url.Values{"needpassword": {"admin-pass"}, "go": {"confirm"}}
	for _, field := range prompt.HiddenFields {
		if strings.EqualFold(field.Name, "sid") || strings.Contains(strings.ToLower(field.Name), "password") {
			t.Fatal("prompt reflected a credential")
		}
		form.Set(field.Name, field.Value)
	}
	if len(prompt.HiddenFields) != 3 || form.Has("action") || form.Get("csrf") == "" || form.Get("siteid") != "1000" || form.Get("classid") != "0" {
		t.Fatal("prompt hidden admission incomplete")
	}
	cookies := nativeAdminAddFinalCookies(t, required.SetCookies)
	request := nativeAdminAddTestRequest(http.MethodPost, form, cookies)
	request.URL.RawQuery = ""
	fixture.trace = nil
	result, err := s.LoadAdminUserAddPage(context.Background(), request)
	if err != nil || result.Status != http.StatusSeeOther || !reflect.DeepEqual(result.View, frontend.AdminUserAddView{}) {
		t.Fatalf("authorize: %+v %v", result, err)
	}
	if !reflect.DeepEqual(fixture.trace, []string{"page"}) {
		t.Fatalf("password POST reached private policy or DML: %v", fixture.trace)
	}
	u, err := url.Parse(result.RedirectURL)
	if err != nil || u.Path != frontend.AdminUserAddPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "0" || u.Query().Has("sid") || u.Query().Has("needpassword") {
		t.Fatal("authorize redirect carries private data")
	}
	if len(result.SetCookies) != 1 {
		t.Fatal("actual management cookie missing")
	}
	for _, header := range result.SetCookies {
		if strings.Contains(header, "admin-pass") {
			t.Fatal("management password persisted")
		}
	}
}

func TestNativeAdminUserAddFinalRejectedPasswordAndNoBusinessFields(t *testing.T) {
	for _, mode := range []string{"wrong-password", "wrong-csrf", "mixed-newuser", "mixed-goadd", "query-password", "duplicate-encoded-sid"} {
		t.Run(mode, func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			form := url.Values{"needpassword": {"wrong"}, "go": {"confirm"}}
			for _, field := range required.View.PasswordPrompt.HiddenFields {
				form.Set(field.Name, field.Value)
			}
			if mode == "wrong-csrf" {
				form.Set("csrf", "wrong")
			}
			if mode == "mixed-newuser" {
				form.Set("tousername", "forged")
			}
			if mode == "mixed-goadd" {
				form.Set("action", "goadd")
			}
			r := nativeAdminAddTestRequest(http.MethodPost, form, nativeAdminAddFinalCookies(t, required.SetCookies))
			r.URL.RawQuery = ""
			if mode == "query-password" {
				r.URL.RawQuery = "needpassword=admin-pass"
			}
			if mode == "duplicate-encoded-sid" {
				r.URL.RawQuery = "sid=&%73ID=private"
			}
			fixture.trace = nil
			out, err := s.LoadAdminUserAddPage(context.Background(), r)
			if mode == "wrong-password" {
				if err != nil || out.Status != http.StatusForbidden || out.View.Outcome != frontend.AdminUserAddOutcome("PASSWORD_REJECTED") || out.View.PasswordPrompt == nil || out.View.Form != nil || out.View.Receipt != nil {
					t.Fatalf("wrong password: %+v %v", out, err)
				}
			} else if err == nil || !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) {
				t.Fatal("mixed/forged password input accepted")
			}
			for _, stage := range fixture.trace {
				if stage != "page" {
					t.Fatalf("denied password reached %s", stage)
				}
			}
		})
	}
}

func TestNativeAdminUserAddFinalCaptchaPreservesPostCodeAndOnlyRedisplaysFailure(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		t.Run(map[bool]string{false: "created", true: "rejected"}[wrong], func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			form, cookies := nativeAdminAddTestForm(t, s)
			one := "1"
			settings, err := legacy.NewAppSettings(map[string]*string{"KL_RegUser_CheckCode": &one})
			if err != nil {
				t.Fatal(err)
			}
			s.Settings = settings
			var session *ASPNETSession
			for _, cookie := range cookies {
				if cookie.Name == ASPNETSessionCookieName {
					value := cookie.Value
					session, _, err = s.Sessions.Open(&value)
				}
			}
			if err != nil || session == nil {
				t.Fatalf("session: %v", err)
			}
			issued := 0
			s.CaptchaImage = func(_ context.Context, _ *http.Request, challenge string) (*frontend.BookViewImage, error) {
				issued++
				if !session.SetString("CheckCode", "I123") {
					return nil, errors.New("no real test session")
				}
				return &frontend.BookViewImage{URL: NativePublicCaptchaRequestImagePath + "?" + url.Values{"r": {challenge}}.Encode(), Alt: "captcha"}, nil
			}
			get, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, cookies))
			if err != nil || get.View.Form == nil || get.View.Form.CaptchaImage == nil || issued != 1 {
				t.Fatalf("GET image: %v", err)
			}
			form.Set("csrf", get.View.Form.CSRF)
			form.Set("codechecks", get.View.Form.Challenge)
			form.Set("codecheck", "I123")
			if wrong {
				form.Set("codecheck", "wrong")
			}
			issued, fixture.trace = 0, nil
			out, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodPost, form, cookies))
			if err != nil {
				t.Fatal(err)
			}
			if wrong {
				if out.View.Outcome != frontend.AdminUserAddCaptchaError || out.View.Form == nil || out.View.Form.CaptchaImage == nil || issued != 1 || !reflect.DeepEqual(fixture.trace, []string{"page", "policy"}) {
					t.Fatal("rejected captcha did not reissue after validation only")
				}
			} else if out.View.Outcome != frontend.AdminUserAddCreated || issued != 0 || out.View.Form != nil || out.View.Receipt == nil {
				t.Fatal("successful POST rotated captcha or lost receipt")
			}
		})
	}
}

func TestNativeAdminUserAddFinalScalarsAndRequiredPresenter(t *testing.T) {
	for _, query := range []string{"sid=", "%73id=private", "siteid=1000&SITEID=1000", "siteid=1000&siteid=2000"} {
		values, err := legacy.ParseRequestValues(query, nil, "utf-8")
		if err != nil || nativeAdminUserAddRequestScalars(values) {
			t.Fatalf("duplicate/private scalar accepted: %s %v", query, err)
		}
	}
	s, fixture := nativeAdminAddTestService(t)
	s.PasswordPresentation = nil
	out, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
	if err == nil || !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) || len(fixture.trace) != 0 {
		t.Fatal("missing real presenter performed admission")
	}
}
