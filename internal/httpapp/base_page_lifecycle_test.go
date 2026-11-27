package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

func basePageRuntimeFixture(t *testing.T) (*LegacySiteRuntime, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	values := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "KL_In_Open": "1", "KL_Open_Web": "0", "KL_CloseWeb_Tip": "", "KL_In": "select|update"} {
		value := value
		values[key] = &value
	}
	settings, err := legacy.NewAppSettings(values)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 1, 1, 1, 12, 0, legacy.Shanghai())
	authority, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := authority.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 1000, Version: "3", Features: []string{"website"}, ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("c", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.Activate(code, "127.0.0.1", 1000, now); err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: time.Second}
	flow := LegacyFlow{Users: users, Sessions: sessions, WAPSettings: settings, SelfLicenses: authority, Now: func() time.Time { return now }, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		if name.String() != "kelinkWAP_Check" {
			t.Fatal("unexpected connection name")
		}
		return &repository.WAPBLLConnection{Users: users, CommandDB: db, Identity: name}, nil
	}}}
	runtime, err := NewLegacySiteRuntime(flow)
	if err != nil {
		t.Fatal(err)
	}
	return runtime, mock
}

func TestBasePageHTTPIndexPOSTUsesSignedKLFieldsWithoutWAPOrSQL(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	router := Router(runtime, PendingAuthenticator{}, runtime.LegacyFlow)
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/InDeX.aspx?siteid=9000&classid=wrong", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "http://127.0.0.1:8080/wapindex.aspx?siteid=1000" || !strings.Contains(recorder.Body.String(), "Object moved") || recorder.Header().Get("X-Kelin-Preview") != "" {
		t.Fatal("Index POST is not the original separate deployment redirect", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("Index unexpectedly accessed WAP/member/domain/messages/Visit storage", err)
	}
}

type basePageIndexGETFlow struct {
	*LegacySiteRuntime
	full func(*gin.Context) error
}

func (f basePageIndexGETFlow) ServeWAPHomepage(c *gin.Context) error { return f.full(c) }

func TestBasePageHTTPIndexGETUsesFullHomepageInsteadOfDeploymentRedirect(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	for _, path := range []string{"/index.aspx", "/InDeX.aspx"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path+"?siteid=9000&classid=wrong", nil)
			calls := 0
			flow := basePageIndexGETFlow{LegacySiteRuntime: runtime, full: func(c *gin.Context) error {
				calls++
				if c.Request != request || c.Request.URL.Path != path || c.Request.URL.RawQuery != "siteid=9000&classid=wrong" {
					t.Fatal("Index GET changed the full homepage request")
				}
				c.Header("Cache-Control", "private")
				c.Data(http.StatusAccepted, "text/html; charset=utf-8", []byte("full homepage response"))
				return nil
			}}
			recorder := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}, runtime.LegacyFlow).ServeHTTP(recorder, request)
			if calls != 1 || recorder.Code != http.StatusAccepted || recorder.Body.String() != "full homepage response" || recorder.Header().Get("Cache-Control") != "private" || recorder.Header().Get("Location") != "" || recorder.Header().Get("X-Kelin-Preview") != "" {
				t.Fatal("Index GET did not dispatch the full homepage", calls, recorder.Code, recorder.Header(), recorder.Body.String())
			}
		})
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("Index GET entered the separate BasePage deployment lifecycle", err)
	}
}

func TestBasePageHTTPLayoutAnonymousAndNumericErrorDoNotQuery(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	router := Router(runtime, PendingAuthenticator{}, runtime.LegacyFlow)
	for _, down := range []bool{false, true} {
		path := "/Admin/AddTop.aspx"
		if down {
			path = "/admin/AddDown.aspx"
		}
		request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path+"?classid=0", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "http://127.0.0.1:8080/admin/sessiontimeout.aspx" || strings.Contains(recorder.Body.String(), "<form") {
			t.Fatal("anonymous layout request bypassed original Manager01", down, recorder.Code, recorder.Header())
		}
		request = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080"+path+"?classid=0", strings.NewReader("Action=add&classid=bad&top=raw"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder = httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "\u53c2\u6570\u9519\u8bef classid:bad") || recorder.Header().Get("Location") != "" || strings.Contains(recorder.Body.String(), "<form") {
			t.Fatal("numeric rejection did not precede permission check", down, recorder.Code, recorder.Header(), recorder.Body.String())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBasePageHTTPLayoutReadRetainsSavedDALAndOriginalForm(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	// This is an explicit session/role fixture, not an HTTP login claim. The
	// separate native acceptance establishes the role through actual login.
	session, _, err := runtime.Sessions.Open(nil)
	if err != nil || !session.SetString("Cache:ManagerLvl", "00") || !session.SetString("Cache:SiteId", "9000") {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT `siteuptip` AS `topdata` FROM `user` WHERE `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"topdata"}).AddRow("<b>&amp;raw</b>"))
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Admin/AddTop.aspx?classid=0&siteid=9000", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	recorder := httptest.NewRecorder()
	Router(runtime, PendingAuthenticator{}, runtime.LegacyFlow).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "<b>&amp;raw</b></textarea>") || !strings.Contains(recorder.Body.String(), `action="addTop.aspx"`) || !strings.Contains(recorder.Body.String(), `src="ubb.aspx"`) || recorder.Header().Get("X-Kelin-Preview") != "" {
		t.Fatal("original layout form/DAL owner not preserved", recorder.Code, recorder.Body.String())
	}
	if site, _ := session.GetString("Cache:SiteId"); site != "1000" {
		t.Fatal("BasePage 2/3 deployment did not set original SiteId session property", site)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBasePageHTTPConstructorFailurePrecedesSessionAndRead(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	stop := errors.New("provider stopped")
	runtime.WAPBLL.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) { return nil, stop }
	runtime.Sessions = nil
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Index.aspx", nil), WAPHomepageHTTPOptions{})
	_, _, err := runtime.newBasePageHTTP(h.context)
	if !errors.Is(err, stop) {
		t.Fatal("handler constructor did not stop before session", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
