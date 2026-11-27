package httpapp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDesktopAdminNativeRouteCatalog(t *testing.T) {
	router := Router(LegacyFlow{}, PendingAuthenticator{})
	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	paths := []string{
		"/admin/sitebasetree.html", "/admin/sessiontimeout.html", "/admin/logout.html",
		"/admin/siteinfo.html", "/admin/sitedefaults.html", "/admin/usermanage.html",
		"/admin/usermodify.html", "/admin/forum.html", "/bbs/adduser.html",
		"/admin/admin_wapregsite.html", "/admin/admin_wapreg.html",
		"/admin/modifyadminsite.html",
	}
	if len(desktopAdminRoutes(LegacyFlow{})) != len(paths) {
		t.Fatal("native catalog changed; reconcile explicit acceptance inventory")
	}
	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if !registered[method+" "+path] {
				t.Errorf("missing direct route %s %s", method, path)
			}
			old := strings.TrimSuffix(path, ".html") + ".aspx"
			if registered[method+" "+old] {
				t.Errorf("migrated page still registers ASPX alias: %s %s", method, old)
			}
		}
	}
}

type nativeAdminContextKey struct{}

type nativeAdminProbe struct {
	PendingLoginFlow
	calls int
}

func (f *nativeAdminProbe) ServeAdminUserManage(ctx context.Context, r *http.Request) (Response, error) {
	f.calls++
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return Response{}, err
	}
	cookie, err := r.Cookie("native-session")
	if err != nil {
		return Response{}, err
	}
	if ctx.Value(nativeAdminContextKey{}) != "unchanged" {
		return Response{Status: http.StatusInternalServerError}, nil
	}
	return Response{Status: 201, Header: http.Header{"Content-Type": {"text/plain"}}, Body: []byte(strings.Join([]string{r.Method, r.URL.Path, r.RequestURI, r.URL.RawQuery, cookie.Value, string(body)}, "\n"))}, nil
}

func (f *nativeAdminProbe) ServeAdminUserModify(ctx context.Context, r *http.Request) (Response, error) {
	return f.ServeAdminUserManage(ctx, r)
}

func TestDesktopAdminNativeDispatchPreservesRequest(t *testing.T) {
	flow := &nativeAdminProbe{}
	router := Router(flow, PendingAuthenticator{})
	for _, path := range []string{"/admin/usermanage.html", "/ADMIN/USERMODIFY.HTML"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			target := path + "?x=%2f&x=%2F&back=/stored.aspx"
			body := "nickname=stored.aspx&csrf=token%26value"
			r := httptest.NewRequest(method, target, strings.NewReader(body))
			r = r.WithContext(context.WithValue(r.Context(), nativeAdminContextKey{}, "unchanged"))
			r.AddCookie(&http.Cookie{Name: "native-session", Value: "same-id"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			want := strings.Join([]string{method, path, target, "x=%2f&x=%2F&back=/stored.aspx", "same-id", body}, "\n")
			if w.Code != 201 || w.Body.String() != want || r.URL.Path != path || r.RequestURI != target {
				t.Fatalf("native dispatch changed request %s %s: status=%d body=%q", method, path, w.Code, w.Body.String())
			}
		}
	}
	if flow.calls != 4 {
		t.Fatal("native handler call count", flow.calls)
	}
	for _, path := range []string{"/admin/usermanage.aspx", "/ADMIN/USERMODIFY.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code == 201 || flow.calls != 4 {
				t.Fatalf("retired ASPX invoked migrated handler: %s %s", method, path)
			}
		}
	}
}
