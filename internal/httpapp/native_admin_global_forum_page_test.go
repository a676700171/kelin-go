package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func globalForumPageTestService(t *testing.T, level string, store NativeAdminGlobalForumStore, presenter NativeAdminGlobalForumPresenter) (*NativeAdminGlobalForumPageService, *NativeAdminReads, *nativeAdminReadsFixture, *nativeAdminSiteAccountsFixture, *ASPNETSession) {
	t.Helper()
	reads, _, oldData, accounts, session := nativeAdminReadsTestFixture(t, level)
	service, err := NewNativeAdminGlobalForumPageService(reads, store, presenter)
	if err != nil {
		t.Fatal(err)
	}
	return service, reads, oldData, accounts, session
}

func globalForumPageTestPOST(session *ASPNETSession, values url.Values, cookie bool) *http.Request {
	r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/forum.html", session.ID(), values)
	if cookie {
		r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	}
	return r
}

func TestNativeAdminGlobalForumPageRequiresRealStoreAndPresenter(t *testing.T) {
	reads, _, _, _, _ := nativeAdminReadsTestFixture(t, "00")
	store := globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		return globalForumBinderPage(f), nil
	})
	presenter := NativeAdminGlobalForumPresenter(func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	for _, pair := range []struct {
		reads *NativeAdminReads
		store NativeAdminGlobalForumStore
		show  NativeAdminGlobalForumPresenter
	}{{nil, store, presenter}, {reads, nil, presenter}, {reads, globalForumBinderStore(nil), presenter}, {reads, store, nil}} {
		if s, err := NewNativeAdminGlobalForumPageService(pair.reads, pair.store, pair.show); s != nil || err == nil {
			t.Fatal("incomplete global page admitted", s, err)
		}
	}
}

func TestNativeAdminGlobalForumPageRegistrationSelectsOnlyInstalledGlobalHandler(t *testing.T) {
	calls := 0
	s, reads, old, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only-global", nil })
	if err := reads.InstallNativeAdminGlobalForumPage(s); err != nil {
		t.Fatal(err)
	}
	if err := reads.InstallNativeAdminGlobalForumPage(s); err == nil {
		t.Fatal("duplicate install")
	}
	router := gin.New()
	if err := reads.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html", session, true))
	if response.Code != http.StatusOK || response.Body.String() != "fixture-only-global" || calls != 1 || len(old.events) != 0 {
		t.Fatal("registration retained old scoped producer", response.Code, response.Body.String(), calls, old.events)
	}
	pins := nativeAdminSiteTestRoutePins(router)
	if err := reads.RegisterNativeRoutes(router); err == nil || !reflect.DeepEqual(pins, nativeAdminSiteTestRoutePins(router)) {
		t.Fatal("duplicate route admission is not atomic")
	}
	badRouter := gin.New()
	s.present = nil
	if err := reads.RegisterNativeRoutes(badRouter); err == nil || len(badRouter.Routes()) != 0 {
		t.Fatal("mutated presenter registered partial routes")
	}
}

func TestNativeAdminGlobalForumPageGlobal00AndManagementCookieBeforeList(t *testing.T) {
	for _, role := range []string{"00", "01", "02", "03", "04"} {
		t.Run(role, func(t *testing.T) {
			calls, presents := 0, 0
			s, _, old, _, session := globalForumPageTestService(t, role, globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
				calls++
				return globalForumBinderPage(f), nil
			}), func(NativeAdminGlobalForumPresentation) (string, error) { presents++; return "fixture-only", nil })
			response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, false))
			if err != nil || calls != 0 || presents != 0 || len(old.events) != 0 {
				t.Fatal("private/global list before management gate", response.Status, err, calls, presents, old.events)
			}
			if role == "00" {
				if response.Status != http.StatusOK || !strings.Contains(string(response.Body), "needpassword") {
					t.Fatal("missing password prompt", response)
				}
			} else if response.Status != http.StatusForbidden {
				t.Fatal("site/class role admitted global WEB list", role, response.Status)
			}
			response, err = s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
			if role == "00" {
				if err != nil || response.Status != http.StatusOK || calls != 1 || presents != 1 || len(old.events) != 0 {
					t.Fatal("actual global path not selected", response.Status, err, calls, old.events)
				}
			} else if err != nil || response.Status != http.StatusForbidden || calls != 0 {
				t.Fatal("cookie expanded global role", role, response.Status, err, calls)
			}
		})
	}
}

func TestNativeAdminGlobalForumPageProofAndMethodDoNotFallBack(t *testing.T) {
	calls := 0
	s, _, old, accounts, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	unlock := session.LockRequest()
	nativeAdminClearLoginProof(session)
	unlock()
	accounts.reads = nil
	response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err != nil || response.Status != http.StatusFound || response.Header.Get("Location") != "/admin/login.html" || calls != 0 || len(accounts.reads) != 0 || len(old.events) != 0 {
		t.Fatal("missing completed proof admitted", response, err, accounts.reads)
	}
	response, err = s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPut, "/admin/forum.html", session.ID(), nil))
	if err != nil || response.Status != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, POST" || calls != 0 {
		t.Fatal("method fell back", response, err)
	}
}

func TestNativeAdminGlobalForumPageDefaultCacheRawRowsAndClone(t *testing.T) {
	var filter repository.NativeAdminGlobalForumFilter
	var shown NativeAdminGlobalForumPresentation
	var owned repository.NativeAdminGlobalForumPage
	s, _, old, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		filter = f
		owned = globalForumBinderPage(f)
		owned.List.Total = 1
		owned.List.Posts = []repository.AdminForumPost{{ID: 5, SiteID: 88, ClassID: 99, Title: "real-other-site"}}
		owned.Rows = []repository.NativeAdminGlobalForumRow{{}}
		return owned, nil
	}), func(dto NativeAdminGlobalForumPresentation) (string, error) {
		shown = dto
		dto.Page.List.Posts[0].Title = "presenter-mutated-copy"
		return "fixture-only", nil
	})
	response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err != nil || response.Status != http.StatusOK || response.Header.Get("Cache-Control") != "no-store" || len(old.events) != 0 || filter.Check != nil || filter.SiteID != nil || filter.ClassID != nil || filter.PageSize != 15 || filter.OrderField != "id" || filter.OrderType != 1 {
		t.Fatal("global defaults became site/active/template25", filter, response, err, old.events)
	}
	if shown.SiteID != 7 || shown.ActorID != 7 || shown.QueryToken == "" || shown.ReviewToken != "" || owned.List.Posts[0].Title != "real-other-site" || len(shown.Page.Rows) != 1 {
		t.Fatal("invented review or lost global/raw ownership", shown, owned)
	}
	if raw, _ := session.GetString(nativeAdminGlobalForumStateKey); strings.Contains(raw, "real-other-site") || strings.Contains(raw, "Rows") || strings.Contains(raw, "SID") {
		t.Fatal("private page stored in Session", raw)
	}
	unlock := session.LockRequest()
	if !session.SetString("Cache:PageSize", "500") {
		t.Fatal("fixture cache")
	}
	unlock()
	response, err = s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err != nil || response.Status != http.StatusOK || filter.PageSize != 500 {
		t.Fatal("new cap imposed instead of actual cached getter", filter, response, err)
	}
}

func TestNativeAdminGlobalForumPageEmptyCommandSearchAndGo(t *testing.T) {
	var filters []repository.NativeAdminGlobalForumFilter
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		filters = append(filters, f)
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	if _, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString("NativeAdminForumRead:CSRF")
	form := url.Values{"CommandType": {""}, "hidHangBiaoShis": {"9,8"}, "chkSelect": {"9", "8"}, "chkAll": {"on"}, "csrf": {token}, "bt_DoSearch": {"Search"}, "TextBox1": {"99"}, "classid": {"88"}, "TextBox2": {"%q_"}}
	response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
	if err != nil || response.Status != http.StatusOK || len(filters) != 2 || !filters[1].SearchEvent || filters[1].Keyword != "%q_" || filters[1].ClassID == nil || *filters[1].ClassID != 99 {
		t.Fatal("empty command became write or bindData override", response, err, filters)
	}
	response, err = s.Handle(context.Background(), globalForumPageTestPOST(session, url.Values{"CommandType": {""}, "hidHangBiaoShis": {"9,8"}, "chkSelect": {"9", "8"}, "csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {"200"}}, true))
	if err != nil || response.Status != http.StatusOK || len(filters) != 3 || filters[2].SearchEvent || filters[2].Page != 2 || filters[2].PageSize != 200 {
		t.Fatal("go did not consume native cached pager", response, err, filters)
	}
	for _, form := range []url.Values{
		{"csrf": {token}, "bt_go": {"Go"}, "tb_pagecount": {"200"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {" "}, "tb_pagecount": {"200"}},
		{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {" "}},
	} {
		response, err = s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
		if err != nil || response.Status != http.StatusBadRequest || len(filters) != 3 {
			t.Fatal("missing/blank go field fell back and bound", form, response, err, filters)
		}
	}
}

func TestNativeAdminGlobalForumPageRejectsAmbiguousAndUnqualifiedCommands(t *testing.T) {
	calls := 0
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	for _, path := range []string{"/admin/forum.html?CommandType=Check", "/admin/forum.html?siteid=9", "/admin/forum.html?page=1&Page=2"} {
		response, err := s.Handle(context.Background(), nativeAdminReadsRequest(path, session, true))
		if err != nil || response.Status != http.StatusBadRequest || calls != 0 {
			t.Fatal("query authority/command/duplicate accepted", path, response, err, calls)
		}
	}
	for _, test := range []struct {
		form url.Values
		want int
	}{
		{url.Values{"CommandType": {"Delete"}}, http.StatusBadRequest},
		{url.Values{"CommandType": {"Check"}, "action": {"authorize"}}, http.StatusBadRequest},
		{url.Values{"CommandType": {"Check"}}, http.StatusServiceUnavailable},
		{url.Values{"bt_DoSearch": {"Search"}, "csrf": {"wrong"}}, http.StatusForbidden},
		{url.Values{"bt_go": {"Go"}, "bt_DoSearch": {"Search"}}, http.StatusBadRequest},
	} {
		response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, test.form, true))
		if err != nil || response.Status != test.want || calls != 0 {
			t.Fatal("ambiguous/unqualified request queried/wrote", test.form, response, err, calls)
		}
	}
}

func TestNativeAdminGlobalForumPageNewLoginCannotReuseOldReadOrReviewTokens(t *testing.T) {
	calls := 0
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	unlock := session.LockRequest()
	for key, value := range map[string]string{nativeAdminGlobalForumTokenProofKey: "old-login-proof", "NativeAdminForumRead:CSRF": "old-token", nativeAdminForumReviewCSRF: "old-review", nativeAdminForumReviewFlashKey: "old-actor-flash", nativeAdminForumReviewReservation: "old-reservation"} {
		if !session.SetString(key, value) {
			t.Fatal("fixture session expired")
		}
	}
	unlock()
	response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, url.Values{"csrf": {"old-token"}, "bt_go": {"Go"}}, true))
	if err != nil || response.Status != http.StatusForbidden || calls != 0 {
		t.Fatal("old login's form queried", response, err, calls)
	}
	for _, key := range []string{nativeAdminForumReviewCSRF, nativeAdminForumReviewFlashKey, nativeAdminForumReviewReservation} {
		if value, _ := session.GetString(key); value != "" {
			t.Fatal("old write/receipt survived new proof", key)
		}
	}
	if token, _ := session.GetString("NativeAdminForumRead:CSRF"); token == "" || token == "old-token" {
		t.Fatal("new proof did not reissue query token")
	}
}

func TestNativeAdminGlobalForumPageFailureAndPostReadAuthorityAreAtomic(t *testing.T) {
	for _, failure := range []string{"provider", "provider-go", "raw-length", "page", "filter", "proof", "role", "cancel", "presenter", "empty-presenter"} {
		t.Run(failure, func(t *testing.T) {
			presents := 0
			var session *ASPNETSession
			var accounts *nativeAdminSiteAccountsFixture
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s, _, _, gotAccounts, gotSession := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
				page := globalForumBinderPage(f)
				switch failure {
				case "provider", "provider-go":
					return page, errors.New("actual fixture read failure")
				case "raw-length":
					page.Rows = []repository.NativeAdminGlobalForumRow{{}}
				case "page":
					page.List.Page = 2
				case "filter":
					page.Filter.Keyword = "substituted"
				case "proof":
					nativeAdminClearLoginProof(session)
				case "role":
					accounts.account.Profile.ManagerLevel = "01"
				case "cancel":
					cancel()
				}
				return page, nil
			}), func(NativeAdminGlobalForumPresentation) (string, error) {
				presents++
				if failure == "presenter" {
					return "partial-private-page", errors.New("fixture presentation failure")
				}
				return "", nil
			})
			session, accounts = gotSession, gotAccounts
			flashRaw := ""
			if failure == "presenter" || failure == "empty-presenter" {
				unlock := session.LockRequest()
				if err := nativeAdminGlobalForumBindTokens(&adminPageContext{session: session}); err != nil {
					t.Fatal(err)
				}
				encoded, err := json.Marshal(nativeAdminForumReviewFlash{Result: auth.NativeAdminForumReviewResult{Version: 1, Command: "check", Entries: []auth.NativeAdminForumReviewEntry{}, FailedIndex: -1}, Status: http.StatusConflict})
				if err != nil || !session.SetString(nativeAdminForumReviewFlashKey, string(encoded)) {
					t.Fatal("fixture flash setup", err)
				}
				flashRaw = string(encoded)
				unlock()
			}
			request := nativeAdminReadsRequest("/admin/forum.html", session, true)
			if failure == "provider-go" {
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
				request = globalForumPageTestPOST(session, url.Values{"csrf": {token}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {"200"}}, true)
			}
			response, err := s.Handle(ctx, request)
			if err == nil || !reflect.DeepEqual(response, Response{}) || failure != "presenter" && failure != "empty-presenter" && presents != 0 {
				t.Fatal("partial/revoked/failed private read leaked", failure, response, err, presents)
			}
			if failure == "provider-go" {
				if value, _ := session.GetString("Cache:PageSize"); value != "200" {
					t.Fatal("failed bind rolled back original go cache mutation", value)
				}
			}
			if flashRaw != "" {
				if current, _ := session.GetString(nativeAdminForumReviewFlashKey); current != flashRaw {
					t.Fatal("failed presenter consumed confirmed batch receipt")
				}
			}
		})
	}
}

func TestNativeAdminGlobalForumPageBinderRequiresItsActualLockedPOSTContext(t *testing.T) {
	var gotFilter repository.NativeAdminGlobalForumFilter
	s, _, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		gotFilter = f
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	factory, err := s.ReviewBinderFactory()
	if err != nil {
		t.Fatal(err)
	}
	values := legacy.RequestValues{Form: globalForumTestValues("CommandType", "Check", "TextBox2", "real")}
	intent := auth.NativeAdminForumReviewRequest{Command: "check"}
	events := []string{}
	authority := &globalForumBinderAuthority{role: "00", events: &events}
	request := globalForumPageTestPOST(session, nil, true)
	bound := &nativeAdminGlobalForumRequest{service: s, page: &adminPageContext{session: session, values: values}, request: request}
	ctx := context.WithValue(context.Background(), nativeAdminGlobalForumRequestKey{}, bound)
	for _, test := range []struct {
		ctx    context.Context
		values legacy.RequestValues
	}{
		{context.Background(), values},
		{ctx, legacy.RequestValues{Form: globalForumTestValues("CommandType", "Check", "TextBox2", "other")}},
	} {
		binder, err := factory(test.ctx, test.values, intent, authority)
		if err != nil {
			t.Fatal("factory parsed before mutation", err)
		}
		if _, err := binder.BindNativeAdminForumReview(test.ctx); err == nil {
			t.Fatal("unbound/substituted request used cache/provider")
		}
	}
	binder, err := factory(ctx, values, intent, authority)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binder.BindNativeAdminForumReview(ctx); err != nil || gotFilter.Keyword != "real" || gotFilter.PageSize != 15 {
		t.Fatal("real request context did not supply binder", gotFilter, err)
	}
}
