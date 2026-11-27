package httpapp

import (
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// NOTRUN. Native constructor and registrar never Connect/Ping these pools.
func nativeDomainRegistrarOwner(t *testing.T) (*repository.NativeAdminDirectDomainOwner, *auth.WAPApplicationState) {
	t.Helper()
	read, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close() })
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "domain_unit", Username: "unit", PasswordEnv: "KELIN_NATIVE_DOMAIN_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	command, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Close() })
	store, err := repository.NewNativeAdminDirectDomainRepository(repository.NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "domain-unit", Schema: "domain_unit", Actor: "unit@localhost"}})
	if err != nil {
		t.Fatal(err)
	}
	app := &auth.WAPApplicationState{}
	owner, err := repository.NewNativeAdminDirectDomainOwner(store, app)
	if err != nil {
		t.Fatal(err)
	}
	return owner, app
}

func TestNativeAdminDomainRegistrarRequiresSameRealOwnerApplication(t *testing.T) {
	base, _, _, _, _ := nativeAdminSiteTestFixture(t)
	owner, app := nativeDomainRegistrarOwner(t)
	valid := base.dependencies
	valid.Domain = owner
	valid.DomainApplication = app
	valid.DomainLicenses = &licensing.Authority{}
	for _, kind := range []string{"nil-owner", "nil-app", "different-app", "nil-license", "zero-owner", "orphan-app", "orphan-license"} {
		d := valid
		switch kind {
		case "nil-owner":
			d.Domain = nil
		case "nil-app":
			d.DomainApplication = nil
		case "different-app":
			d.DomainApplication = &auth.WAPApplicationState{}
		case "nil-license":
			d.DomainLicenses = nil
		case "zero-owner":
			d.Domain = &repository.NativeAdminDirectDomainOwner{}
		case "orphan-app":
			d.Domain = nil
			d.DomainLicenses = nil
		case "orphan-license":
			d.Domain = nil
			d.DomainApplication = nil
		}
		if site, err := NewNativeAdminSite(d); site != nil || !errors.Is(err, ErrNativeAdminSiteDependencies) {
			t.Fatal(kind, site, err)
		}
	}
	site, err := NewNativeAdminSite(valid)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	available := site.nativeAdminShellAvailablePaths("01")
	contains := func(paths []string, path string) bool {
		for _, p := range paths {
			if p == path {
				return true
			}
		}
		return false
	}
	if !contains(available, "/admin/domain.html") || contains(site.nativeAdminShellAvailablePaths("04"), "/admin/domain.html") {
		t.Fatal(available)
	}
	request := nativeAdminSiteTestRequest(http.MethodGet, "/admin/domain.html", "", nil)
	if response := nativeAdminSiteTestServe(router, request); response.Code != http.StatusFound {
		t.Fatal("real native route not registered", response.Code)
	}
	conflict := gin.New()
	conflict.GET("/admin/domain.html", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	before := nativeAdminSiteTestRoutePins(conflict)
	if err := site.RegisterNativeRoutes(conflict); err == nil || !reflect.DeepEqual(before, nativeAdminSiteTestRoutePins(conflict)) {
		t.Fatal("duplicate domain caused partial registration", err)
	}
	site.dependencies.DomainApplication = &auth.WAPApplicationState{}
	fresh := gin.New()
	if err := site.RegisterNativeRoutes(fresh); !errors.Is(err, ErrNativeAdminSiteDependencies) || len(fresh.Routes()) != 0 {
		t.Fatal("mutated binding bypassed preflight", err)
	}
}
