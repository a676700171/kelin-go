package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func nativeAdminAddABIPasswordForm(t *testing.T, result frontend.AdminUserAddResult) url.Values {
	t.Helper()
	if result.View.PasswordPrompt == nil {
		t.Fatal("actual password prompt missing")
	}
	form := url.Values{"needpassword": {"admin-pass"}, "go": {"confirm"}}
	for _, field := range result.View.PasswordPrompt.HiddenFields {
		form.Set(field.Name, field.Value)
	}
	return form
}

func TestNativeAdminUserAddPasswordABIActualFrontendPromptAndOriginalControls(t *testing.T) {
	for _, withButton := range []bool{true, false} {
		t.Run(map[bool]string{true: "original-submit", false: "password-without-button-value"}[withButton], func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
			if err != nil || required.Status != http.StatusOK {
				t.Fatalf("required: %v", err)
			}
			if len(required.View.PasswordPrompt.HiddenFields) != 3 {
				t.Fatal("prompt has extra hidden binding")
			}
			var rendered bytes.Buffer
			if err := frontend.RenderAdminUserAdd(&rendered, required.View); err != nil {
				t.Fatalf("approved frontend rejected real prompt: %v", err)
			}
			for _, control := range []string{`name="needpassword"`, `name="go"`, `name="siteid"`, `name="classid"`, `name="csrf"`} {
				if !strings.Contains(rendered.String(), control) {
					t.Fatalf("original prompt control absent: %s", control)
				}
			}
			for _, forbidden := range []string{`name="action"`, `name="g"`, `name="sid"`, `name="topassword"`, `name="tousername"`, "admin-pass"} {
				if strings.Contains(rendered.String(), forbidden) {
					t.Fatalf("prompt carried forbidden registration/secret data: %s", forbidden)
				}
			}
			form := nativeAdminAddABIPasswordForm(t, required)
			if !withButton {
				form.Del("go")
			}
			r := nativeAdminAddTestRequest(http.MethodPost, form, nativeAdminAddFinalCookies(t, required.SetCookies))
			r.URL.RawQuery = ""
			fixture.trace = nil
			out, err := s.LoadAdminUserAddPage(context.Background(), r)
			if err != nil || out.Status != http.StatusSeeOther || !reflect.DeepEqual(out.View, frontend.AdminUserAddView{}) || len(out.SetCookies) != 1 || !reflect.DeepEqual(fixture.trace, []string{"page"}) {
				t.Fatalf("original password POST reached registration or failed: %+v %v %v", out, err, fixture.trace)
			}
		})
	}
}

func TestNativeAdminUserAddPasswordABIMixedControlsFailBeforeGateAndPolicy(t *testing.T) {
	for _, extra := range []string{"action", "g", "tousername", "tonickname", "topassword", "tomobile", "tosex", "toemail", "tositeid", "codecheck", "codechecks", "goadd"} {
		t.Run(extra, func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			form := nativeAdminAddABIPasswordForm(t, required)
			form.Set(extra, "goadd")
			r := nativeAdminAddTestRequest(http.MethodPost, form, nativeAdminAddFinalCookies(t, required.SetCookies))
			r.URL.RawQuery = ""
			fixture.trace = nil
			out, err := s.LoadAdminUserAddPage(context.Background(), r)
			if !errors.Is(err, ErrNativeAdminUserAddDenied) || !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) || !reflect.DeepEqual(fixture.trace, []string{"page"}) {
				t.Fatalf("mixed password controls accepted: %+v %v %v", out, err, fixture.trace)
			}
		})
	}
}

func TestNativeAdminUserAddPasswordABIMissingPasswordAndQueryControlsAreRejected(t *testing.T) {
	for _, mode := range []string{"go-only", "query-password", "query-go", "query-context", "get-password", "get-go"} {
		t.Run(mode, func(t *testing.T) {
			s, fixture := nativeAdminAddTestService(t)
			required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			form := nativeAdminAddABIPasswordForm(t, required)
			r := nativeAdminAddTestRequest(http.MethodPost, form, nativeAdminAddFinalCookies(t, required.SetCookies))
			r.URL.RawQuery = ""
			switch mode {
			case "go-only":
				form.Del("needpassword")
				r = nativeAdminAddTestRequest(http.MethodPost, form, nativeAdminAddFinalCookies(t, required.SetCookies))
				r.URL.RawQuery = ""
			case "query-password":
				r.URL.RawQuery = "needpassword=admin-pass"
			case "query-go":
				r.URL.RawQuery = "go=confirm"
			case "query-context":
				r.URL.RawQuery = "siteid=1000"
			case "get-password", "get-go":
				r = nativeAdminAddTestRequest(http.MethodGet, nil, nativeAdminAddFinalCookies(t, required.SetCookies))
				if mode == "get-password" {
					r.URL.RawQuery += "&needpassword=admin-pass"
				} else {
					r.URL.RawQuery += "&go=confirm"
				}
			}
			fixture.trace = nil
			out, err := s.LoadAdminUserAddPage(context.Background(), r)
			if !errors.Is(err, ErrNativeAdminUserAddDenied) || !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) || !reflect.DeepEqual(fixture.trace, []string{"page"}) {
				t.Fatalf("non-prompt password controls accepted: %+v %v %v", out, err, fixture.trace)
			}
		})
	}
}

func TestNativeAdminUserAddPasswordABIExistingGateCookieNeverTurnsPasswordPOSTIntoRegistration(t *testing.T) {
	s, fixture := nativeAdminAddTestService(t)
	required, err := s.LoadAdminUserAddPage(context.Background(), nativeAdminAddTestRequest(http.MethodGet, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	form := nativeAdminAddABIPasswordForm(t, required)
	cookies := nativeAdminAddFinalCookies(t, required.SetCookies)
	r := nativeAdminAddTestRequest(http.MethodPost, form, cookies)
	r.URL.RawQuery = ""
	first, err := s.LoadAdminUserAddPage(context.Background(), r)
	if err != nil || first.Status != http.StatusSeeOther {
		t.Fatalf("first authorization: %v", err)
	}
	cookies = append(cookies, nativeAdminAddFinalCookies(t, first.SetCookies)...)
	for _, mixed := range []bool{false, true} {
		post := make(url.Values, len(form))
		for name, values := range form {
			post[name] = append([]string(nil), values...)
		}
		if mixed {
			post.Set("action", "goadd")
			post.Set("tousername", "must-not-create")
		}
		r = nativeAdminAddTestRequest(http.MethodPost, post, cookies)
		r.URL.RawQuery = ""
		fixture.trace = nil
		out, err := s.LoadAdminUserAddPage(context.Background(), r)
		if mixed {
			if !errors.Is(err, ErrNativeAdminUserAddDenied) || !reflect.DeepEqual(out, frontend.AdminUserAddResult{}) {
				t.Fatal("cookie bypassed mixed input rejection")
			}
		} else if err != nil || out.Status != http.StatusSeeOther || !reflect.DeepEqual(out.View, frontend.AdminUserAddView{}) {
			t.Fatalf("existing cookie lost password-only redirect: %v", err)
		}
		if !reflect.DeepEqual(fixture.trace, []string{"page"}) {
			t.Fatalf("password POST read policy or executed registration: %v", fixture.trace)
		}
	}
}
