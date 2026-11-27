package httpapp

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/repository"
)

func nativeScopedForumTestSession(t *testing.T) *adminPageContext {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return strings.Repeat("a", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &adminPageContext{session: session}
}

func TestNativeAdminScopedForumConstructorAndHandlerRejectIncompleteSources(t *testing.T) {
	if service, err := NewNativeAdminScopedForumPageService(&NativeAdminReads{}, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}); err == nil || service != nil {
		t.Fatal("fake scoped providers admitted", service, err)
	}
	var service *NativeAdminScopedForumPageService
	if _, err := service.Handle(context.Background(), httptest.NewRequest("GET", "/admin/forum.html", nil)); err == nil {
		t.Fatal("nil scoped service admitted")
	}
}

func TestNativeAdminScopedForumTokensBindCompletedLoginWithoutGlobalCapability(t *testing.T) {
	page := nativeScopedForumTestSession(t)
	if err := nativeAdminScopedForumBindTokens(page); err == nil {
		t.Fatal("uncompleted login gained tokens")
	}
	page.session.SetString(nativeAdminLoginProofKey, "controlled-new-login")
	page.session.SetString(nativeAdminScopedForumReviewCSRF, "stale")
	page.session.SetString(nativeAdminScopedForumReviewFlashKey, "stale")
	page.session.SetString(nativeAdminForumReviewCSRF, "independent-global-token")
	if err := nativeAdminScopedForumBindTokens(page); err != nil {
		t.Fatal(err)
	}
	if token, _ := page.session.GetString(nativeAdminScopedForumReviewCSRF); token != "" {
		t.Fatal("stale scoped token survived")
	}
	if raw, _ := page.session.GetString(nativeAdminScopedForumReviewFlashKey); raw != "" {
		t.Fatal("stale scoped flash survived")
	}
	if token, _ := page.session.GetString(nativeAdminForumReviewCSRF); token != "independent-global-token" {
		t.Fatal("scoped binding rewrote global capability")
	}
	page.session.SetString(nativeAdminScopedForumReviewCSRF, "current")
	if err := nativeAdminScopedForumBindTokens(page); err != nil {
		t.Fatal(err)
	}
	if token, _ := page.session.GetString(nativeAdminScopedForumReviewCSRF); token != "current" {
		t.Fatal("same login lost its current token")
	}
}

func TestNativeAdminScopedForumInstallerRejectsUnboundOwnership(t *testing.T) {
	reads := &NativeAdminReads{}
	global := &NativeAdminGlobalForumPageService{reads: reads}
	if err := global.InstallNativeAdminScopedForumPage(&NativeAdminScopedForumPageService{reads: reads}); err == nil {
		t.Fatal("missing actual writer enabled dispatch")
	}
	if err := (*NativeAdminGlobalForumPageService)(nil).InstallNativeAdminScopedForumPage(nil); err == nil {
		t.Fatal("missing global dispatcher owner admitted")
	}
}

func TestNativeAdminScopedForumAuthorizerCannotUseUnboundRequest(t *testing.T) {
	var authorizer *nativeAdminScopedForumReviewAuthorizer
	if _, err := authorizer.fresh(context.Background(), -1, 0, 0); err == nil {
		t.Fatal("unbound authorizer admitted a scoped batch")
	}
	if _, err := (&nativeAdminScopedForumReviewAuthorizer{}).fresh(context.Background(), 0, 71, 0); err == nil {
		t.Fatal("posted identity replaced actual session authority")
	}
}
