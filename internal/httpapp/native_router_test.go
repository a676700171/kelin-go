package httpapp

import (
	"bytes"
	"errors"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeRegistrarTest func(*gin.Engine) error

func (f nativeRegistrarTest) RegisterNativeRoutes(r *gin.Engine) error { return f(r) }

func TestNativeRouterRejectsOldRoutesAndRegistrarErrors(t *testing.T) {
	failure := errors.New("frontend incomplete")
	for _, registrar := range []NativeRouteRegistrar{
		nativeRegistrarTest(func(r *gin.Engine) error {
			r.GET("/old.aspx", func(c *gin.Context) { c.String(200, "old") })
			return nil
		}),
		nativeRegistrarTest(func(r *gin.Engine) error { r.GET("/admin/login.html", func(c *gin.Context) {}); return nil }),
		nativeRegistrarTest(func(*gin.Engine) error { return failure }),
	} {
		if r, err := NativeRouter(LegacyFlow{}, registrar); err == nil || r != nil {
			t.Fatal("invalid native registrar was accepted")
		}
	}
	if _, err := NativeRouter(nil, nil); err == nil {
		t.Fatal("missing backend accepted")
	}
	r, err := NativeRouter(LegacyFlow{}, nativeRegistrarTest(func(r *gin.Engine) error {
		r.GET("/front/*page", func(c *gin.Context) { c.String(200, "frontend") })
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	// Even a frontend catch-all must not resurrect old business URLs.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/front/unregistered.aspx", nil))
	if w.Code != 404 {
		t.Fatal("wildcard served obsolete URL")
	}
}

func TestNativeRouterCatalogAndNoASPXFallback(t *testing.T) {
	r, err := NativeRouter(LegacyFlow{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(nativeAdminRoutes(LegacyFlow{})) != 21 {
		t.Fatal("native inventory requires reconciliation")
	}
	for _, route := range r.Routes() {
		if strings.Contains(strings.ToLower(route.Path), ".aspx") {
			t.Fatal("native engine registered ASPX")
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodHead} {
		for _, path := range []string{"/admin/login.aspx", "/Admin/Index.aspx", "/bbs/addUser.aspx", "/bbs/ModifyDomain.aspx", "/admin/domain.aspx", "/admin/sms_close.aspx", "/bbs/modifysms_close.aspx", "/wapindex.aspx", "/future.html"} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 404 || w.Header().Get("Location") != "" {
				t.Fatalf("native fallback %s %s: %d", method, path, w.Code)
			}
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/admin/captcha.gif", nil))
		if w.Code != 404 {
			t.Fatal("captcha wrong method served")
		}
	}
}

func TestNativeRouterLoginCaptchaAndUTF8Form(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings := adminAuthenticationTestSettings(t, map[string]string{})
	flow := LegacyFlow{Sessions: store, Users: repository.Users{DB: db, Timeout: 10 * time.Second}, WAPSettings: settings, TickCount: func() (int32, error) { return 123456789, nil }}
	r, err := NativeRouter(flow, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/Admin/Login.html", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), ".aspx") || !strings.Contains(w.Body.String(), `action="/admin/login.html"`) {
		t.Fatal("native login page missing")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("native login Session cookie missing")
	}
	req := httptest.NewRequest("GET", "/admin/captcha.gif", nil)
	req.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	decoded, err := gif.Decode(bytes.NewReader(w.Body.Bytes()))
	if w.Code != 200 || err != nil || decoded.Bounds().Dx() != 70 || decoded.Bounds().Dy() != 20 {
		t.Fatal("native GIF failed", err)
	}
	session, _, err := store.Open(&cookies[0].Value)
	if err != nil {
		t.Fatal(err)
	}
	code, ok := session.GetString("CheckCode")
	want, _ := legacy.NumericCaptchaCode(legacy.NewFrameworkRandom(123456789), 4)
	if !ok || code != want {
		t.Fatal("captcha does not use login Session")
	}
	mock.ExpectQuery("SELECT .* FROM `user` WHERE username").WithArgs("中文管理").WillReturnRows(sqlmock.NewRows([]string{"userid"}))
	form := url.Values{"ActionStatus": {"login"}, "UserName": {"中文管理"}, "Password": {"fixture-secret"}, "CheckCode": {code}}
	req = httptest.NewRequest("POST", "/admin/login.html", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "管理用户名不存在") || strings.Contains(w.Body.String(), "fixture-secret") || strings.Contains(w.Body.String(), ".aspx") {
		t.Fatal("native UTF8 login rejection failed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeRouterShellPermissionsAndFrameTargets(t *testing.T) {
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Sessions: store}
	r, err := NativeRouter(flow, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/admin/index.html", "/admin/top.html", "/admin/left.html"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 302 || w.Header().Get("Location") != "/admin/login.html" {
			t.Fatal("anonymous shell not rejected", path, w.Code)
		}
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	for level, target := range map[string]string{"00": "/visitecount/counttree.html", "01": "/visitecount/counttree.html", "03": "/admin/contenttreesel.html", "04": "/admin/forum.html"} {
		session.SetString("Cache:ManagerLvl", level)
		req := httptest.NewRequest("GET", "/ADMIN/INDEX.HTML", nil)
		req.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `src="`+target+`" name="main"`) || strings.Contains(w.Body.String(), ".aspx") {
			t.Fatal("native frame target wrong", level, w.Code)
		}
	}
	session.SetString("Cache:ManagerLvl", "03")
	req := httptest.NewRequest("GET", "/visitecount/counttree.html", nil)
	req.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 302 || w.Header().Get("Location") != "/admin/sessiontimeout.html?type=01" {
		t.Fatal("statistics permission changed")
	}
}

func TestNativeRouterFrontendAndPublicCSS(t *testing.T) {
	r, err := NativeRouter(LegacyFlow{}, nativeRegistrarTest(func(r *gin.Engine) error {
		r.GET("/", func(c *gin.Context) { c.String(200, "dynamic frontend") })
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || w.Body.String() != "dynamic frontend" {
		t.Fatal("frontend registrar not wired")
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3", nil))
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") || w.Body.Len() != 2835 {
		t.Fatal("published compact CSS not inherited", w.Code, w.Body.Len())
	}
}
