package httpapp

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/repository"
)

func globalForumSiteRegistrationFixture(t *testing.T) (*NativeAdminSite, *NativeAdminGlobalForumPageService, *nativeAdminReadsFixture, *ASPNETSession, *int) {
	t.Helper()
	calls := new(int)
	global, reads, old, accounts, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, filter repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		(*calls)++
		return globalForumBinderPage(filter), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only-global-site", nil })
	if err := reads.InstallNativeAdminGlobalForumPage(global); err != nil {
		t.Fatal(err)
	}
	_, _, defaults, _ := newNativeDefaultsController(t, "67", false)
	site, err := NewNativeAdminSite(NativeAdminSiteDependencies{
		Sessions: session.store, Accounts: accounts, Menus: accounts, Defaults: defaults,
		Reads: reads, Settings: reads.dependencies.Settings, Matching: reads.dependencies.Matching, Now: reads.dependencies.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return site, global, old, session, calls
}

func TestNativeAdminGlobalForumDefaultSiteRegistrarUsesInstalledGlobalGET(t *testing.T) {
	site, _, old, session, calls := globalForumSiteRegistrationFixture(t)
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html", session, true))
	if response.Code != http.StatusOK || response.Body.String() != "fixture-only-global-site" || *calls != 1 || len(old.events) != 0 {
		t.Fatal("default Site registrar selected scoped GET", response.Code, response.Body.String(), *calls, old.events)
	}
	pins := nativeAdminSiteTestRoutePins(router)
	if err := site.RegisterNativeRoutes(router); err == nil || !reflect.DeepEqual(pins, nativeAdminSiteTestRoutePins(router)) {
		t.Fatal("duplicate default Site registration was not atomic")
	}
}

func TestNativeAdminGlobalForumDefaultSiteRegistrarRejectsMutatedServiceBeforeRoutes(t *testing.T) {
	for _, kind := range []string{"reads", "store", "presenter"} {
		t.Run(kind, func(t *testing.T) {
			site, global, old, _, calls := globalForumSiteRegistrationFixture(t)
			switch kind {
			case "reads":
				global.reads = nil
			case "store":
				global.store = nil
			case "presenter":
				global.present = nil
			}
			router := gin.New()
			if err := site.RegisterNativeRoutes(router); err == nil || len(router.Routes()) != 0 || *calls != 0 || len(old.events) != 0 {
				t.Fatal("mutated global service partially registered routes", kind, err)
			}
		})
	}
}
