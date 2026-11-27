package httpapp

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Synthetic registration/identity fixture only. No successful request,
// credential admission, real metadata grant or class deletion is asserted.
func nativeClassDeleteRegistrarFixture(t *testing.T) (*NativeAdminSite, *NativeAdminClassDeleteService, *gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	users := repository.Users{DB: db, Timeout: time.Second}
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second}
	pages := NativeMemberPages{Profiles: users, Classes: users, Templates: users, Requests: NativeMemberRequestResolver{Sites: users}, Settings: &legacy.AppSettings{},
		Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}, Application: &auth.WAPApplicationState{},
		Prelude: &NativeMemberPreludeExecutor{Store: NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: db}}}}
	common, err := NewNativeAdminWAPClassService(pages, &ASPNETSessionStore{}, repository.NativeAdminClassRepository{Pool: pool}, auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { t.Fatal("registration evaluated password clock"); return time.Time{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewNativeAdminClassDeleteService(common)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	admin := &NativeAdminSite{registeredEngine: engine}
	admin.layoutClassRoutes = &NativeAdminLayoutClassRegistrar{admin: admin, engine: engine, provider: &NativeAdminLayoutClassProvider{Class: common}}
	return admin, service, engine, mock
}

func nativeClassDeleteRegistrarAddSix(engine *gin.Engine) {
	for _, path := range []string{NativeAdminWAPLayoutPath, NativeAdminWAPClassAddPath, NativeAdminWAPClassModifyPath} {
		engine.GET(path, func(*gin.Context) {})
		engine.POST(path, func(*gin.Context) {})
	}
}

func TestNativeAdminClassDeleteRegistrarKeepsExactCommonOwner(t *testing.T) {
	admin, service, engine, mock := nativeClassDeleteRegistrarFixture(t)
	copyCommon := *service.Common
	if _, err := admin.InstallNativeAdminClassDeletePages(&NativeAdminClassDeleteService{Common: &copyCommon}); err == nil {
		t.Fatal("equal-value second Common pointer accepted")
	}
	owner, err := admin.InstallNativeAdminClassDeletePages(service)
	if err != nil {
		t.Fatal(err)
	}
	nativeClassDeleteRegistrarAddSix(engine)
	original := service.Common
	service.Common = &copyCommon
	if err := owner.RegisterNativeRoutes(engine); err == nil || owner.engine != nil {
		t.Fatal("Common changed after install acquired deletion routes")
	}
	service.Common = original
	if err := owner.RegisterNativeRoutes(engine); err != nil || !owner.registered() {
		t.Fatal("exact owner native GET/POST registration failed", err)
	}
	service.Common = &copyCommon
	if owner.registered() {
		t.Fatal("installed receipt survived Common replacement")
	}
	service.Common = original
	if !owner.registered() {
		t.Fatal("restored exact owner lost actual route receipt")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("registration performed SQL", err)
	}
}

func TestNativeAdminClassDeleteRegistrarRequiresSameEngineSixHandlers(t *testing.T) {
	admin, service, engine, mock := nativeClassDeleteRegistrarFixture(t)
	owner, err := admin.InstallNativeAdminClassDeletePages(service)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("missing six editors partially installed deletion")
	}
	nativeClassDeleteRegistrarAddSix(engine)
	other := gin.New()
	nativeClassDeleteRegistrarAddSix(other)
	if err := owner.RegisterNativeRoutes(other); err == nil || owner.engine != nil {
		t.Fatal("same route strings on another engine accepted")
	}
	if err := owner.RegisterNativeRoutes(engine); err != nil || !owner.registered() {
		t.Fatal("actual common engine registration failed", err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		found := false
		for _, route := range engine.Routes() {
			found = found || route.Method == method && route.Path == NativeAdminClassDeletePath
		}
		if !found {
			t.Fatal("real frontend deletion method missing", method)
		}
	}
	admin.layoutClassRoutes.engine = other
	if owner.registered() {
		t.Fatal("installed deletion survived layout registrar engine replacement")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("registration performed SQL", err)
	}
}
