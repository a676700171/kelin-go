package httpapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminForumWebPreviewFixture struct {
	scope               repository.NativeAdminForumWebPreviewScope
	result              repository.NativeAdminForumWebPreviewPage
	events              []string
	failRead, failClick error
	afterRead           func()
}

func (f *nativeAdminForumWebPreviewFixture) Read(_ context.Context, scope repository.NativeAdminForumWebPreviewScope) (repository.NativeAdminForumWebPreviewPage, error) {
	f.events = append(f.events, "bind")
	f.scope = scope
	if f.afterRead != nil {
		f.afterRead()
	}
	return f.result, f.failRead
}

func (f *nativeAdminForumWebPreviewFixture) IncrementInitialClick(_ context.Context, scope repository.NativeAdminForumWebPreviewScope) error {
	if !scope.Initial || scope != f.scope {
		panic("wrong first-load scope")
	}
	f.events = append(f.events, "click")
	return f.failClick
}

func nativeAdminForumWebPreviewFixturePage() repository.NativeAdminForumWebPreviewPage {
	return repository.NativeAdminForumWebPreviewPage{BookID: 71, Post: &repository.NativeAdminForumWebPreviewPost{ID: 71, SiteID: 7, Title: sql.NullString{String: "&lt;original&gt;", Valid: true}}, Replies: []repository.NativeAdminForumWebPreviewReply{{ID: 99, BookID: 71, Floor: 1, Content: sql.NullString{String: "[b]raw[/b]", Valid: true}}}, Total: 1, Page: 1, Pages: 1, PageSize: 30}
}

func TestNativeAdminForumWebPreviewGETOriginalRolesBindThenClickThenPresent(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04"} {
		t.Run(role, func(t *testing.T) {
			reads, _, _, _, session := nativeAdminReadsTestFixture(t, role)
			store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
			service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
				store.events = append(store.events, "present")
				if view.SiteID != 7 || view.ActorID != 7 || view.PagerToken == "" || view.Page.Post.Title.String != "&lt;original&gt;" || view.Page.Replies[0].Content.String != "[b]raw[/b]" {
					t.Fatal(view)
				}
				return "original WEB preview", nil
			})
			if err != nil {
				t.Fatal(err)
			}
			response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumWebPreviewRoute+"?bookid=71", session.ID(), nil))
			if err != nil || response.Status != 200 || response.Header.Get("Cache-Control") != "no-store" || !reflect.DeepEqual(store.events, []string{"bind", "click", "present"}) || store.scope.Role != role {
				t.Fatal(response, err, store.events, store.scope)
			}
		})
	}
}

func TestNativeAdminForumWebPreviewPagerPOSTNoClickAndOriginalFloor31(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "04")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) { return "preview", nil })
	if err != nil {
		t.Fatal(err)
	}
	path := nativeAdminForumWebPreviewRoute + "?bookid=71"
	if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString(nativeAdminForumWebPreviewCSRF)
	store.events = nil
	store.result.Total, store.result.Page, store.result.Pages, store.result.Replies[0].Floor = 31, 2, 2, 31
	form := url.Values{"bookid": {"71"}, "action": {"page"}, "page": {"2"}, "csrf": {token}, "CommandType": {""}, "hidHangBiaoShis": {""}}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || !reflect.DeepEqual(store.events, []string{"bind"}) || store.scope.Initial || store.scope.Page != 2 {
		t.Fatal(response, err, store.events)
	}
}

func TestNativeAdminForumWebPreviewRejectsProofRoleDriftBeforeClick(t *testing.T) {
	reads, _, _, accounts, session := nativeAdminReadsTestFixture(t, "04")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage(), afterRead: func() { accounts.account.Profile.ManagerLevel = "02" }}
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
		t.Fatal("unauthorized render")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumWebPreviewRoute+"?bookid=71", session.ID(), nil))
	if err != nil || response.Status != 302 || !reflect.DeepEqual(store.events, []string{"bind"}) {
		t.Fatal(response, err, store.events)
	}
}

func TestNativeAdminForumWebPreviewEmptyScopedTopRetainsRepliesAndClick(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "03")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	store.result.Post = nil
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
		if view.Page.Post != nil || len(view.Page.Replies) != 1 {
			t.Fatal(view)
		}
		return "original empty top", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumWebPreviewRoute+"?bookid=71", session.ID(), nil))
	if err != nil || response.Status != 200 || !reflect.DeepEqual(store.events, []string{"bind", "click"}) {
		t.Fatal(response, err, store.events)
	}
}

func TestNativeAdminForumWebPreviewReadAndClickFailuresNeverPresentSuccess(t *testing.T) {
	for _, stage := range []string{"read", "click"} {
		t.Run(stage, func(t *testing.T) {
			reads, _, _, _, session := nativeAdminReadsTestFixture(t, "01")
			failure := errors.New(stage)
			store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
			if stage == "read" {
				store.failRead = failure
			} else {
				store.failClick = failure
			}
			service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
				t.Fatal("false success")
				return "", nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumWebPreviewRoute+"?bookid=71", session.ID(), nil)); !errors.Is(err, failure) {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminForumWebPreviewInputAndPageABIValidation(t *testing.T) {
	for _, raw := range []string{"", "0", "-1", "01", "+1", "1 OR 1=1"} {
		if _, err := nativeAdminForumWebPreviewDecimal(raw, 2147483647); err == nil {
			t.Fatal(raw)
		}
	}
	values, err := legacy.ParseRequestValues("bookid=71", []byte("action=page&bookid=72&page=2&csrf=x"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := nativeAdminForumWebPreviewInputs(values, http.MethodPost); err == nil {
		t.Fatal("different posted bookid")
	}
	scope := repository.NativeAdminForumWebPreviewScope{SiteID: 7, ActorID: 7, BookID: 71, Role: "04", Page: 1}
	page := nativeAdminForumWebPreviewFixturePage()
	if !nativeAdminForumWebPreviewPageValid(page, scope) {
		t.Fatal("valid page")
	}
	page.Replies[0].Floor = 31
	if nativeAdminForumWebPreviewPageValid(page, scope) {
		t.Fatal("wrong floor")
	}
}

func TestNativeAdminForumWebPreviewRegistrarNoASPXAndNoPartialCollision(t *testing.T) {
	reads, _, _, _, _ := nativeAdminReadsTestFixture(t, "01")
	service, err := NewNativeAdminForumWebPreviewService(reads, &nativeAdminForumWebPreviewFixture{}, func(view NativeAdminForumWebPreviewPresentation) (string, error) { return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := service.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	if len(router.Routes()) != 2 {
		t.Fatal(router.Routes())
	}
	for _, route := range router.Routes() {
		if route.Path != nativeAdminForumWebPreviewRoute || route.Method != "GET" && route.Method != "POST" {
			t.Fatal(route)
		}
	}
	if err := service.RegisterNativeRoutes(router); err == nil {
		t.Fatal("registered twice")
	}
}

func TestNativeAdminForumWebPreviewInvalidCSRFAndLoginProofNeverReadOrClick(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "01")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
		t.Fatal("unauthorized presenter")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	path := nativeAdminForumWebPreviewRoute + "?bookid=71"
	form := url.Values{"bookid": {"71"}, "action": {"page"}, "page": {"2"}, "csrf": {"not-issued"}}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 403 || len(store.events) != 0 {
		t.Fatal(response, err, store.events)
	}
	unlock := session.LockRequest()
	nativeAdminClearLoginProof(session)
	unlock()
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil))
	if err != nil || response.Status != 302 || len(store.events) != 0 {
		t.Fatal(response, err, store.events)
	}
}

func TestNativeAdminForumWebPreviewPasswordDriftNeverCommitsInitialClick(t *testing.T) {
	reads, _, _, accounts, session := nativeAdminReadsTestFixture(t, "03")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage(), afterRead: func() { accounts.account.Profile.Password = "changed-in-request" }}
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
		t.Fatal("password drift presenter")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumWebPreviewRoute+"?bookid=71", session.ID(), nil))
	if err != nil || response.Status != 302 || !reflect.DeepEqual(store.events, []string{"bind"}) {
		t.Fatal(response, err, store.events)
	}
}

func TestNativeAdminForumWebPreviewPagerOriginalInputSpellingAndArgumentPrecedence(t *testing.T) {
	for _, raw := range []string{" 0002 ", "+0002", "\t02\r\n", "2"} {
		original := nativeAdminForumWebPreviewPagerState{BookID: 71, PageCount: 35, Input: "0007", Proof: "bound"}
		loaded, page, err := nativeAdminForumWebPreviewPagerEvent(original, 11, legacy.TextFromString(raw))
		if err != nil || loaded.Input != raw || page != 11 || original.Input != "0007" {
			t.Fatal("numeric argument must win independently of raw input", raw, loaded, page, err)
		}
		loaded, page, err = nativeAdminForumWebPreviewPagerEvent(original, 0, legacy.TextFromString(raw))
		if err != nil || loaded.Input != raw || page != 2 {
			t.Fatal("GO must use the just-loaded original input", raw, loaded, page, err)
		}
	}
	for _, raw := range []string{"", " \t", "0", "-1", "36"} {
		original := nativeAdminForumWebPreviewPagerState{BookID: 71, PageCount: 35, Input: " 0007 ", Proof: "bound"}
		loaded, page, err := nativeAdminForumWebPreviewPagerEvent(original, 11, legacy.TextFromString(raw))
		if err != nil || loaded.Input != original.Input || page != 11 {
			t.Fatal("empty/out-of-range input must not replace InputPageNumber", raw, loaded, page, err)
		}
		loaded, page, err = nativeAdminForumWebPreviewPagerEvent(original, 0, legacy.TextFromString(raw))
		if err != nil || loaded.Input != original.Input || page != 7 {
			t.Fatal("GO empty argument must use retained original input", raw, loaded, page, err)
		}
	}
	for _, raw := range []string{"abc", "1.0", "2147483648", "-2147483649"} {
		original := nativeAdminForumWebPreviewPagerState{BookID: 71, PageCount: 35, Input: "0007", Proof: "bound"}
		loaded, _, err := nativeAdminForumWebPreviewPagerEvent(original, 11, legacy.TextFromString(raw))
		if err == nil || loaded != original {
			t.Fatal("original int.Parse failure must precede numeric event/bind", raw, loaded, err)
		}
	}
	if _, _, err := nativeAdminForumWebPreviewPagerEvent(nativeAdminForumWebPreviewPagerState{BookID: 71}, 0, nil); err == nil {
		t.Fatal("GO must not invent input from current page")
	}
}

func TestNativeAdminForumWebPreviewPagerTransportGOAndNumericAreDistinctPOSTEvents(t *testing.T) {
	for _, form := range []url.Values{
		{"bookid": {"71"}, "action": {"page"}, "page": {"11"}, "csrf": {"x"}, "AspNetPager1_input": {" 0002 "}},
		{"bookid": {"71"}, "action": {"page"}, "AspNetPager1": {"GO"}, "csrf": {"x"}, "AspNetPager1_input": {" 0002 "}},
	} {
		values, err := legacy.ParseRequestValues("bookid=71", []byte(form.Encode()), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		book, page, err := nativeAdminForumWebPreviewInputs(values, http.MethodPost)
		want := 11
		if form.Has("AspNetPager1") {
			want = 0
		}
		if err != nil || book != 71 || page != want {
			t.Fatal("wrong original numeric/GO transport", form, book, page, err)
		}
	}
	for _, query := range []string{"bookid=71&page=2", "bookid=71&AspNetPager1=GO", "bookid=71&AspNetPager1_input=2"} {
		values, err := legacy.ParseRequestValues(query, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := nativeAdminForumWebPreviewInputs(values, http.MethodGet); err == nil {
			t.Fatal("original pager state is POST-only", query)
		}
	}
	for _, form := range []url.Values{
		{"bookid": {"71"}, "action": {"page"}, "page": {"2"}, "AspNetPager1": {"GO"}},
		{"bookid": {"71"}, "action": {"page"}, "AspNetPager1": {"wrong"}},
		{"bookid": {"71"}, "action": {"page"}},
	} {
		values, err := legacy.ParseRequestValues("bookid=71", []byte(form.Encode()), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := nativeAdminForumWebPreviewInputs(values, http.MethodPost); err == nil {
			t.Fatal("mixed or missing pager event accepted", form)
		}
	}
}

func nativeAdminForumWebPreviewReadPagerState(t *testing.T, session *ASPNETSession) nativeAdminForumWebPreviewPagerState {
	t.Helper()
	raw, _ := session.GetString(nativeAdminForumWebPreviewPagerKey(71))
	var state nativeAdminForumWebPreviewPagerState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestNativeAdminForumWebPreviewPagerActualSessionInputBeforeBindAndSeparateCurrentPage(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "04")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	store.result.Total, store.result.Pages = 1050, 35
	var views []NativeAdminForumWebPreviewPresentation
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) {
		views = append(views, view)
		return "pager", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	path := nativeAdminForumWebPreviewRoute + "?bookid=71"
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil))
	if err != nil || response.Status != 200 || views[0].PagerInput != "" {
		t.Fatal("GET must start with original empty InputPageNumber", response, err, views)
	}
	token, _ := session.GetString(nativeAdminForumWebPreviewCSRF)
	store.events = nil
	store.result.Page, store.result.Replies[0].Floor = 11, 301
	store.afterRead = func() {
		if state := nativeAdminForumWebPreviewReadPagerState(t, session); state.Input != " 0002 " {
			t.Fatal("LoadPostData state was not assigned before PageChanged bind", state)
		}
	}
	form := url.Values{"bookid": {"71"}, "action": {"page"}, "page": {"11"}, "csrf": {token}, "AspNetPager1_input": {" 0002 "}}
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || store.scope.Page != 11 || views[len(views)-1].PagerInput != " 0002 " || !reflect.DeepEqual(store.events, []string{"bind"}) {
		t.Fatal("numeric argument or original raw input lost", response, err, store.scope, views, store.events)
	}
	store.afterRead = nil
	store.events = nil
	store.result.Page, store.result.Replies[0].Floor = 3, 61
	form.Del("page")
	form.Set("AspNetPager1", "GO")
	form.Set("AspNetPager1_input", "0003 ")
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || store.scope.Page != 3 || views[len(views)-1].PagerInput != "0003 " || !reflect.DeepEqual(store.events, []string{"bind"}) {
		t.Fatal("GO must use original loaded input with no initial click", response, err, store.scope, views, store.events)
	}
	form.Set("AspNetPager1_input", " \t")
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || store.scope.Page != 3 || views[len(views)-1].PagerInput != "0003 " {
		t.Fatal("blank GO replaced retained input with current page", response, err, views)
	}
	store.result.Page, store.result.Replies[0].Floor = 1, 1
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil))
	if err != nil || response.Status != 200 || views[len(views)-1].PagerInput != "" || nativeAdminForumWebPreviewReadPagerState(t, session).Input != "" {
		t.Fatal("new non-postback GET retained old ViewState input", response, err, views)
	}
}

func TestNativeAdminForumWebPreviewPagerLoadsOldPageCountAndNeverClampsRawInput(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "01")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	store.result.Total, store.result.Pages = 1050, 35
	var last NativeAdminForumWebPreviewPresentation
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) { last = view; return "pager", nil })
	if err != nil {
		t.Fatal(err)
	}
	path := nativeAdminForumWebPreviewRoute + "?bookid=71"
	if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString(nativeAdminForumWebPreviewCSRF)
	store.result.Total, store.result.Pages, store.result.Page, store.result.Replies[0].Floor = 31, 2, 2, 31
	form := url.Values{"bookid": {"71"}, "action": {"page"}, "page": {"35"}, "csrf": {token}, "AspNetPager1_input": {" 0035 "}}
	response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || last.Page.Page != 2 || last.PagerInput != " 0035 " || nativeAdminForumWebPreviewReadPagerState(t, session).PageCount != 2 {
		t.Fatal("new RecordCount guessed/normalized original InputPageNumber", response, err, last)
	}
	form.Del("page")
	form.Set("AspNetPager1", "GO")
	form.Set("AspNetPager1_input", "0003")
	response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
	if err != nil || response.Status != 200 || store.scope.Page != 35 || last.PagerInput != " 0035 " {
		t.Fatal("out-of-range new input replaced original retained state", response, err, last, store.scope)
	}
}

func TestNativeAdminForumWebPreviewPagerInvalidCSRFOrInputNeverMutatesStateOrBinds(t *testing.T) {
	reads, _, _, _, session := nativeAdminReadsTestFixture(t, "03")
	store := &nativeAdminForumWebPreviewFixture{result: nativeAdminForumWebPreviewFixturePage()}
	store.result.Total, store.result.Pages = 1050, 35
	service, err := NewNativeAdminForumWebPreviewService(reads, store, func(view NativeAdminForumWebPreviewPresentation) (string, error) { return "pager", nil })
	if err != nil {
		t.Fatal(err)
	}
	path := nativeAdminForumWebPreviewRoute + "?bookid=71"
	if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString(nativeAdminForumWebPreviewCSRF)
	before, _ := session.GetString(nativeAdminForumWebPreviewPagerKey(71))
	for _, test := range []struct {
		csrf, input string
		status      int
	}{{"wrong", " 0002 ", 403}, {token, "bad", 400}, {token, "2147483648", 400}} {
		store.events = nil
		form := url.Values{"bookid": {"71"}, "action": {"page"}, "page": {"2"}, "csrf": {test.csrf}, "AspNetPager1_input": {test.input}}
		response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
		after, _ := session.GetString(nativeAdminForumWebPreviewPagerKey(71))
		if err != nil || response.Status != test.status || len(store.events) != 0 || before != after {
			t.Fatal("invalid pager input/CSRF mutated or bound", test, response, err, before, after, store.events)
		}
	}
}

func TestNativeAdminForumWebPreviewPagerStateIsBoundToOriginalBookAndLoginProof(t *testing.T) {
	_, _, _, _, session := nativeAdminReadsTestFixture(t, "04")
	original := nativeAdminForumWebPreviewPagerState{BookID: 71, PageCount: 35, Input: " 0002 ", Proof: "original-proof"}
	unlock := session.LockRequest()
	if err := nativeAdminForumWebPreviewSavePagerState(session, original); err != nil {
		t.Fatal(err)
	}
	unlock()
	for _, test := range []struct {
		book  int64
		proof string
	}{{72, "original-proof"}, {71, "new-proof"}} {
		state, err := nativeAdminForumWebPreviewLoadPagerState(session, test.book, test.proof)
		if err != nil || state.Input != "" || state.PageCount != 0 || state.BookID != test.book || state.Proof != test.proof {
			t.Fatal("foreign book/proof reused original input", test, state, err)
		}
	}
	state, err := nativeAdminForumWebPreviewLoadPagerState(session, 71, "original-proof")
	if err != nil || state != original {
		t.Fatal("legal original pager state changed", state, err)
	}
	unlock = session.LockRequest()
	another := nativeAdminForumWebPreviewPagerState{BookID: 72, PageCount: 40, Input: " 0009 ", Proof: "original-proof"}
	if err := nativeAdminForumWebPreviewSavePagerState(session, another); err != nil {
		t.Fatal(err)
	}
	unlock()
	state, err = nativeAdminForumWebPreviewLoadPagerState(session, 71, "original-proof")
	if err != nil || state != original {
		t.Fatal("another book overwrote this book's original input", state, err)
	}
}
