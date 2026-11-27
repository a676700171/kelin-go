package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestNativeAdminGlobalForumOpenerAllowsOnlyFormCheckboxMultiplicity(t *testing.T) {
	_, _, _, _, session := nativeAdminReadsTestFixture(t, "00")
	form := url.Values{"CommandType": {""}, "hidHangBiaoShis": {"9,8"}, "chkSelect": {"9", "8"}, "chkAll": {"on"}, "bt_DoSearch": {"Search"}}
	page, err := openNativeAdminGlobalForumPage(session.store, globalForumPageTestPOST(session, form, true))
	if err != nil || page == nil || page.session.ID() != session.ID() || page.values.Form.Get("chkSelect").String() != "9,8" {
		t.Fatal("original selected checkbox values were rejected/reordered", err)
	}
	if other, err := openNativeAdminPage(session.store, globalForumPageTestPOST(session, form, true)); other != nil || !errors.Is(err, errNativeAdminRequest) {
		t.Fatal("shared single-value opener was widened", err)
	}
	request := globalForumPageTestPOST(session, nil, true)
	request.Body = ioGlobalForumAdmissionBody("chkSelect=9&CHKSELECT=8&chkSelect=7")
	page, err = openNativeAdminGlobalForumPage(session.store, request)
	if err != nil || page == nil || page.values.Form.Get("chkSelect").String() != "9,8,7" {
		t.Fatal("case-insensitive checkbox controls lost source order", err)
	}
}

type globalForumAdmissionBody struct{ *strings.Reader }

func (globalForumAdmissionBody) Close() error { return nil }

func ioGlobalForumAdmissionBody(raw string) globalForumAdmissionBody {
	return globalForumAdmissionBody{strings.NewReader(raw)}
}

func TestNativeAdminGlobalForumOpenerRetainsMalformedTransportRejection(t *testing.T) {
	_, _, _, _, session := nativeAdminReadsTestFixture(t, "00")
	for _, test := range []struct{ query, body string }{
		{"page=1&Page=2", ""},
		{"page=1&page=2", ""},
		{"chkSelect=9&chkSelect=8", ""},
		{"", "csrf=a&csrf=b"},
		{"", "csrf=a&CSRF=b"},
		{"", "CommandType=Check&CommandType=UnCheck"},
		{"", "tb_page=1&tb_page=2"},
		{"", "chkAll=on&chkAll=on"},
		{"", "hidHangBiaoShis=9&hidHangBiaoShis=8"},
		{"bad=%GG", ""},
		{"", "chkSelect=9&chkSelect=%FF"},
		{"", "%FF=value"},
		{"", "a=1;b=2"},
	} {
		request := globalForumPageTestPOST(session, nil, true)
		request.URL.RawQuery = test.query
		request.Body = ioGlobalForumAdmissionBody(test.body)
		page, err := openNativeAdminGlobalForumPage(session.store, request)
		if page != nil || !errors.Is(err, errNativeAdminGlobalForumMalformed) || !errors.Is(err, errNativeAdminRequest) {
			t.Fatal("duplicate/invalid non-checkbox transport admitted", err)
		}
	}
	if _, err := openNativeAdminGlobalForumPage(nil, globalForumPageTestPOST(session, nil, true)); !errors.Is(err, errNativeAdminRequest) || errors.Is(err, errNativeAdminGlobalForumMalformed) {
		t.Fatal("missing real Session dependency mislabeled as client malformed", err)
	}
}

func TestNativeAdminGlobalForumHandleMalformedReturns400BeforeAccountsOrList(t *testing.T) {
	calls := 0
	s, _, _, accounts, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	accounts.reads = nil
	for _, path := range []string{"/admin/forum.html?page=1&Page=2", "/admin/forum.html?page=%GG", "/admin/forum.html?TextBox2=%FF"} {
		response, err := s.Handle(context.Background(), nativeAdminReadsRequest(path, session, true))
		if err != nil || response.Status != http.StatusBadRequest || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Type") != "text/plain; charset=utf-8" || len(response.Header.Values("Set-Cookie")) != 0 || calls != 0 || len(accounts.reads) != 0 {
			t.Fatal("malformed input became503/private read", response.Status, err, calls)
		}
	}
}

func TestNativeAdminGlobalForumHandleOriginalMultiSelectionSearchRemainsARead(t *testing.T) {
	calls := 0
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	unlock := session.LockRequest()
	page := &adminPageContext{session: session}
	if err := nativeAdminGlobalForumBindTokens(page); err != nil {
		t.Fatal(err)
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	form := url.Values{"csrf": {token}, "CommandType": {""}, "hidHangBiaoShis": {"9,8"}, "chkSelect": {"9", "8"}, "chkAll": {"on"}, "bt_DoSearch": {"Search"}, "TextBox2": {"actual query"}}
	response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
	if err != nil || response.Status != http.StatusOK || calls != 1 {
		t.Fatal("valid original search form rejected or dispatched to writer", response.Status, err, calls)
	}
	response, err = s.Handle(context.Background(), globalForumPageTestPOST(session, url.Values{"bt_go": {"Go"}, "bt_DoSearch": {"Search"}}, true))
	if err != nil || response.Status != http.StatusBadRequest || calls != 1 {
		t.Fatal("ambiguous events changed to CSRF403 or queried", response.Status, err, calls)
	}
}

func TestNativeAdminGlobalForumExpiredCSRFFailsBeforeGoAndRetainsNewLoginProof(t *testing.T) {
	calls := 0
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	unlock := session.LockRequest()
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	for key, value := range map[string]string{nativeAdminGlobalForumTokenProofKey: "old-proof", "NativeAdminForumRead:CSRF": "old-token", nativeAdminForumReviewCSRF: "old-review", nativeAdminForumReviewReservation: "old-reservation", nativeAdminForumReviewFlashKey: "old-flash"} {
		if !session.SetString(key, value) {
			t.Fatal("fixture state")
		}
	}
	if !session.SetString("Cache:PageSize", "25") {
		t.Fatal("fixture cache")
	}
	unlock()
	response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, url.Values{"csrf": {"old-token"}, "bt_go": {"Go"}}, true))
	if err != nil || response.Status != http.StatusForbidden || calls != 0 {
		t.Fatal("stale token reached Go semantics first", response.Status, err, calls)
	}
	for _, key := range []string{nativeAdminForumReviewCSRF, nativeAdminForumReviewReservation, nativeAdminForumReviewFlashKey} {
		if value, _ := session.GetString(key); value != "" {
			t.Fatal("old actionable state retained", key)
		}
	}
	if current, _ := session.GetString(nativeAdminLoginProofKey); current != proof || proof == "" {
		t.Fatal("completed new login was cleared")
	}
	if current, _ := session.GetString(nativeAdminGlobalForumTokenProofKey); current != proof {
		t.Fatal("old token proof was not replaced")
	}
	token, _ := session.GetString("NativeAdminForumRead:CSRF")
	if token == "" || token == "old-token" {
		t.Fatal("fresh read token not issued")
	}
	if cache, _ := session.GetString("Cache:PageSize"); cache != "25" {
		t.Fatal("stale token mutated Go cache")
	}
	for _, form := range []url.Values{
		{"csrf": {token}, "bt_go": {"Go"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_pagecount": {"200"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {" "}, "tb_pagecount": {"200"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {" "}},
	} {
		response, err = s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
		if err != nil || response.Status != http.StatusBadRequest || calls != 0 {
			t.Fatal("valid token weakened required Go controls", response.Status, err, calls)
		}
		if cache, _ := session.GetString("Cache:PageSize"); cache != "25" {
			t.Fatal("valid token with missing/blank Go controls mutated cache")
		}
	}
}

func TestNativeAdminGlobalForumMissingSessionDependencyRemainsAnError(t *testing.T) {
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	reads.dependencies.Sessions = nil
	response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err == nil || errors.Is(err, errNativeAdminGlobalForumMalformed) || !reflect.DeepEqual(response, Response{}) {
		t.Fatal("missing real dependency became client400 or ready", err)
	}
}
