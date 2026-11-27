package main

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

func nativeOwnerRenameTestRegistrar(t *testing.T) *nativeAccountAdminOwnerRenameRoutes {
	t.Helper()
	service := &httpapp.NativeAdminOwnerRenameService{}
	front, err := frontend.NewAdminOwnerRenameFrontend(service, service)
	if err != nil {
		t.Fatal(err)
	}
	return &nativeAccountAdminOwnerRenameRoutes{front: front}
}

func TestNativeAccountAdminOwnerRenameFactoryCannotEnableIncompleteSources(t *testing.T) {
	for _, now := range []func() time.Time{nil, time.Now} {
		if routes, err := nativeAccountAdminOwnerRenameFactory(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, now); err == nil || routes != nil {
			t.Fatal("incomplete native sources enabled owner rename", routes, err)
		}
	}
}

func TestNativeAccountAdminOwnerRenameFactoryUsesCurrentSharedDomainOwner(t *testing.T) {
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "unit", Username: "unit", PasswordEnv: "KELIN_OWNER_RENAME_FACTORY_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	read, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	command, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		_ = read.Close()
		t.Fatal(err)
	}
	// Constructors are pure binding checks. Closing these real lazy pools before
	// invocation makes any accidental SQL/Connect impossible in this test.
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Close(); err != nil {
		t.Fatal(err)
	}
	pool := repository.NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "unit-server", Schema: "unit", Actor: "unit@localhost"}}
	application := &auth.WAPApplicationState{}
	domain, err := nativeAccountAdminDomain(pool, application)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: read, Timeout: pool.Timeout}
	now := time.Now
	sessions, err := httpapp.NewASPNETSessionStore(20*time.Minute, now, func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	matching := auth.WAPCultureSteps{IndexOf: func(source, needle legacy.Text) (int, error) {
		return strings.Index(source.String(), needle.String()), nil
	}, StartsWith: func(source, needle legacy.Text) (bool, error) {
		return strings.HasPrefix(source.String(), needle.String()), nil
	}}
	pages := httpapp.NativeMemberPages{Requests: httpapp.NativeMemberRequestResolver{Sites: users, Identities: auth.NativeMemberIdentityService{Store: repository.NativeMemberIdentityRepository{ReadDB: read, Timeout: pool.Timeout}}, Deployments: httpapp.NativeMemberDeploymentSource{Authority: &licensing.Authority{}, Settings: settings}, Now: now},
		Profiles: users, Classes: users, Domains: domain, Templates: users, Settings: settings, Matching: matching, Application: application,
		Prelude: &httpapp.NativeMemberPreludeExecutor{Binding: httpapp.NativeMemberCommonBinding{ServerUUID: pool.Binding.ServerUUID, Schema: pool.Binding.Schema, Actor: pool.Binding.Actor}, Store: httpapp.NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: command, Timeout: pool.Timeout, Binding: pool.Binding}}}}
	routes, err := nativeAccountAdminOwnerRenameFactory(pages, sessions, pool, now)
	if err != nil || routes == nil || routes.front == nil || routes.settingsReady {
		t.Fatal("actual shared domain owner failed source construction", routes, err)
	}
	pages.Application = &auth.WAPApplicationState{}
	if routes, err := nativeAccountAdminOwnerRenameFactory(pages, sessions, pool, now); err == nil || routes != nil {
		t.Fatal("different shared Application admitted", routes, err)
	}
	pages.Application, pages.Domains = application, users
	if routes, err := nativeAccountAdminOwnerRenameFactory(pages, sessions, pool, now); err == nil || routes != nil {
		t.Fatal("obsolete Users domain reader admitted", routes, err)
	}
}

func TestNativeAccountAdminOwnerRenameWaitsForActualSettingsBothMethods(t *testing.T) {
	gin.SetMode(gin.TestMode)
	routes := nativeOwnerRenameTestRegistrar(t)
	if path, ready := routes.NativeAdminOwnerRenameSettingsURL(1000); ready || path != "" {
		t.Fatal("unregistered settings return advertised", path)
	}
	if path, ready := routes.NativeAdminOwnerRenameURL(1000, 1000); ready || path != "" {
		t.Fatal("unregistered rename advertised", path)
	}
	engine := gin.New()
	engine.GET("/admin/siteinfo.html", func(*gin.Context) {})
	if err := routes.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("settings with no real submit route enabled rename")
	}
	for _, route := range engine.Routes() {
		if route.Path == frontend.AdminOwnerRenamePath || route.Path == frontend.AdminOwnerRenameStylesheetPath {
			t.Fatal("failed registrar partially installed rename")
		}
	}
	engine.POST("/admin/siteinfo.html", func(*gin.Context) {})
	if err := routes.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if path, ready := routes.NativeAdminOwnerRenameSettingsURL(1000); !ready || path != "/admin/siteinfo.html?siteid=1000" {
		t.Fatal(path, ready)
	}
	if path, ready := routes.NativeAdminOwnerRenameURL(1000, 1000); !ready || path != frontend.AdminOwnerRenamePath+"?siteid=1000" {
		t.Fatal(path, ready)
	}
	for _, ids := range [][2]int64{{1001, 1000}, {1000, 71}} {
		if path, ready := routes.NativeAdminOwnerRenameURL(ids[0], ids[1]); !ready || path != frontend.AdminOwnerRenamePath+"?siteid="+strconv.FormatInt(ids[0], 10) {
			t.Fatal("original editor link disappeared before handler authorization", ids, path, ready)
		}
	}
	for _, ids := range [][2]int64{{0, 1000}, {1000, 0}, {-1, 71}} {
		if path, ready := routes.NativeAdminOwnerRenameURL(ids[0], ids[1]); ready || path != "" {
			t.Fatal("invalid navigation identity admitted", ids, path)
		}
	}
	methods := map[string]bool{}
	for _, route := range engine.Routes() {
		if route.Path == frontend.AdminOwnerRenamePath {
			methods[route.Method] = true
		}
	}
	if !methods[http.MethodGet] || !methods[http.MethodPost] {
		t.Fatal("owner rename route batch incomplete", methods)
	}
	if err := routes.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("repeat registration allowed")
	}
}

func TestNativeAccountAdminOwnerRenameConflictDoesNotAdvertiseCapabilities(t *testing.T) {
	gin.SetMode(gin.TestMode)
	routes := nativeOwnerRenameTestRegistrar(t)
	engine := gin.New()
	engine.GET("/admin/siteinfo.html", func(*gin.Context) {})
	engine.POST("/admin/siteinfo.html", func(*gin.Context) {})
	engine.GET(frontend.AdminOwnerRenamePath, func(*gin.Context) {})
	if err := routes.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("existing route conflict not denied")
	}
	if path, ready := routes.NativeAdminOwnerRenameURL(1000, 1000); ready || path != "" {
		t.Fatal("failed route batch advertised rename", path)
	}
	if path, ready := routes.NativeAdminOwnerRenameSettingsURL(1000); ready || path != "" {
		t.Fatal("failed route batch advertised settings capability", path)
	}
}
