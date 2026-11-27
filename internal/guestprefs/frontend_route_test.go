package guestprefs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type languagePageFunc func(context.Context, *http.Request) (frontend.GuestLanguageResult, error)

func (f languagePageFunc) LoadGuestLanguagePage(ctx context.Context, r *http.Request) (frontend.GuestLanguageResult, error) {
	return f(ctx, r)
}

func TestNativeGuestLanguageBackURLUsesOriginalDoubleDecodeBoundary(t *testing.T) {
	values, err := legacy.ParseRequestValues("backurl=%252Fwapindex.html%253Fsiteid%253D1000%2526classid%253D0", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	got, err := LanguageBackURL(values.Query)
	want := "/wapindex.html?siteid=1000&classid=0"
	if err != nil || got != want {
		t.Fatalf("source backurl = %q, %v; want %q", got, err, want)
	}
}

type guestLanguageHomeStub struct{}

func (guestLanguageHomeStub) LoadHomepagePage(context.Context, *http.Request) (frontend.HomepageResult, error) {
	return frontend.HomepageResult{}, nil
}

type guestLanguageLoginStub struct{}

func (guestLanguageLoginStub) LoadLoginPage(context.Context, *http.Request) (frontend.LoginResult, error) {
	return frontend.LoginResult{}, nil
}

type guestLanguageMyFileStub struct{}

func (guestLanguageMyFileStub) LoadMyFilePage(context.Context, *http.Request) (frontend.MyFileResult, error) {
	return frontend.MyFileResult{}, nil
}

type guestLanguageLogoutStub struct{}

func (guestLanguageLogoutStub) LoadLogoutPage(context.Context, *http.Request) (frontend.LogoutResult, error) {
	return frontend.LogoutResult{}, nil
}

func TestGuestLanguageNativeRouteRendersOriginalVersionOneBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		version, sid, wantBranch string
		custom                   bool
	}{{"1", "-1-29-1-804-360", "<p><b>请选择:</b><br/>", false},
		{"3", "membertoken-3-29-1-0-320", `<div class="subtitle"><b>请选择:</b></div>`, true}} {
		view := frontend.GuestLanguageView{PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: tc.sid, SiteName: "site", Lang: "0"},
			Outcome: frontend.GuestLanguageReady, Version: tc.version, Title: "多国语言", Prompt: "请选择"}
		for _, choice := range []struct{ code, label string }{{"0", "中文简体"}, {"1", "中文繁体"}, {"2", "English"}} {
			parts := strings.Split(tc.sid, "-")
			parts[3] = choice.code
			query := url.Values{"siteid": {"1000"}, "classid": {"0"}, "sid": {strings.Join(parts, "-")}}
			view.Choices = append(view.Choices, frontend.GuestLanguageChoice{Code: choice.code, Label: choice.label, URL: "/wapindex.html?" + query.Encode()})
		}
		if tc.custom {
			view.CustomLayout = &frontend.NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}<style>.qa-shell{max-width:100%;}</style></head><body class="kl-native source-layout">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
			var direct strings.Builder
			if err := frontend.RenderGuestLanguage(&direct, view); err != nil {
				t.Fatalf("custom layout direct render: %v", err)
			}
		}
		service := languagePageFunc(func(context.Context, *http.Request) (frontend.GuestLanguageResult, error) {
			return frontend.GuestLanguageResult{Status: http.StatusOK, View: view}, nil
		})
		front, err := frontend.NewSiteFrontend(guestLanguageHomeStub{}, guestLanguageLoginStub{}, guestLanguageMyFileStub{}, guestLanguageLogoutStub{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := front.InstallGuestLanguage(service); err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		if err := front.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, frontend.GuestLanguagePath+"?siteid=1000", nil))
		body := response.Body.String()
		if response.Code != http.StatusOK || !strings.Contains(body, tc.wantBranch) ||
			strings.Index(body, "中文简体") > strings.Index(body, "中文繁体") || strings.Index(body, "中文繁体") > strings.Index(body, "English") {
			t.Fatalf("version %s native language page = %d: %s", tc.version, response.Code, body)
		}
		if tc.custom && (!strings.Contains(body, "source-layout") || !strings.Contains(body, "membertoken-3-29-2-0-320")) {
			t.Fatalf("custom member language template dropped its shell/SID: %s", body)
		}
	}
}
