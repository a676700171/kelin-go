package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

func TestNativeAdminForumWebScoped00ReviewAuthorizerUsesActual00ScopeAndExactCSV(t *testing.T) {
	s, _, session, _ := nativeAdminForumWebContentFixtureService(t, "00")
	// Authorizer-only fixture; this is not a production matched-pool install.
	s.scoped00ReviewInstalled = true
	request := nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), nil)
	page, err := openNativeAdminGlobalForumPage(s.reads.dependencies.Sessions, request)
	if err != nil {
		t.Fatal(err)
	}
	defer page.session.LockRequest()()
	base, logged, allowed, err := s.admit(context.Background(), page, false)
	if err != nil || !logged || !allowed {
		t.Fatal(base, err)
	}
	a := &nativeAdminForumWebScoped00ReviewAuthorizer{service: s, page: page, base: base, command: "check", selection: "71,71"}
	batch, err := a.AuthorizeNativeAdminForumReviewBatch(context.Background(), auth.NativeAdminForumReviewRequest{Command: "check", Selection: "71,71"}, 0)
	if err != nil || batch.ActorRole != "00" || batch.ScopeSiteID != 7 || batch.ActorSiteID != 7 || batch.Index != -1 {
		t.Fatal(batch, err)
	}
	for _, index := range []int{0, 1} {
		item, err := a.AuthorizeNativeAdminForumReviewItem(context.Background(), index, 71, 0)
		if err != nil || item.Index != index {
			t.Fatal(item, err)
		}
	}
	if _, err := a.AuthorizeNativeAdminForumReviewItem(context.Background(), 0, 72, 0); !errors.Is(err, repository.ErrNativeAdminDirectForumReviewDenied) {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebScoped00ReviewFreshRoleDriftAndUnqualifiedInstallDenied(t *testing.T) {
	s, _, session, accounts := nativeAdminForumWebContentFixtureService(t, "00")
	if err := s.InstallNativeScoped00Review(); !errors.Is(err, ErrNativeAdminForumWebContent) {
		t.Fatal(err)
	}
	s.scoped00ReviewInstalled = true
	page, err := openNativeAdminGlobalForumPage(s.reads.dependencies.Sessions, nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer page.session.LockRequest()()
	base, _, _, err := s.admit(context.Background(), page, false)
	if err != nil {
		t.Fatal(err)
	}
	a := &nativeAdminForumWebScoped00ReviewAuthorizer{service: s, page: page, base: base, command: "check", selection: "71"}
	accounts.account.Profile.ManagerLevel = "01"
	if err := a.fresh(context.Background()); !errors.Is(err, repository.ErrNativeAdminDirectForumReviewDenied) {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebTransferMessageUsesOriginalSplitAndActualMatchedCount(t *testing.T) {
	request := NativeAdminForumWebContentScopedCommandRequest{Command: "myitem", Selection: "71,71,", Value: 3}
	result := NativeAdminForumWebContentScopedCommandResult{Entries: []NativeAdminForumWebContentScopedCommandEntry{{Index: 0, PostID: 71, Matched: 1, Attempted: true, Confirmed: true}, {Index: 1, PostID: 71, Matched: 1, Attempted: true, Confirmed: true}}}
	if got := nativeAdminForumWebTransferMessage(request, result); got != "\u6210\u529f\u8f6c\u79fb\uff1a2\u6761\u8bb0\u5f55,\u5df2\u5b58\u57281\u6761\uff01" {
		t.Fatal(got)
	}
	result.Entries[1].Matched = 0
	if got := nativeAdminForumWebTransferMessage(request, result); got != "\u6210\u529f\u8f6c\u79fb\uff1a1\u6761\u8bb0\u5f55,\u5df2\u5b58\u57282\u6761\uff01" {
		t.Fatal(got)
	}
	request.Selection = ""
	if got := nativeAdminForumWebTransferMessage(request, result); got != "" {
		t.Fatal("empty selection invented an original message", got)
	}
}

func TestNativeAdminForumWebTransferEmptySelectionReallyBindsWithoutReadingInvalidDropdown(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "04")
	path := NativeAdminScopedForumWebContentPath
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	writer := &nativeAdminForumWebContentCommandFixture{store: store}
	s.scopedCommands = writer
	token, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "CommandCSRF")
	store.events = nil
	r, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"CommandType": {"myitem"}, "hidHangBiaoShis": {""}, "DropDownList2": {"not-a-selected-option"}, "csrf": {token}}))
	if err != nil || r.Status != 303 || len(writer.inputs) != 0 || !reflect.DeepEqual(store.events, []string{"feature", "list"}) {
		t.Fatal(r, err, store.events, writer.inputs)
	}
	flash, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "Flash")
	var result struct {
		Message       string
		CommandResult NativeAdminForumWebContentScopedCommandResult
	}
	if err := json.Unmarshal([]byte(flash), &result); err != nil || result.Message != "" || result.CommandResult.Refreshes != 1 {
		t.Fatal(result, err)
	}
}
