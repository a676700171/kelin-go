package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeMobileSettingsOwnerFixture(t *testing.T) (*NativeAdminLayoutClassRegistrar, *gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	users := repository.Users{DB: db, Timeout: time.Second}
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second}
	pages := NativeMemberPages{Profiles: users, Classes: users, Requests: NativeMemberRequestResolver{Sites: users}, Settings: &legacy.AppSettings{},
		Matching:    auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		Application: &auth.WAPApplicationState{}, Prelude: &NativeMemberPreludeExecutor{Store: NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: db}}}}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewNativeAdminWAPClassService(pages, sessions, repository.NativeAdminClassRepository{Pool: pool}, auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { t.Fatal("terminal reached password clock"); return time.Time{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	provider := &NativeAdminLayoutClassProvider{Class: service, Presentation: &NativeGamesPagePresentation{}}
	f, err := frontend.NewAdminLayoutClassFrontend(provider)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	admin := &NativeAdminSite{registeredEngine: engine}
	owner := &NativeAdminLayoutClassRegistrar{provider: provider, frontend: f, admin: admin}
	admin.layoutClassRoutes = owner
	return owner, engine, mock
}

func TestNativeAdminMobileSettingsRegistrarActualGETPOSTAndMIMETerminal(t *testing.T) {
	owner, engine, mock := nativeMobileSettingsOwnerFixture(t)
	if err := owner.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if !owner.registered() || !owner.mobileRegistered() {
		t.Fatal("actual six editors plus mobile GET/POST were not registered")
	}
	body := &nativeAdminWAPUnreadBody{}
	request := httptest.NewRequest(http.MethodPost, NativeAdminWAPSettingsPath, body)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusUnsupportedMediaType || body.reads != 0 || strings.Contains(response.Body.String(), "layout_one") {
		t.Fatal("real mobile POST MIME terminal read body or rendered menu", response.Code, body.reads)
	}
	// This fixture deliberately lacks member resolver StartsWith. A real GET
	// must reach that source and fail closed, not return a successful menu stub.
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, NativeAdminWAPSettingsPath, nil))
	if response.Code != http.StatusServiceUnavailable || strings.Contains(response.Body.String(), "layout_one") {
		t.Fatal("real mobile GET bypassed actual Pages dependencies", response.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("terminal performed class SQL", err)
	}
}

func TestNativeAdminMobileSettingsRegistrarPreflightsBeforePartialInstall(t *testing.T) {
	owner, engine, _ := nativeMobileSettingsOwnerFixture(t)
	engine.POST(NativeAdminWAPSettingsPath, func(*gin.Context) {})
	if err := owner.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("duplicate mobile route accepted")
	}
	if owner.engine != nil || len(engine.Routes()) != 1 {
		t.Fatal("duplicate mobile path left partially installed editors")
	}
	if _, err := owner.mobileSettings(context.Background(), httptest.NewRequest(http.MethodGet, NativeAdminWAPSettingsPath, nil)); err == nil {
		t.Fatal("uninstalled owner rendered mobile settings")
	}
}

func TestNativeAdminMobileSettingsGateUsesRealPathAndOriginalDeniedBranch(t *testing.T) {
	page := nativeAdminWAPGateTestPage()
	values, err := legacy.ParseRequestValues("siteid=999&classid=999&sid=untrusted&action=gomod", []byte("needpassword=private&password=class-secret"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	gate, err := nativeAdminWAPGateView(page, values, NativeAdminWAPSettingsPath, frontend.AdminLayoutClassPasswordRequired, "actual password prompt", false)
	if err != nil || gate.Password == nil || gate.Password.FormActionURL != NativeAdminWAPSettingsPath || gate.CustomLayout == page.layout {
		t.Fatal("mobile did not retain same-page POST/clone layout", err)
	}
	for _, field := range gate.Password.HiddenFields {
		if nativeAdminWAPGateSecret(field.Name) || field.Name == "siteid" && field.Value != page.context.SiteID || field.Name == "sid" && field.Value != page.context.SID {
			t.Fatal("mobile gate reflected submitted scope or credentials", field.Name)
		}
	}
	denied, err := nativeAdminWAPGateView(page, legacy.RequestValues{}, NativeAdminWAPSettingsPath, frontend.AdminLayoutClassAccessDenied, "actual denied message", true)
	if err != nil || denied.Password != nil || denied.CustomLayout != nil || denied.Return.URL != NativeAdminWAPSettingsPath+"?classid=7&siteid=1000" {
		t.Fatal("mobile denied original branch changed", err, denied)
	}
}
