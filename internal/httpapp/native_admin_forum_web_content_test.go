package httpapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeAdminForumWebContentTestValues(t *testing.T, query string, form url.Values) legacy.RequestValues {
	t.Helper()
	v, err := legacy.ParseRequestValues(query, []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNativeAdminForumWebContentInputsAbsentRawValueNotInventedSort(t *testing.T) {
	v := nativeAdminForumWebContentTestValues(t, "", nil)
	if v.RawValue("sort") == nil {
		t.Fatal("fixture does not match original absent RawValue")
	}
	for _, global := range []bool{false, true} {
		f, c, err := nativeAdminForumWebContentInputs(v, NativeAdminForumWebContentControls{}, global, 7, "")
		if err != nil || f.OrderField != "id" || f.OrderType != 1 || f.PageSize != 15 || f.Page != 1 || c.Page != 1 || f.SearchEvent {
			t.Fatal(f, c, err)
		}
	}
}

func TestNativeAdminForumWebContentInputsRequestAliasesAndSearchOrder(t *testing.T) {
	for _, search := range []bool{false, true} {
		form := url.Values{"TextBox1": {"8"}, "TextBox3": {"9"}, "TextBox2": {" $<&'\" "}, "DropDownList1": {"1"}}
		if search {
			form.Set("bt_DoSearch", "search")
		}
		v := nativeAdminForumWebContentTestValues(t, "classid=10&tositeid=11", form)
		f, c, err := nativeAdminForumWebContentInputs(v, NativeAdminForumWebContentControls{}, true, 7, "")
		class, site := int64(10), int64(11)
		if search {
			class, site = 8, 9
		}
		if err != nil || *f.ClassID != class || *f.SiteID != site || c.RequestClassID != "10" || f.SearchEvent != search || f.Keyword != "$&lt;&amp;\u2018\u201c" {
			t.Fatal(f, c, err)
		}
	}
}

func TestNativeAdminForumWebContentInputsScopedOriginalStateTwoAndSearchClass(t *testing.T) {
	v := nativeAdminForumWebContentTestValues(t, "classid=10", url.Values{"bt_DoSearch": {"search"}, "TextBox4": {" 8 "}, "DropDownList1": {"2"}, "totopic": {"0"}, "TextBox5": {"needle"}})
	f, c, err := nativeAdminForumWebContentInputs(v, NativeAdminForumWebContentControls{}, false, 7, "")
	if err != nil || *f.Check != 2 || *f.ClassID != 8 || *f.TopicID != 0 || f.SiteID != nil || f.ScopeSiteID != 7 || c.RequestClassID != "8" {
		t.Fatal(f, c, err)
	}
	if _, _, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", url.Values{"DropDownList1": {"2"}}), NativeAdminForumWebContentControls{}, true, 7, ""); !errors.Is(err, ErrNativeAdminForumWebContentInput) {
		t.Fatal("global admitted status2", err)
	}
}

func TestNativeAdminForumWebContentInputsOriginalSortToggleGoAndNoCap(t *testing.T) {
	c := NativeAdminForumWebContentControls{OrderField: "book_img", OrderType: 1, Page: 3, PageSize: 15}
	f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", url.Values{"sort": {"book_img"}}), c, false, 7, "")
	if err != nil || f.OrderType != 0 {
		t.Fatal(f, err)
	}
	f, c, err = nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "sort=book_top&direction=1&page=2", nil), c, false, 7, "")
	if err != nil || f.OrderType != 1 || f.Page != 2 || f.OrderField != "book_top" {
		t.Fatal(f, err)
	}
	f, _, err = nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", url.Values{"bt_go": {"GO"}, "tb_page": {" 7 "}, "tb_pagecount": {"101"}}), c, false, 7, "")
	if err != nil || f.Page != 7 || f.PageSize != 101 {
		t.Fatal(f, err)
	}
	for _, form := range []url.Values{{"bt_go": {"GO"}}, {"bt_go": {"GO"}, "tb_page": {"0"}, "tb_pagecount": {"15"}}, {"sort": {"book_title"}}, {"bt_go": {"GO"}, "bt_DoSearch": {"search"}}, {"sort": {"id"}, "bt_DoSearch": {"search"}}, {"CommandType": {"del"}, "sort": {"id"}}} {
		if _, _, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", form), c, false, 7, ""); !errors.Is(err, ErrNativeAdminForumWebContentInput) {
			t.Fatal(form, err)
		}
	}
}

type nativeAdminForumWebContentFixture struct {
	events    []string
	filter    repository.NativeAdminForumWebContentFilter
	page      repository.NativeAdminForumWebContentPage
	afterRead func()
}

func (s *nativeAdminForumWebContentFixture) List(_ context.Context, f repository.NativeAdminForumWebContentFilter) (repository.NativeAdminForumWebContentPage, error) {
	s.events = append(s.events, "list")
	s.filter = repository.CloneNativeAdminForumWebContentFilter(f)
	p := repository.CloneNativeAdminForumWebContentPage(s.page)
	p.Filter = repository.CloneNativeAdminForumWebContentFilter(f)
	p.List.PageSize, p.List.Pages, p.List.Page = f.PageSize, 1, 1
	p.Filter.Page = 1
	if s.afterRead != nil {
		s.afterRead()
	}
	return p, nil
}

func (s *nativeAdminForumWebContentFixture) Choices(_ context.Context, site int64, class string) (repository.NativeAdminForumWebContentChoices, error) {
	s.events = append(s.events, "choices")
	if site != 7 {
		return repository.NativeAdminForumWebContentChoices{}, errors.New("wrong actual site")
	}
	return repository.NativeAdminForumWebContentChoices{Classes: []repository.NativeAdminForumWebContentOption{{Value: "3", Text: "3_original"}}, Topics: []repository.NativeAdminForumWebContentOption{{Value: "0", Text: "0_cancel"}}}, nil
}

func nativeAdminForumWebContentFixtureService(t *testing.T, role string) (*NativeAdminForumWebContentService, *nativeAdminForumWebContentFixture, *ASPNETSession, *nativeAdminSiteAccountsFixture) {
	t.Helper()
	reads, _, _, accounts, session := nativeAdminReadsTestFixture(t, role)
	store := &nativeAdminForumWebContentFixture{}
	service, err := NewNativeAdminForumWebContentService(reads, store, func(p NativeAdminForumWebContentPresentation) (string, error) {
		store.events = append(store.events, "present")
		if p.SiteID != 7 || p.ActorID != 7 || p.QueryToken == "" || !p.Global && (!p.Cache.Qualified || !p.Cache.Enabled || p.Cache.Raw != "1") {
			t.Fatal(p)
		}
		return "original WEB content", nil
	}, func(_ context.Context, _ *http.Request, site int64, page int) error {
		store.events = append(store.events, "feature")
		if site != 7 || page < 1 {
			t.Fatal(site, page)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.InstallNativeCacheSource(func(_ context.Context, _ *http.Request, site int64) (string, error) {
		store.events = append(store.events, "cache")
		if site != 7 {
			t.Fatal(site)
		}
		return "1", nil
	}); err != nil {
		t.Fatal(err)
	}
	return service, store, session, accounts
}

func TestNativeAdminForumWebContentScopedOriginalWEBRolesWithoutWAPGate(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04"} {
		t.Run(role, func(t *testing.T) {
			s, store, session, _ := nativeAdminForumWebContentFixtureService(t, role)
			response, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminScopedForumWebContentPath, session.ID(), nil))
			if err != nil || response.Status != 200 || response.Header.Get("Cache-Control") != "no-store" || !reflect.DeepEqual(store.events, []string{"choices", "feature", "list", "cache", "present"}) || store.filter.ScopeSiteID != 7 || store.filter.Global {
				t.Fatal(response, err, store.events)
			}
		})
	}
}

func TestNativeAdminForumWebContentGlobalOnly00AndNoScopedChoiceCache(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04", "02"} {
		t.Run(role, func(t *testing.T) {
			s, store, session, _ := nativeAdminForumWebContentFixtureService(t, role)
			r, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminGlobalForumWebContentPath, session.ID(), nil))
			if err != nil {
				t.Fatal(err)
			}
			if role == "00" {
				if r.Status != 200 || !reflect.DeepEqual(store.events, []string{"feature", "list", "present"}) {
					t.Fatal(r, store.events)
				}
			} else if r.Status != 403 || len(store.events) != 0 {
				t.Fatal(r, store.events)
			}
		})
	}
}

func TestNativeAdminForumWebContentSearchSkipsFeatureButSortGoDoNot(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "04")
	path := NativeAdminScopedForumWebContentPath
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "QueryCSRF")
	for _, event := range []string{"search", "sort", "go"} {
		store.events = nil
		form := url.Values{"csrf": {token}, "CommandType": {""}, "hidHangBiaoShis": {""}}
		switch event {
		case "search":
			form.Set("bt_DoSearch", "search")
			form.Set("TextBox5", "needle")
		case "sort":
			form.Set("sort", "book_img")
		case "go":
			form.Set("bt_go", "GO")
			form.Set("tb_page", "1")
			form.Set("tb_pagecount", "101")
		}
		r, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
		want := []string{"feature", "list", "cache", "present"}
		if event == "search" {
			want = want[1:]
		}
		if err != nil || r.Status != 200 || !reflect.DeepEqual(store.events, want) || store.filter.SearchEvent != (event == "search") {
			t.Fatal(event, r, err, store.events)
		}
	}
}

func TestNativeAdminForumWebContentMissingFeatureAndCacheNeverGuessOpen(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "04")
	s.feature = nil
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminScopedForumWebContentPath, session.ID(), nil)); !errors.Is(err, ErrNativeAdminForumWebContentFeature) || !reflect.DeepEqual(store.events, []string{"choices"}) {
		t.Fatal(err, store.events)
	}
	s, store, session, _ = nativeAdminForumWebContentFixtureService(t, "04")
	s.cache = nil
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminScopedForumWebContentPath, session.ID(), nil)); !errors.Is(err, ErrNativeAdminForumWebContentCache) || !reflect.DeepEqual(store.events, []string{"choices", "feature", "list"}) {
		t.Fatal(err, store.events)
	}
}

func TestNativeAdminForumWebContentProofRoleDriftFailsBeforePresentation(t *testing.T) {
	s, store, session, accounts := nativeAdminForumWebContentFixtureService(t, "04")
	store.afterRead = func() { accounts.account.Profile.ManagerLevel = "02" }
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminScopedForumWebContentPath, session.ID(), nil)); !errors.Is(err, repository.ErrNativeAdminDirectForumReviewDenied) || !reflect.DeepEqual(store.events, []string{"choices", "feature", "list"}) {
		t.Fatal(err, store.events)
	}
}

func TestNativeAdminForumWebContentCommandsPendingCSRFAndNoInventedSuccess(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "00")
	path := NativeAdminScopedForumWebContentPath
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	token, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "CommandCSRF")
	for _, test := range []struct {
		command, token string
		status         int
	}{{"top", token, 503}, {"mytopic", token, 503}, {"check", token, 503}, {"unknown", token, 400}, {"del", "old", 403}} {
		store.events = nil
		r, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"CommandType": {test.command}, "hidHangBiaoShis": {"71"}, "csrf": {test.token}}))
		if err != nil || r.Status != test.status || len(store.events) != 0 {
			t.Fatal(test, r, err, store.events)
		}
	}
	for _, command := range s.commands(nativeAdminForumWebContentAdmission{role: "00"}, token) {
		if command.Implemented || command.Token != token || command.PendingReason == "" {
			t.Fatal(command)
		}
	}
}

func TestNativeAdminForumWebContentCacheExactConditionAndCapturedSettings(t *testing.T) {
	for _, raw := range []string{"1", "0", "", "01", " 1", "1 "} {
		raw := raw
		s := &NativeAdminForumWebContentService{cache: func(context.Context, *http.Request, int64) (string, error) { return raw, nil }}
		c, err := s.cacheState(context.Background(), nil, 7, false)
		if err != nil || !c.Qualified || c.Raw != raw || c.Enabled != (raw == "1") {
			t.Fatal(c, err)
		}
	}
	if _, err := NewNativeAdminForumWebContentCacheSource(nil); !errors.Is(err, ErrNativeAdminForumWebContentCache) {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	source, err := NewNativeAdminForumWebContentCacheSource(settings)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := source(context.Background(), nil, 7); err != nil || raw != "" {
		t.Fatal(raw, err)
	}
}

func TestNativeAdminForumWebContentPresenterCannotMutateStoreAndRoutesAreDistinct(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "00")
	store.page.List.Total = 1
	store.page.List.Posts = []repository.AdminForumPost{{ID: 71, Title: "raw"}}
	store.page.Rows = []repository.NativeAdminGlobalForumRow{{}}
	store.page.Rows[0].Cells[28] = sql.NullString{String: "original.png", Valid: true}
	s.present = func(p NativeAdminForumWebContentPresentation) (string, error) {
		p.Page.Rows[0].Cells[28].String = "changed"
		p.Page.List.Posts[0].Title = "changed"
		return "original", nil
	}
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminGlobalForumWebContentPath, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	if store.page.Rows[0].Cells[28].String != "original.png" || store.page.List.Posts[0].Title != "raw" {
		t.Fatal("aliased DTO")
	}
	router := gin.New()
	if err := s.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, r := range router.Routes() {
		paths[r.Path]++
	}
	if paths[NativeAdminGlobalForumWebContentPath] != 2 || paths[NativeAdminScopedForumWebContentPath] != 2 || len(paths) != 2 {
		t.Fatal(paths)
	}
	if err := s.RegisterNativeRoutes(router); !errors.Is(err, ErrNativeAdminForumWebContent) {
		t.Fatal(err)
	}
}

// HTTP seam fixture only: bypassing the production installation check in a
// unit fixture is not qualification of a real native command adapter.
type nativeAdminForumWebContentCommandFixture struct {
	store      *nativeAdminForumWebContentFixture
	inputs     []NativeAdminForumWebContentScopedCommandRequest
	admissions []NativeAdminForumWebContentScopedCommandAdmission
}

func (f *nativeAdminForumWebContentCommandFixture) NativeAdminForumWebContentCommandPool() repository.NativeAdminDirectPool {
	return repository.NativeAdminDirectPool{}
}

func (f *nativeAdminForumWebContentCommandFixture) ApplyNativeAdminForumWebContentCommand(ctx context.Context, input NativeAdminForumWebContentScopedCommandRequest, authorizer NativeAdminForumWebContentScopedCommandAuthorizer) (NativeAdminForumWebContentScopedCommandResult, error) {
	f.store.events = append(f.store.events, "write")
	f.inputs = append(f.inputs, input)
	batch, err := authorizer.AuthorizeNativeAdminForumWebContentCommandBatch(ctx, input)
	if err != nil {
		return NativeAdminForumWebContentScopedCommandResult{}, err
	}
	f.admissions = append(f.admissions, batch)
	result := NativeAdminForumWebContentScopedCommandResult{Complete: true}
	for i, part := range strings.Split(input.Selection, ",") {
		id, err := legacy.ParseInt64(part)
		if err != nil {
			return result, err
		}
		admission, err := authorizer.AuthorizeNativeAdminForumWebContentCommandItem(ctx, i, id, input.Value)
		if err != nil {
			return result, err
		}
		if err := authorizer.RevalidateNativeAdminForumWebContentCommand(ctx, admission); err != nil {
			return result, err
		}
		f.admissions = append(f.admissions, admission)
		result.Entries = append(result.Entries, NativeAdminForumWebContentScopedCommandEntry{Index: i, PostID: id, Value: input.Value, Matched: 1, Attempted: true, Confirmed: true})
	}
	return result, nil
}

func TestNativeAdminForumWebContentScopedCommandSeamOriginal04DuplicateOrderAndTruePageRefresh(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "04")
	path := NativeAdminScopedForumWebContentPath
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	writer := &nativeAdminForumWebContentCommandFixture{store: store}
	s.scopedCommands = writer
	token, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "CommandCSRF")
	store.events = nil
	r, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"CommandType": {"Top"}, "hidHangBiaoShis": {"71,71"}, "csrf": {token}}))
	if err != nil || r.Status != 303 || !reflect.DeepEqual(store.events, []string{"write", "feature", "list"}) || len(writer.inputs) != 1 || writer.inputs[0].Selection != "71,71" || writer.inputs[0].Value != 1 || len(writer.admissions) != 3 || writer.admissions[0].Role != "04" || writer.admissions[1].Index != 0 || writer.admissions[2].Index != 1 {
		t.Fatal(r, err, store.events, writer)
	}
	flash, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "Flash")
	var receipt struct {
		CommandResult NativeAdminForumWebContentScopedCommandResult
	}
	if err := json.Unmarshal([]byte(flash), &receipt); err != nil || receipt.CommandResult.Refreshes != 1 || !receipt.CommandResult.Complete {
		t.Fatal(receipt, err)
	}
	if tokenNow, _ := session.GetString(nativeAdminForumWebContentPrefix(false) + "CommandCSRF"); tokenNow != "" {
		t.Fatal("command token was not rotated")
	}
}

func TestNativeAdminForumWebContentCommandValuesRequireActualOriginalSelectedOption(t *testing.T) {
	choices := repository.NativeAdminForumWebContentChoices{Classes: []repository.NativeAdminForumWebContentOption{{Value: "3", Text: "actual"}}, Topics: []repository.NativeAdminForumWebContentOption{{Value: "0", Text: "cancel"}}}
	for _, test := range []struct {
		command, selected string
		want              int64
		ok                bool
	}{{"myitem", "3", 3, true}, {"myitem", "9", 0, false}, {"myitem", "", 0, false}, {"mytopic", "0", 0, true}, {"mytopic", "9", 0, false}, {"top", "", 1, true}, {"cancelgood", "", 0, true}} {
		c := NativeAdminForumWebContentControls{TransferClassID: test.selected, TransferTopicID: test.selected}
		got, err := nativeAdminForumWebContentCommandValue(test.command, c, choices)
		if (err == nil) != test.ok || test.ok && got != test.want {
			t.Fatal(test, got, err)
		}
	}
}

func TestNativeAdminForumWebContentCommandInstallDoesNotAcceptUnqualifiedPool(t *testing.T) {
	s, store, _, _ := nativeAdminForumWebContentFixtureService(t, "04")
	if err := s.InstallNativeScopedCommands(&nativeAdminForumWebContentCommandFixture{store: store}); !errors.Is(err, ErrNativeAdminForumWebContent) {
		t.Fatal(err)
	}
}
