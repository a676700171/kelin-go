package main

import (
	"database/sql"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// NOTRUN construction fixtures only. These unconnected DB objects are never
// queried; they are not binding/schema/SQL/readback or deployment evidence.
const nativeAccountUATestDDL = "CREATE TABLE `wap2_mobile_ua` (\n  `id` bigint NOT NULL AUTO_INCREMENT,\n  `nameCN` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `nameEN` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `Mode` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `Series` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL,\n  `OSystem` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `widthpx` int NOT NULL,\n  `heightpx` int NOT NULL,\n  `version` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n  `ischeck` smallint NOT NULL,\n  `ismodify` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n  `userid` bigint NOT NULL,\n  `siteid` bigint NOT NULL,\n  `rand` bigint NOT NULL,\n  `addtime` datetime(3) NOT NULL,\n  `hangbiaoshi` bigint DEFAULT NULL,\n  `ShowIndex` int NOT NULL DEFAULT '0',\n  `Remark` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  PRIMARY KEY (`id`)\n) ENGINE=InnoDB AUTO_INCREMENT=2168 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func nativeAccountUATestDependencies(t *testing.T) (httpapp.NativeMemberPages, *httpapp.ASPNETSessionStore, repository.NativeMemberProfileViewSchema, *httpapp.NativeMemberVisitExecutor, repository.NativeAdminDirectPool, func() time.Time) {
	t.Helper()
	now := func() time.Time { return time.Unix(1770000000, 0).UTC() }
	sessions, err := httpapp.NewASPNETSessionStore(time.Minute, now, func() (string, error) { return "cccccccccccccccccccccccc", nil })
	if err != nil {
		t.Fatal(err)
	}
	pages := httpapp.NativeMemberPages{Application: &auth.WAPApplicationState{}}
	pool := repository.NativeAdminDirectPool{ReadDB: new(sql.DB), CommandDB: new(sql.DB), Timeout: time.Second, Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "UA-fixture", Schema: "UA-fixture", Actor: "UA-fixture"}}
	return pages, sessions, repository.NativeMemberProfileViewSchema{UADDL: nativeAccountUATestDDL}, &httpapp.NativeMemberVisitExecutor{}, pool, now
}

func TestNativeAccountMemberUAConstructsActualRepositoryAndSharedBase(t *testing.T) {
	pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
	routes := map[string]bool{frontend.HomepagePath: true, frontend.MemberUserInfoPath: true}
	service, err := nativeAccountMemberUAService(pages, sessions, schema, visits, pool, routes, now)
	if err != nil {
		t.Fatal(err)
	}
	store, ok := service.Store.(repository.NativeMemberUARepository)
	display, displayOK := service.Base.Storage.(repository.NativeMemberProfileViewRepository)
	if !ok || !displayOK || store.Store.Pool != pool || display.Pool != pool || display.Schema != schema || service.Base.Sessions != sessions || service.Base.Pages.Application != pages.Application || !service.Base.UserInfoAvailable || !service.Base.Now().Equal(now()) {
		t.Fatal("constructor substituted a source/dependency")
	}
	if !service.Routes[httpapp.NativeMemberUAViewPath] || !service.Routes[httpapp.NativeMemberUAAddPath] || service.Routes[httpapp.NativeMemberUAListPath] || service.Routes["/wapstyle/mobileua_mod.html"] || routes[httpapp.NativeMemberUAViewPath] {
		t.Fatal("constructor guessed/mutated unrelated capabilities", service.Routes, routes)
	}
	routes[frontend.HomepagePath] = false
	if !service.Routes[frontend.HomepagePath] {
		t.Fatal("source aliases caller capability map")
	}
}

func TestNativeAccountMemberUARejectsMissingActualConstructionInputs(t *testing.T) {
	for _, field := range []string{"session", "visits", "now", "read", "command", "timeout"} {
		pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
		switch field {
		case "session":
			sessions = nil
		case "visits":
			visits = nil
		case "now":
			now = nil
		case "read":
			pool.ReadDB = nil
		case "command":
			pool.CommandDB = nil
		case "timeout":
			pool.Timeout = 0
		}
		if registrar, err := nativeAccountMemberUARoutes(pages, sessions, schema, visits, pool, nil, now); err == nil || registrar != nil {
			t.Fatal("missing source input acquired registrar", field)
		}
	}
}

func TestNativeAccountMemberUARejectsUnqualifiedViewSchemaAndBinding(t *testing.T) {
	for _, field := range []string{"ddl", "binding"} {
		pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
		if field == "ddl" {
			schema.UADDL = "CREATE TABLE fixture (id bigint)"
		} else {
			pool.Binding.ServerUUID = ""
		}
		if registrar, err := nativeAccountMemberUARoutes(pages, sessions, schema, visits, pool, nil, now); err == nil || registrar != nil {
			t.Fatal("unqualified schema/binding acquired registrar", field)
		}
	}
}

func TestNativeAccountMemberUAReturnsRealTwoPageRegistrarWithoutList(t *testing.T) {
	pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
	registrar, err := nativeAccountMemberUARoutes(pages, sessions, schema, visits, pool, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := registrar.(*frontend.MemberMobileUAFrontend); !ok {
		t.Fatal("constructor returned a URL builder instead of actual frontend")
	}
	engine := gin.New()
	if err := registrar.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, route := range engine.Routes() {
		paths[route.Path]++
	}
	if len(engine.Routes()) != 6 || paths[frontend.MemberMobileUAViewPath] != 2 || paths[frontend.MemberMobileUAAddPath] != 2 || paths[httpapp.NativeMemberUAListPath] != 0 {
		t.Fatal("detail/add source claimed the existing device list", paths)
	}
}

func TestNativeAccountMemberUAOptionalDeviceSetHasOneActualListOwner(t *testing.T) {
	pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
	profile := httpapp.NativeMemberProfileService{Pages: pages, Sessions: sessions, Store: &repository.NativeMemberProfileRepository{}, Now: now}
	set, err := nativeAccountMemberUADeviceDirectoryRoutes(pages, sessions, schema, visits, pool, nil, now, profile)
	if err != nil {
		t.Fatal(err)
	}
	actualPath, err := frontend.MemberProfileEditorPath(frontend.MemberEditorDevice)
	if err != nil || set.DevicePath != actualPath || actualPath != httpapp.NativeMemberUAListPath {
		t.Fatal("captured device path differs", err, set.DevicePath)
	}
	engine := gin.New()
	for _, registrar := range []httpapp.NativeRouteRegistrar{set.Directory, set.Editors, set.Pages} {
		if registrar == nil {
			t.Fatal("replacement registrar is absent")
		}
		if err := registrar.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
	}
	paths := map[string]int{}
	for _, route := range engine.Routes() {
		paths[route.Method+" "+route.Path]++
	}
	if paths["GET "+actualPath] != 1 || paths["POST "+actualPath] != 0 || paths["GET "+frontend.MemberMobileUAViewPath] != 1 || paths["POST "+frontend.MemberMobileUAViewPath] != 1 {
		t.Fatal("optional seam duplicated list owner or swallowed view controls", paths)
	}
}

func TestNativeAccountMemberUAOptionalDeviceSetRejectsDifferentSessionOwner(t *testing.T) {
	pages, sessions, schema, visits, pool, now := nativeAccountUATestDependencies(t)
	profile := httpapp.NativeMemberProfileService{Pages: pages, Store: &repository.NativeMemberProfileRepository{}, Now: now}
	set, err := nativeAccountMemberUADeviceDirectoryRoutes(pages, sessions, schema, visits, pool, nil, now, profile)
	if err == nil || set.Pages != nil || set.Editors != nil || set.Directory != nil {
		t.Fatal("optional seam bypassed actual original session owner")
	}
}
