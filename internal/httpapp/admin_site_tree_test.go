package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDesktopAdminSiteTreePermissionAndCase(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Sessions: store}
	router := Router(flow, PendingAuthenticator{})
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []string{"", "02", "03", "04", "01", "00"} {
		session.SetString("Cache:ManagerLvl", level)
		session.SetString("Cache:SiteId", "1000")
		session.SetString("Cache:SID", "token&raw")
		request := httptest.NewRequest(http.MethodGet, "/ADMIN/SITEBASETREE.HTML?siteid=2000", nil)
		request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if level == "00" || level == "01" {
			if response.Code != 200 || !strings.Contains(response.Body.String(), "/admin/siteinfo.html") || !strings.Contains(response.Body.String(), "siteid=1000") || strings.Contains(response.Body.String(), "siteid=2000") || !strings.Contains(response.Body.String(), "token%26raw") {
				t.Fatalf("authorized tree level=%s status=%d", level, response.Code)
			}
		} else if response.Code != 302 || response.Header().Get("Location") != "/admin/sessiontimeout.html?type=01" {
			t.Fatalf("unauthorized tree level=%s status=%d location=%s", level, response.Code, response.Header().Get("Location"))
		}
	}
}

type desktopAdminDispatchTestFlow struct{ PendingLoginFlow }

func (desktopAdminDispatchTestFlow) ServeAdminUserManage(_ context.Context, r *http.Request) (Response, error) {
	return Response{Status: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: []byte(r.Method + ":" + r.URL.RawQuery)}, nil
}

func (desktopAdminDispatchTestFlow) ServeAdminUserModify(ctx context.Context, r *http.Request) (Response, error) {
	return desktopAdminDispatchTestFlow{}.ServeAdminUserManage(ctx, r)
}

func TestDesktopAdminRouteDispatchDoesNotRewriteRequest(t *testing.T) {
	router := Router(desktopAdminDispatchTestFlow{}, PendingAuthenticator{})
	for _, path := range []string{"/admin/usermanage.html", "/ADMIN/USERMODIFY.HTML"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path+"?UserID=2&raw=%2B", nil))
			if w.Code != 200 || w.Body.String() != method+":UserID=2&raw=%2B" {
				t.Fatalf("dispatch %s %s: %d %s", method, path, w.Code, w.Body.String())
			}
		}
	}
}

func TestDesktopAdminSessionTimeoutIsNavigable(t *testing.T) {
	w := httptest.NewRecorder()
	Router(LegacyFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/Admin/SessionTimeout.html", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `/admin/login.html`) {
		t.Fatalf("timeout: %d %s", w.Code, w.Body.String())
	}
}
