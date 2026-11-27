package main

import (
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
	"kelin-go/internal/repository"
)

type nativeAdminAddLazyFactoryFixture struct {
	config         config.MySQL
	pages          httpapp.NativeMemberPages
	pool           repository.NativeAdminDirectPool
	sessions       *httpapp.ASPNETSessionStore
	settings       *legacy.AppSettings
	matching       auth.WAPCultureSteps
	gate           auth.NativeMemberPasswordGate
	publicAccounts []httpapp.NativeRouteRegistrar
}

// These real connectors are lazy: no Conn, Ping, query or request is executed.
func nativeAdminAddLazyFactory(t *testing.T) nativeAdminAddLazyFactoryFixture {
	t.Helper()
	const passwordEnv = "KELIN_ADMIN_ADD_LAZY_FACTORY_TEST_PASSWORD"
	t.Setenv(passwordEnv, "fixture-password")
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "factory_fixture", Username: "fixture", PasswordEnv: passwordEnv,
		Charset: "utf8mb4", Collation: "utf8mb4_general_ci", TLS: "false", ConnectTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, QueryTimeout: 5 * time.Second, MaxOpenConnections: 2}
	read, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close() })
	commands, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = commands.Close() })
	empty := ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_SMTP_ADRRESS": &empty, "KL_SMTP_UID": &empty, "KL_SMTP_PW": &empty, "KL_SMTP_EMAIL": &empty})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := httpapp.NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	bitmap, err := httpapp.NewNativePublicCaptchaBitmap()
	if err != nil {
		t.Fatal(err)
	}
	images, err := httpapp.NewNativePublicCaptchaRequestImageService(sessions, bitmap)
	if err != nil {
		t.Fatal(err)
	}
	return nativeAdminAddLazyFactoryFixture{config: cfg,
		pages: httpapp.NativeMemberPages{Settings: settings, Prelude: &httpapp.NativeMemberPreludeExecutor{}, Application: &auth.WAPApplicationState{}},
		// The values represent the binding already captured by main; no SQL
		// reachability or authenticated binding is claimed by this fixture.
		pool:     repository.NativeAdminDirectPool{ReadDB: read, CommandDB: commands, Timeout: cfg.QueryTimeout, Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "fixture-server", Schema: "factory_fixture", Actor: "fixture@localhost"}},
		sessions: sessions, settings: settings,
		matching:       auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		gate:           auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return time.Unix(0, 0), nil }},
		publicAccounts: []httpapp.NativeRouteRegistrar{images}}
}

func (f nativeAdminAddLazyFactoryFixture) build() (*nativeAccountAdminUserAddRegistrar, error) {
	return nativeAccountAdminUserAddRoutes(f.pages, f.pool, f.sessions, f.settings, f.matching, f.gate, f.publicAccounts)
}

func TestNativeAdminUserAddRuntimeFactoryAcceptsActualExistingLazyConnectors(t *testing.T) {
	f := nativeAdminAddLazyFactory(t)
	if f.pool.ReadDB == f.pool.CommandDB || !database.RegistrationUsesBoundedIO(f.pool.ReadDB) || database.RegistrationUsesBoundedIO(f.pool.CommandDB) || !database.LegacyCommandUsesMatchedRows(f.pool.CommandDB) {
		t.Fatal("fixture does not reproduce the actual main connector distinction")
	}
	registrar, err := f.build()
	if err != nil || registrar == nil {
		t.Fatalf("actual bounded read and matched command were rejected: %v", err)
	}
	engine := gin.New()
	if err := f.publicAccounts[0].RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if err := registrar.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if target, ready := registrar.NativeAdminUserAddURL(1000); !ready || !strings.HasPrefix(target, frontend.AdminUserAddPath+"?") {
		t.Fatal("actual add route batch did not become available")
	}
	for _, route := range engine.Routes() {
		if route.Path == frontend.AdminUserModifyPath {
			t.Fatal("factory fabricated a modify route")
		}
	}
	if f.pool.ReadDB.Stats().OpenConnections != 0 || f.pool.CommandDB.Stats().OpenConnections != 0 {
		t.Fatal("factory regression unexpectedly opened a SQL connection")
	}
}

func TestNativeAdminUserAddRuntimeFactoryRetainsQualifiedStackGuards(t *testing.T) {
	for _, mode := range []string{"read-nil", "command-nil", "same-pool", "read-unbounded", "command-unmatched", "timeout", "uuid", "schema", "actor", "sessions", "settings", "page-settings", "prelude", "application", "matching", "gate-clock"} {
		t.Run(mode, func(t *testing.T) {
			f := nativeAdminAddLazyFactory(t)
			switch mode {
			case "read-nil":
				f.pool.ReadDB = nil
			case "command-nil":
				f.pool.CommandDB = nil
			case "same-pool":
				f.pool.CommandDB = f.pool.ReadDB
			case "read-unbounded":
				cfg := f.config
				cfg.ReadTimeout = 6 * time.Second
				db, err := database.Open(cfg)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = db.Close() })
				f.pool.ReadDB = db
			case "command-unmatched":
				db, err := database.Open(f.config)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = db.Close() })
				f.pool.CommandDB = db
			case "timeout":
				f.pool.Timeout = 0
			case "uuid":
				f.pool.Binding.ServerUUID = ""
			case "schema":
				f.pool.Binding.Schema = ""
			case "actor":
				f.pool.Binding.Actor = ""
			case "sessions":
				f.sessions = nil
			case "settings":
				f.settings = nil
			case "page-settings":
				f.pages.Settings = nil
			case "prelude":
				f.pages.Prelude = nil
			case "application":
				f.pages.Application = nil
			case "matching":
				f.matching.IndexOf = nil
			case "gate-clock":
				f.gate.Now = nil
			}
			registrar, err := f.build()
			if err == nil || err.Error() != "native admin add requires the existing qualified native stack" || registrar != nil {
				t.Fatalf("meaningful %s guard lost: %v", mode, err)
			}
		})
	}
}

func TestNativeAdminUserAddRuntimeFactoryKeepsActualSharedImageOwner(t *testing.T) {
	for _, mode := range []string{"missing", "duplicate", "typed-nil", "different-session"} {
		t.Run(mode, func(t *testing.T) {
			f := nativeAdminAddLazyFactory(t)
			want := "native admin add image owner differs"
			switch mode {
			case "missing":
				f.publicAccounts = nil
				want = "native admin add has no registered native image owner"
			case "duplicate":
				f.publicAccounts = append(f.publicAccounts, f.publicAccounts[0])
			case "typed-nil":
				f.publicAccounts = []httpapp.NativeRouteRegistrar{(*httpapp.NativePublicCaptchaRequestImageService)(nil)}
			case "different-session":
				other, err := httpapp.NewDefaultASPNETSessionStore()
				if err != nil {
					t.Fatal(err)
				}
				f.sessions = other
			}
			registrar, err := f.build()
			if err == nil || err.Error() != want || registrar != nil {
				t.Fatalf("actual image owner guard lost: %v", err)
			}
			if f.pool.ReadDB.Stats().OpenConnections != 0 || f.pool.CommandDB.Stats().OpenConnections != 0 {
				t.Fatal("factory guard contacted SQL")
			}
		})
	}
}
