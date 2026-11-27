package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminList00NativeGate(t *testing.T) {
	x := legacy.TextFromString
	challenge := errors.New("password challenge not satisfied")
	for _, tc := range []struct {
		name, user, level  string
		passwordResult     error
		want               error
		wantTip, wantCheck int
	}{
		{name: "guest cannot pass a returning login handler", user: "0", level: "00", want: errWAPLinkAdminList00Denied},
		{name: "site admin cannot pass a returning denial tip", user: "7", level: "01", want: errWAPLinkAdminList00Denied, wantTip: 1},
		{name: "similar level is not 00", user: "7", level: "000", want: errWAPLinkAdminList00Denied, wantTip: 1},
		{name: "invalid effective identity", user: "not-numeric", level: "00", want: errWAPLinkAdminList00Denied},
		{name: "challenge error is terminal", user: "7", level: "00", passwordResult: challenge, want: challenge, wantCheck: 1},
		{name: "logged in and confirmed", user: "7", level: "00", wantCheck: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tips, checks := 0, 0
			err := checkWAPLinkAdminList00Access(x(tc.user), x(tc.level), x("/link/admin_userlistwap00.html"), auth.WAPLinkSuperAdminSteps{
				IsLogin:  func(_, _ legacy.Text) error { return nil },
				URLtoWAP: auth.AdminLayoutURLtoWAP,
				GetLang:  func(v legacy.Text) (legacy.Text, error) { return v, nil },
				ShowTip:  func(_, _ legacy.Text) error { tips++; return nil },
				NeedPassword: func() error {
					checks++
					return tc.passwordResult
				},
			})
			if !errors.Is(err, tc.want) || tips != tc.wantTip || checks != tc.wantCheck {
				t.Fatalf("gate: err=%v, tips=%d, challenges=%d", err, tips, checks)
			}
		})
	}
}

func TestWAPLinkAdminList00NativeStorageRequiresAdmission(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminList00State(x("fixture"))
	p := (LegacyFlow{}).bindLinkAdminList00Page(context.Background(), s, &WAPHomepageHTTP{}, auth.WAPHomepageSteps{})
	if _, err := p.NewLink(s.InstanceName); !errors.Is(err, errWAPLinkAdminList00Denied) {
		t.Fatalf("link owner without admission: %v", err)
	}
	if _, err := p.GetListCount(nil, x("1=1")); !errors.Is(err, errWAPLinkAdminList00Denied) {
		t.Fatalf("cross-site count without admission: %v", err)
	}
	if _, err := p.ListVo(nil, 10, 1, x("1=1"), x("*"), x("id"), 10, 1); !errors.Is(err, errWAPLinkAdminList00Denied) {
		t.Fatalf("cross-site list without admission: %v", err)
	}
	if _, err := p.UpdateSQL(nil, nil); !errors.Is(err, errWAPLinkAdminList00Denied) {
		t.Fatalf("review without admission: %v", err)
	}
	if err := p.SetTotal(x("1000"), x("0"), 10); !errors.Is(err, errWAPLinkAdminList00Denied) {
		t.Fatalf("class total without admission: %v", err)
	}
}

func TestWAPLinkAdminList00NativeLoginReturnsToRead(t *testing.T) {
	x := legacy.TextFromString
	const path = "/link/admin_userlistwap00.html"
	redirect, err := nativeWAPLinkAdminList00Login(path, x("1000"), x("5"))
	if err != nil {
		t.Fatal(err)
	}
	login, err := url.Parse(redirect.String())
	if err != nil || login.Path != frontend.LoginPath {
		t.Fatalf("login redirect: %q, %v", redirect.String(), err)
	}
	back, err := url.QueryUnescape(login.Query().Get("backurl"))
	if err != nil || back != path+"?classid=5&siteid=1000" {
		t.Fatalf("redirect continuation: %q, %v", back, err)
	}
	for _, bad := range []string{"/link/admin_userlistWAP00.aspx", "https://fixture.test/link/admin_userlistwap00.html", path + "?action=gocheckall"} {
		if _, err := nativeWAPLinkAdminList00Login(bad, x("1000"), x("5")); err == nil {
			t.Fatalf("unexpected login continuation target: %q", bad)
		}
	}
}

func TestWAPLinkAdminList00NativeWriteGateBeforeLifecycle(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, method, query, form string
		user                      int64
		level                     string
	}{
		{"get-mutation", "GET", "action=gocheck&id=12&state=1", "", 3, "00"},
		{"forged-post", "POST", "", "siteid=1000&classid=0&action=gocheck&id=12&ishidden=1&csrf=" + strings.Repeat("0", 64), 3, "00"},
		{"invalid-loaded-user", "GET", "", "", 4, "00"},
		{"invalid-loaded-role", "GET", "", "", 3, "01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(tc.method, nativeWAPLinkAdminList00Path+"?"+tc.query, strings.NewReader(tc.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			s := auth.NewWAPLinkAdminList00State(x("fixture"))
			s.SiteID, s.ClassID, s.UserID, s.SID1 = x("1000"), x("0"), x("3"), x("test-session")
			s.LinkPaths.AdminList00 = nativeWAPLinkAdminList00Path
			s.User = &auth.WAPUserModel{UserID: tc.user, ManagerLevel: x(tc.level)}
			p := (LegacyFlow{}).bindLinkAdminList00Page(context.Background(), s, NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.WAPHomepageSteps{})
			if err := p.SuperAdmin(x("3"), x("00"), x("/")); !errors.Is(err, errWAPLinkAdminList00Denied) {
				t.Fatalf("unverified request reached lifecycle: %v", err)
			}
		})
	}
}
