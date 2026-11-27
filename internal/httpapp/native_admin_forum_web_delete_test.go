package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

type webDeleteFilesTestAuthorizer struct {
	checks, failCheck int
	seen              []auth.NativeAdminForumWebDeleteAdmission
}

func (*webDeleteFilesTestAuthorizer) AuthorizeNativeAdminForumWebDeleteBatch(context.Context, auth.NativeAdminForumWebDeleteRequest) (auth.NativeAdminForumWebDeleteAdmission, error) {
	return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
}
func (*webDeleteFilesTestAuthorizer) AuthorizeNativeAdminForumWebDeleteItem(context.Context, int, int64) (auth.NativeAdminForumWebDeleteAdmission, error) {
	return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
}
func (a *webDeleteFilesTestAuthorizer) RevalidateNativeAdminForumWebDelete(_ context.Context, admission auth.NativeAdminForumWebDeleteAdmission) error {
	a.checks++
	a.seen = append(a.seen, admission)
	if a.checks == a.failCheck {
		return errors.New("request authority changed")
	}
	return nil
}

func TestNativeAdminForumWebDeleteFilesReusePhysicalOwnerWithoutRoleMasquerade(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04"} {
		base, directory := forumDeleteFilesTestOwner(t, "exe")
		owner, err := NewNativeAdminForumWebDeleteFileOwner(base)
		if err != nil {
			t.Fatal(err)
		}
		if owner.owner != base {
			t.Fatal("physical root owner reopened")
		}
		for _, name := range []string{"bbs/one.jpg", "UploadFiles/two.jpg", "bbs/block.exe", "bbs/later.jpg"} {
			if err := os.WriteFile(filepath.Join(directory, filepath.FromSlash(name)), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		a := auth.NativeAdminForumWebDeleteAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, Role: role, Index: 0, PostID: 71}
		authorizer := &webDeleteFilesTestAuthorizer{}
		receipt, err := owner.DeleteNativeAdminForumWebFiles(context.Background(), a, []string{"one.jpg|/UploadFiles/two.jpg", "http://remote/file.jpg", "block.exe", "later.jpg"}, authorizer)
		if err != nil || !receipt.Confirmed || !receipt.StoppedByExtension || receipt.Deleted != 2 || authorizer.checks != 5 {
			t.Fatal(role, receipt, err, authorizer.checks)
		}
		for _, actual := range authorizer.seen {
			if actual != a {
				t.Fatal("typed role/global/site changed", actual, a)
			}
		}
		for _, name := range []string{"bbs/one.jpg", "UploadFiles/two.jpg"} {
			if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(name, err)
			}
		}
		for _, name := range []string{"bbs/block.exe", "bbs/later.jpg"} {
			if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); err != nil {
				t.Fatal("blocked extension must stop files, not DB command", name, err)
			}
		}
	}
}

func TestNativeAdminForumWebDeleteFilesFailedAfterRemoveRetainsRealAttempt(t *testing.T) {
	base, directory := forumDeleteFilesTestOwner(t, "exe")
	owner, err := NewNativeAdminForumWebDeleteFileOwner(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "bbs", "one.jpg"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a := auth.NativeAdminForumWebDeleteAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, Role: "04", Index: 0, PostID: 71}
	authorizer := &webDeleteFilesTestAuthorizer{failCheck: 3}
	r, err := owner.DeleteNativeAdminForumWebFiles(context.Background(), a, []string{"one.jpg"}, authorizer)
	if err == nil || !r.Attempted || r.Confirmed || r.Deleted != 1 {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "bbs", "one.jpg")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("physical partial deletion was not retained", err)
	}
}

func TestNativeAdminForumWebDeleteFilesInitialAdmissionDenialDoesNotTouchRoot(t *testing.T) {
	base, directory := forumDeleteFilesTestOwner(t, "exe")
	owner, err := NewNativeAdminForumWebDeleteFileOwner(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "bbs", "one.jpg"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a := auth.NativeAdminForumWebDeleteAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, Role: "04", Index: 0, PostID: 71}
	r, err := owner.DeleteNativeAdminForumWebFiles(context.Background(), a, []string{"one.jpg"}, &webDeleteFilesTestAuthorizer{failCheck: 1})
	if err == nil || r.Attempted || r.Confirmed {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "bbs", "one.jpg")); err != nil {
		t.Fatal(err)
	}
	a.Global = true
	if r, err := owner.DeleteNativeAdminForumWebFiles(context.Background(), a, []string{"one.jpg"}, &webDeleteFilesTestAuthorizer{}); err == nil || r.Attempted {
		t.Fatal("global04 admitted", r, err)
	}
}

func webDeleteHTTPTestAuthority(t *testing.T, role string, global bool) (*nativeAdminForumWebDeleteAuthorizer, *nativeAdminForumWebContentFixture, *ASPNETSession, *nativeAdminSiteAccountsFixture) {
	t.Helper()
	service, store, session, accounts := nativeAdminForumWebContentFixtureService(t, role)
	path := NativeAdminScopedForumWebContentPath
	if global {
		path = NativeAdminGlobalForumWebContentPath
	}
	if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	request := nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"CommandType": {"del"}, "hidHangBiaoShis": {"71,71"}})
	page, err := openNativeAdminGlobalForumPage(service.reads.dependencies.Sessions, request)
	if err != nil {
		t.Fatal(err)
	}
	base, logged, allowed, err := service.admit(context.Background(), page, global)
	if err != nil || !logged || !allowed {
		t.Fatal(base, logged, allowed, err)
	}
	a := &nativeAdminForumWebDeleteAuthorizer{service: service, page: page, base: base, request: auth.NativeAdminForumWebDeleteRequest{Command: "del", Selection: "71,71", Global: global}, method: http.MethodPost}
	return a, store, session, accounts
}

func TestNativeAdminForumWebDeleteHTTPFreshActualWEBRolesNotReviewGate(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04"} {
		a, _, _, _ := webDeleteHTTPTestAuthority(t, role, false)
		batch, err := a.AuthorizeNativeAdminForumWebDeleteBatch(context.Background(), a.request)
		if err != nil || batch.Role != role || batch.Global || batch.Index != -1 {
			t.Fatal(batch, err)
		}
		for i := 0; i < 2; i++ {
			item, err := a.AuthorizeNativeAdminForumWebDeleteItem(context.Background(), i, 71)
			if err != nil || item.Index != i || item.Role != role {
				t.Fatal(item, err)
			}
			if err := a.RevalidateNativeAdminForumWebDelete(context.Background(), item); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := a.AuthorizeNativeAdminForumWebDeleteItem(context.Background(), 1, 72); err == nil {
			t.Fatal("forged selected item")
		}
	}
}

func TestNativeAdminForumWebDeleteHTTPGlobal00AndFreshPOSTBoundary(t *testing.T) {
	a, _, _, accounts := webDeleteHTTPTestAuthority(t, "00", true)
	batch, err := a.AuthorizeNativeAdminForumWebDeleteBatch(context.Background(), a.request)
	if err != nil || !batch.Global || batch.Role != "00" {
		t.Fatal(batch, err)
	}
	a.method = http.MethodGet
	if err := a.fresh(context.Background()); err == nil {
		t.Fatal("GET admitted deletion")
	}
	a.method = http.MethodPost
	accounts.account.Profile.ManagerLevel = "04"
	if err := a.fresh(context.Background()); err == nil {
		t.Fatal("drifted authority admitted")
	}
}

func TestNativeAdminForumWebDeleteBinderUsesRealCurrentPageAndFullSortDomain(t *testing.T) {
	a, store, _, _ := webDeleteHTTPTestAuthority(t, "04", false)
	request := nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, a.page.session.ID(), nil)
	filter, _, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "sort=book_img&direction=1&page=1", nil), NativeAdminForumWebContentControls{}, false, a.base.site, "")
	if err != nil {
		t.Fatal(err)
	}
	filter.SearchEvent = true
	store.events = nil
	binder := &nativeAdminForumWebDeleteBinder{service: a.service, request: request, page: a.page, base: a.base, filter: filter}
	bound, err := binder.BindNativeAdminForumWebDelete(context.Background())
	if err != nil || !bound.Valid() || bound.Global || store.filter.SearchEvent || store.filter.OrderField != "book_img" || !reflect.DeepEqual(store.events, []string{"feature", "list"}) || !binder.filter.SearchEvent {
		t.Fatal(bound, err, store.events, store.filter)
	}
}

func TestNativeAdminForumWebDeletePRGRetainsPartialAndGETDoesNotReplay(t *testing.T) {
	a, store, session, _ := webDeleteHTTPTestAuthority(t, "04", false)
	prefix := nativeAdminForumWebContentPrefix(false)
	oldToken, _ := session.GetString(prefix + "CommandCSRF")
	request := nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), nil)
	result := auth.NativeAdminForumWebDeleteResult{Version: 1, Global: false, Entries: []auth.NativeAdminForumWebDeleteEntry{{Index: 0, PostID: 71, Stage: "complete", Confirmed: true, Files: auth.NativeAdminForumDeleteFilesReceipt{Confirmed: true}}}, FailedIndex: 1, FailureStage: "replies", Attempted: true, Unconfirmed: true, Refreshes: 1}
	response, err := nativeAdminForumWebDeleteRedirect(request, a.page, a.base, a.page.htmlResponse(""), a.request, result, errors.New("partial delete"), NativeAdminForumWebContentControls{})
	if err != nil || response.Status != http.StatusSeeOther || response.Header.Get("Location") != NativeAdminScopedForumWebContentPath {
		t.Fatal(response, err)
	}
	var flash struct {
		Message      string
		DeleteResult auth.NativeAdminForumWebDeleteResult
	}
	raw, _ := session.GetString(prefix + "Flash")
	if err := json.Unmarshal([]byte(raw), &flash); err != nil || flash.Message == "" || flash.DeleteResult.Complete || flash.DeleteResult.FailedIndex != 1 || len(flash.DeleteResult.Entries) != 1 {
		t.Fatal(flash, err)
	}
	if token, _ := session.GetString(prefix + "CommandCSRF"); token != "" {
		t.Fatal("POST replay token retained")
	}
	store.events = nil
	if r, err := a.service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminScopedForumWebContentPath, session.ID(), nil)); err != nil || r.Status != http.StatusOK || !reflect.DeepEqual(store.events, []string{"choices", "feature", "list", "cache", "present"}) {
		t.Fatal(r, err, store.events)
	}
	if raw, _ := session.GetString(prefix + "Flash"); raw != "" {
		t.Fatal("flash was replayed")
	}
	store.events = nil
	if r, err := a.service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), url.Values{"CommandType": {"del"}, "hidHangBiaoShis": {"71"}, "csrf": {oldToken}})); err != nil || r.Status != http.StatusForbidden || len(store.events) != 0 {
		t.Fatal(r, err, store.events)
	}
}

func TestNativeAdminForumWebDeleteMissingCompositionAndBadCSRFNeverWrite(t *testing.T) {
	a, store, session, _ := webDeleteHTTPTestAuthority(t, "04", false)
	if err := a.service.InstallNativeDelete(nil); err == nil {
		t.Fatal("nil delete composed")
	}
	if err := a.service.InstallNativeDelete(&NativeAdminForumWebDeleteAdapter{}); err == nil {
		t.Fatal("synthetic adapter composed")
	}
	token, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "CommandCSRF")
	store.events = nil
	if _, err := a.service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), url.Values{"CommandType": {"del"}, "hidHangBiaoShis": {"71"}, "csrf": {token}})); !errors.Is(err, auth.ErrNativeAdminForumWebDelete) || len(store.events) != 0 {
		t.Fatal("missing dependency became fake success", err, store.events)
	}
	if r, err := a.service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), url.Values{"CommandType": {"del"}, "hidHangBiaoShis": {"71"}, "csrf": {"old"}})); err != nil || r.Status != http.StatusForbidden {
		t.Fatal(r, err)
	}
	if _, err := NewNativeAdminForumWebDeleteAdapter(nil, repository.NativeAdminDirectPool{}); err == nil {
		t.Fatal("nil repository composed")
	}
}
