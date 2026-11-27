package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkAdminList00PasswordFrame() *auth.WAPLinkAdminList00State {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminList00State(x("fixture"))
	s.LinkPaths.AdminList00 = nativeWAPLinkAdminList00Path
	s.SiteID, s.ClassID = x("+01000"), x("005")
	s.Site = &auth.WAPUserModel{UserID: 1000}
	s.Class = &auth.WAPClassModel{UserID: 1000, ClassID: 5}
	return s
}

type linkAdminList00PasswordResponse struct {
	body string
	end  error
}

func (r *linkAdminList00PasswordResponse) WriteObject(body *auth.WAPTextBuffer) error {
	return r.WriteString(body.Text)
}

func (r *linkAdminList00PasswordResponse) WriteString(body legacy.Text) error {
	r.body += body.String()
	return nil
}

func (r *linkAdminList00PasswordResponse) End() error { return r.end }

func TestWAPLinkAdminList00NativePasswordPrompt(t *testing.T) {
	x := legacy.TextFromString
	for _, tt := range []struct {
		name, ver string
		want      []string
	}{
		{"HTML", "2", []string{
			`<form name="go" action="/link/admin_userlistwap00.html" method="post">`,
			`<input type="hidden" name="siteid" value="1000" />`, `<input type="hidden" name="classid" value="5" />`,
			`<input type="password" name="needpassword" value=""/>`, `<input type="hidden" name="sid" value="session&amp;fixture" />`,
		}},
		{"WML", "1", []string{
			`<go href="/link/admin_userlistwap00.html?siteid=1000&amp;classid=5" method="post" accept-charset="utf-8">`,
			`<postfield name="needpassword" value="$(needpassword)" />`, `<postfield name="sid" value="session&amp;fixture" />`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := linkAdminList00PasswordFrame()
			s.Ver, s.HTTPStart, s.SID = x(tt.ver), x("https://fixture.test/"), x("session&fixture")
			targets, err := nativeWAPLinkAdminList00PasswordTargets(s)
			if err != nil {
				t.Fatal(err)
			}
			r := &linkAdminList00PasswordResponse{end: errors.New("fixture End")}
			err = auth.ShowWAPLiveNeedPassword(s.WAPLoadBodyState, x("fixture tip"), x("/old.aspx?action=gocheckall&needpassword=query-fixture"), auth.WAPMessageSteps{
				NativePasswordTargets: targets,
				GetLang:               func(v legacy.Text) (legacy.Text, error) { return v, nil },
				Top:                   func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil },
				Down:                  func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil },
				View:                  func(legacy.Text) (legacy.Text, error) { return x(""), nil },
				Response:              func() (auth.WAPMessageResponse, error) { return r, nil },
			})
			if !errors.Is(err, r.end) {
				t.Fatal("prompt did not terminate", err)
			}
			for _, fragment := range append(tt.want, `href="/?siteid=1000&amp;classid=0"`) {
				if !strings.Contains(r.body, fragment) {
					t.Fatalf("missing %q from %s", fragment, r.body)
				}
			}
			for _, forbidden := range []string{".aspx", "gocheckall", "query-fixture", "fixture.test"} {
				if strings.Contains(r.body, forbidden) {
					t.Fatalf("untrusted target fragment %q was rendered", forbidden)
				}
			}
		})
	}
}

func TestWAPLinkAdminList00NativePasswordTargetsRejectUnverifiedScope(t *testing.T) {
	for _, path := range []string{
		"https://fixture.test/link/admin_userlistwap00.html", "//fixture.test/admin.html", "/link/Admin_UserListWAP00.html", "/link/admin_userlistwap00.aspx",
		"/link/../admin.html", "/link/%2e%2e/admin.html", nativeWAPLinkAdminList00Path + "?action=review", nativeWAPLinkAdminList00Path + "#fragment",
	} {
		if _, err := auth.NewWAPNativePasswordTargets(path, "/", 1000, 5); !errors.Is(err, auth.ErrWAPMessageQuery) {
			t.Errorf("accepted abnormal submit path %q: %v", path, err)
		}
		if _, err := auth.NewWAPNativePasswordTargets(nativeWAPLinkAdminList00Path, path, 1000, 5); !errors.Is(err, auth.ErrWAPMessageQuery) {
			t.Errorf("accepted abnormal home path %q: %v", path, err)
		}
	}
	for _, change := range []func(*auth.WAPLinkAdminList00State){
		func(s *auth.WAPLinkAdminList00State) { s.LinkPaths.AdminList00 = "/link/another.html" },
		func(s *auth.WAPLinkAdminList00State) { s.SiteID = legacy.TextFromString("2000") },
		func(s *auth.WAPLinkAdminList00State) { s.ClassID = legacy.TextFromString("6") },
		func(s *auth.WAPLinkAdminList00State) { s.Class.UserID = 2000 },
	} {
		s := linkAdminList00PasswordFrame()
		change(s)
		if _, err := nativeWAPLinkAdminList00PasswordTargets(s); !errors.Is(err, errWAPLinkAdminList00Denied) {
			t.Errorf("accepted unverified page scope: %v", err)
		}
	}
}

func TestWAPLinkAdminList00NativePasswordReadsPostBodyOnly(t *testing.T) {
	for _, tt := range []struct {
		name, method, form, want string
		wantError                bool
	}{
		{"query on GET", http.MethodGet, "", "", false},
		{"query on POST", http.MethodPost, "", "", false},
		{"password in body", http.MethodPost, "needpassword=body-fixture&action=fixture", "body-fixture", false},
		{"empty body field", http.MethodPost, "needpassword=", "", false},
		{"duplicate body fields", http.MethodPost, "needpassword=one&NeedPassword=two", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(tt.method, nativeWAPLinkAdminList00Path+"?needpassword=query-fixture", strings.NewReader(tt.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
				if len(values.Query) != 0 || len(values.Form) != 1 {
					t.Fatal("password filter received unrelated values")
				}
				return values.RawValue(name.String()), nil
			}})
			value, err := nativeWAPLinkAdminList00PasswordValue(h, legacy.TextFromString("needpassword"))
			if (err != nil) != tt.wantError || value.String() != tt.want {
				t.Fatalf("body-only password selection: value matches=%t, err=%v", value.String() == tt.want, err)
			}
		})
	}
}

func TestWAPLinkAdminList00NativePasswordNavigationProjection(t *testing.T) {
	query := url.Values{"siteid": {"1000"}, "NEEDPASSWORD": {"query-fixture"}, "Csrf": {"query-marker"}}
	form := url.Values{"classid": {"5"}, "NeedPassword": {"form-fixture"}, "cSRF": {"form-marker"}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, nativeWAPLinkAdminList00Path+"?"+query.Encode(), strings.NewReader(form.Encode()))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{PageURLValues: nativeWAPLinkAdminPageURLValues})
	target, err := h.PageURL(legacy.TextFromString("1000"))
	if err != nil || target.String() != "link/admin_userlistwap00.html?siteid=1000&amp;classid=5" {
		t.Fatal("navigation projection must retain IDs and no private controls", err)
	}
	values, err := h.Values()
	if err != nil || values.Query.Get("needpassword").String() != "query-fixture" || values.Query.Get("csrf").String() != "query-marker" ||
		values.Form.Get("needpassword").String() != "form-fixture" || values.Form.Get("csrf").String() != "form-marker" {
		t.Fatal("navigation projection changed raw validation inputs", err)
	}
}
