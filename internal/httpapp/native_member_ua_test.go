package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// NOTRUN source-flow fixtures; callbacks are not live SQL/readback evidence.
type nativeUAFlowStore struct {
	events         []string
	fail           string
	numericPending string
	model          *auth.NativeMemberUA
	filter         repository.NativeMemberUAFilter
	pageExpected   int64
	selected       [3]int64
	added          auth.NativeMemberUA
	fast           int64
}

func (f *nativeUAFlowStore) event(stage string) error {
	f.events = append(f.events, stage)
	if f.numericPending == stage {
		return &repository.NativeMemberUANumericPendingError{Field: "towidthpx"}
	}
	if f.fail == stage {
		return errors.New("private UA database failure")
	}
	return nil
}
func (f *nativeUAFlowStore) ReadModel(_ context.Context, id int64) (*auth.NativeMemberUA, error) {
	if id != 7 {
		return nil, errors.New("model request id differs")
	}
	return f.model, f.event("model")
}
func (f *nativeUAFlowStore) Count(_ context.Context, filter repository.NativeMemberUAFilter) (int64, error) {
	f.filter = filter
	return 12, f.event("count")
}
func (f *nativeUAFlowStore) List(_ context.Context, filter repository.NativeMemberUAFilter, size, page, total int64) ([]auth.NativeMemberUA, error) {
	f.filter = filter
	wantPage := f.pageExpected
	if wantPage == 0 {
		wantPage = 1
	}
	if total == 0 {
		wantPage = 0
	}
	if size != 10 || page != wantPage {
		return nil, errors.New("list page differs")
	}
	return []auth.NativeMemberUA{{ID: 99}}, f.event("list")
}
func (f *nativeUAFlowStore) Grouped(_ context.Context, typ legacy.Text) ([]auth.NativeMemberUA, error) {
	return []auth.NativeMemberUA{{NameCN: legacy.TextFromString("240"), NameEN: legacy.TextFromString("320")}, {NameCN: legacy.TextFromString("320"), NameEN: legacy.TextFromString("240")}}, f.event("grouped-" + typ.String())
}
func (f *nativeUAFlowStore) FastBrand(_ context.Context, brand legacy.Text) ([]auth.NativeMemberUA, error) {
	f.fast++
	return []auth.NativeMemberUA{{ID: f.fast}}, f.event("fast-" + brand.String())
}
func (f *nativeUAFlowStore) CurrentText(context.Context, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
	return legacy.TextFromString("<b>current</b>"), f.event("current")
}
func (f *nativeUAFlowStore) Options(context.Context) (repository.NativeMemberUAOptions, error) {
	return repository.NativeMemberUAOptions{Brand: []legacy.Text{legacy.TextFromString("brand")}}, f.event("options")
}
func (f *nativeUAFlowStore) Select(_ context.Context, site, user, ua int64) (repository.NativeMemberUserInfoReceipt, error) {
	f.selected = [3]int64{site, user, ua}
	err := f.event("select")
	return repository.NativeMemberUserInfoReceipt{Stage: "select", Attempted: true, Committed: err == nil, ReadBackVerified: err == nil, Affected: 1}, err
}
func (f *nativeUAFlowStore) Add(_ context.Context, model auth.NativeMemberUA) (repository.NativeMemberUserInfoReceipt, error) {
	f.added = model
	err := f.event("add")
	return repository.NativeMemberUserInfoReceipt{Stage: "add", Attempted: true, Committed: err == nil, ReadBackVerified: err == nil, Affected: 1}, err
}

func nativeUAFlowService(t *testing.T) (NativeMemberUAService, *nativeUAFlowStore, *nativePageFixture) {
	t.Helper()
	owner, _, fixture, _ := nativeUserInfoFlowService(t)
	fixture.envelope.site.MaxPerPageDefault = 10
	text := legacy.TextFromString
	store := &nativeUAFlowStore{model: &auth.NativeMemberUA{ID: 7, NameCN: text("model"), NameEN: text("MODEL"), Mode: text("wap"), OSystem: text("os"), WidthPX: 240, HeightPX: 320}}
	return NativeMemberUAService{Base: owner.Base, Store: store, Routes: map[string]bool{NativeMemberUAListPath: true, NativeMemberUAViewPath: true, NativeMemberUAAddPath: true, "/wapindex.html": true, frontend.MyFilePath: true}}, store, fixture
}
func nativeUAFlowRequest(t *testing.T, path string, member bool, query string) *http.Request {
	t.Helper()
	request, _ := nativePageRequest(t, path, member, query)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	return request
}
func nativeUAFlowSID(t *testing.T, value string) []string {
	t.Helper()
	u, err := url.Parse(value)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(u.Query().Get("sid"), "-")
}

func TestNativeMemberUADefaultFastKeepsGenericCurrentAndLateAutoOrder(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	request := nativeUAFlowRequest(t, NativeMemberUAListPath, true, "")
	request.Header.Set("User-Agent", "Nokia N73/1")
	out, err := service.LoadNativeMemberUAList(context.Background(), request)
	want := []string{"list", "current", "fast-\u8bfa\u57fa\u4e9a", "fast-\u7d22\u7231", "fast-\u6469\u6258\u7f57\u62c9", "fast-\u591a\u666e\u8fbe", "fast-\u4e09\u661f"}
	if err != nil || !slices.Equal(store.events, want) || out.Outcome != "READY_SOURCE" || out.Type != "4" || out.Key != " N73" || len(store.filter.Key) != 0 || len(out.Fast) != 5 || len(out.Rows) != 1 || out.Rows[0].ID != 5 || len(out.FastExtras) != 8 {
		t.Fatalf("default fast/source query differs: %v %+v events=%v", err, out, store.events)
	}
	if out.Unset == nil || out.Unset.URL == "" || strings.Contains(out.Unset.URL, "csrf") {
		t.Fatal("original unset GET anchor was replaced")
	}
}

func TestNativeMemberUAType0RawKeyAndType2ScreenHeadings(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAList(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&totype=0&key=raw"))
	if err != nil || !slices.Equal(store.events, []string{"count", "list", "current"}) || store.filter.Key.String() != "raw" || out.Key != "raw" || out.Total != 12 || out.TopPager == nil || out.BottomPager == nil {
		t.Fatal("type0 filter was replaced by auto or read order changed", err, store.events)
	}
	pageURL, parseErr := url.Parse(nativeMemberUAListPageURL(out))
	if parseErr != nil || pageURL.Path != NativeMemberUAListPath || pageURL.Query().Get("action") != "class" || pageURL.Query().Get("totype") != "0" || pageURL.Query().Get("getTotal") != "12" || pageURL.Query().Get("key") != "raw" || pageURL.Query().Get("siteid") != out.Page.SiteID || pageURL.Query().Get("classid") != out.Page.ClassID {
		t.Fatal("type0 pager lost the original list query context", parseErr, pageURL)
	}
	if !strings.Contains(out.BottomPager.String(), "第 ") || !strings.Contains(out.BottomPager.String(), "共 12 条") {
		t.Fatal("type0 pager omitted original total/page summary", out.BottomPager.String())
	}
	service, store, _ = nativeUAFlowService(t)
	out, err = service.LoadNativeMemberUAList(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&totype=2"))
	if err != nil || !slices.Equal(store.events, []string{"grouped-2", "current"}) || !slices.Equal(out.ScreenMarkers, []int{1, 2}) {
		t.Fatal("screen first headings differ", err, out.ScreenMarkers)
	}
}

func TestNativeMemberUAType0PagerSecondGETPreservesEncodedFilters(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	filters := url.Values{
		"totype": {"0"}, "key": {"诺基亚 +&=%"}, "tonamecn": {"诺基亚 +&=%"},
		"tonameen": {"Nokia +&=%"}, "towidthpx": {"240"}, "toheightpx": {"320"}, "toosystem": {"Symbian +&=%"},
	}
	first, err := service.LoadNativeMemberUAList(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&"+filters.Encode()))
	if err != nil || first.CurrentPage != 1 || first.Total != 12 || !slices.Equal(store.events, []string{"count", "list", "current"}) ||
		store.filter.Key.String() != "诺基亚 +&=%" || store.filter.NameCN.String() != "诺基亚 +&=%" || store.filter.NameEN.String() != "Nokia +&=%" || store.filter.Width.String() != "240" || store.filter.Height.String() != "320" || store.filter.OSystem.String() != "Symbian +&=%" {
		t.Fatal("first page changed original encoded filter values", err, first.CurrentPage, store.filter, store.events)
	}
	fragments, err := html.ParseFragment(strings.NewReader(first.BottomPager.String()), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		t.Fatal("reference bottom pager markup did not parse", err)
	}
	pageTwoHref := ""
	var findPageTwo func(*html.Node)
	findPageTwo = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					candidate, parseErr := url.Parse(attr.Val)
					if parseErr == nil && candidate.Query().Get("page") == "2" {
						pageTwoHref = attr.Val
						return
					}
				}
			}
		}
		for child := node.FirstChild; child != nil && pageTwoHref == ""; child = child.NextSibling {
			findPageTwo(child)
		}
	}
	for _, fragment := range fragments {
		findPageTwo(fragment)
	}
	if pageTwoHref == "" {
		t.Fatal("rendered reference pager lacks its page-2 link", first.BottomPager.String())
	}
	pagerURL, err := url.Parse(pageTwoHref)
	if err != nil {
		t.Fatal("rendered reference page-2 URL did not parse", err)
	}
	pageQuery := pagerURL.Query()
	if pageQuery.Get("key") != filters.Get("key") || pageQuery.Get("tonamecn") != filters.Get("tonamecn") || pageQuery.Get("tonameen") != filters.Get("tonameen") || pageQuery.Get("towidthpx") != filters.Get("towidthpx") || pageQuery.Get("toheightpx") != filters.Get("toheightpx") || pageQuery.Get("toosystem") != filters.Get("toosystem") || pageQuery.Get("getTotal") != "12" || pageQuery.Get("siteid") != first.Page.SiteID || pageQuery.Get("classid") != first.Page.ClassID || pageQuery.Get("backurl") != first.BackURL {
		t.Fatal("generated page link did not round-trip the original filters", pageQuery)
	}
	store.events = nil
	store.pageExpected = 2
	second, err := service.LoadNativeMemberUAList(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&"+pageQuery.Encode()))
	if err != nil || second.CurrentPage != 2 || second.Total != 12 || second.Index != 10 || !slices.Equal(store.events, []string{"list", "current"}) ||
		store.filter.Key.String() != filters.Get("key") || store.filter.NameCN.String() != filters.Get("tonamecn") || store.filter.NameEN.String() != filters.Get("tonameen") || store.filter.Width.String() != filters.Get("towidthpx") || store.filter.Height.String() != filters.Get("toheightpx") || store.filter.OSystem.String() != filters.Get("toosystem") || second.BackURL != first.BackURL {
		t.Fatal("second pager GET recounted or changed filters/page state", err, second.CurrentPage, second.Index, store.filter, store.events)
	}
}

func TestNativeMemberUANumericDomainPendingStopsAtActualCountOrListBoundary(t *testing.T) {
	for _, tc := range []struct{ query, stage string }{{"&totype=0&towidthpx=240.0&toheightpx=320", "count"}, {"&totype=0&gettotal=12&towidthpx=2.4e2&toheightpx=320", "list"}} {
		service, store, _ := nativeUAFlowService(t)
		store.numericPending = tc.stage
		out, err := service.LoadNativeMemberUAList(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, tc.query))
		if err != nil || out.Outcome != "PENDING" || out.PendingReason == "" || out.CommonEffects == nil || len(out.Receipts) != 0 || len(out.Rows) != 0 || !slices.Equal(store.events, []string{tc.stage}) || out.CurrentMobile.HTML != "" || len(out.Fast) != 0 {
			t.Fatal("unadmitted SQL numeric domain claimed READY/reached later reads/dropped prefix", tc, err, out, store.events)
		}
	}
}

func TestNativeMemberUAOriginalGetUnsetWithoutActionCommitsBeforeRedirect(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=0"))
	if err != nil || out.Outcome != "REDIRECT" || out.Status != http.StatusFound || !slices.Equal(store.events, []string{"select"}) || store.selected != [3]int64{1000, 1001, 0} || len(out.Receipts) != 1 || !nativeUserInfoReceiptReturned(out.Receipts[0]) {
		t.Fatal("GET id0 did not reach member unset first", err, store.events)
	}
	sid := nativeUAFlowSID(t, out.RedirectURL)
	if len(sid) != 6 || sid[4] != "0" || sid[5] != "0" {
		t.Fatal("unset SID did not preserve original page width", sid)
	}
}

func TestNativeMemberUAOriginalGetSelectionUsesModelIDAndLocalWidth(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&action=OK&type=1&width=0"))
	if err != nil || out.Outcome != "REDIRECT" || !slices.Equal(store.events, []string{"model", "select"}) || store.selected != [3]int64{1000, 1001, 7} || out.Model.WidthPX != 0 || store.model.WidthPX != 240 || out.Type != "wap" {
		t.Fatal("selection changed source model/write order", err, store.events)
	}
	sid := nativeUAFlowSID(t, out.RedirectURL)
	if len(sid) != 6 || sid[4] != "7" || sid[5] != "0" || sid[0] != nativeEnvelopeToken(t, "1000") {
		t.Fatal("selection did not reconstruct admitted actual SID", sid)
	}
}

func TestNativeMemberUAGuestSelectAndUnsetDoNotInventUserUpdate(t *testing.T) {
	for _, query := range []string{"&id=0", "&id=7&action=OK&type=1"} {
		service, store, _ := nativeUAFlowService(t)
		out, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, false, query))
		if err != nil || out.Outcome != "REDIRECT" || len(out.Receipts) != 0 || slices.Contains(store.events, "select") {
			t.Fatal("guest branch invented an update or denied original redirect", err, store.events)
		}
		sid := nativeUAFlowSID(t, out.RedirectURL)
		if len(sid) != 6 || sid[0] != "" {
			t.Fatal("guest redirect invented SID1", sid)
		}
	}
}

func TestNativeMemberUADetailTimerUsesPageWidthNotModelWidth(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&display_ver=2&display_cs=0&display_lang=0&display_myua=0&display_width=320"))
	if err != nil || out.TimerSeconds != 30 || len(out.Receipts) != 0 || !slices.Equal(store.events, []string{"model"}) || out.SelectScreen == nil || out.SelectFullWidth == nil {
		t.Fatal("detail branch lost original controls/timer", err)
	}
	sid := nativeUAFlowSID(t, out.TimerURL)
	if len(sid) != 6 || sid[4] != "7" || sid[5] != "320" {
		t.Fatal("detail timer substituted model width", sid)
	}
	full, err := url.Parse(out.SelectFullWidth.URL)
	if err != nil || full.Query().Get("action") != "OK" || full.Query().Get("type") != "1" || full.Query().Get("width") != "0" {
		t.Fatal("full-width GET fields differ")
	}
	if out.Actions[2].URL != "" || out.Actions[2].PendingReason == "" {
		t.Fatal("unbound correction route became active")
	}
}

func TestNativeMemberUAAddOriginalFormAndFormFirstAction(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAAdd(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, ""))
	if err != nil || out.Form == nil || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("add did not read actual options before form", err)
	}
	fields := map[string]string{}
	for _, field := range out.Form.HiddenFields {
		fields[field.Name] = field.Value
	}
	if len(fields) != 6 || fields["action"] != "gomod" || fields["id"] != "" || fields["siteid"] != "1000" || fields["sid"] == "" {
		t.Fatal("original hidden fields changed", fields)
	}
	if _, ok := fields["csrf"]; ok {
		t.Fatal("invented csrf field")
	}
	service, store, _ = nativeUAFlowService(t)
	request := nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=wrong")
	request.Method = http.MethodPost
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Body = io.NopCloser(strings.NewReader("action=gomod&series=s&osystem=o&version=v&namecn=+name+&nameen=n&mode=+wap+&showindex=99&remark=ignored&screen=240X320"))
	out, err = service.LoadNativeMemberUAAdd(context.Background(), request)
	if err != nil || out.Outcome != "COMMITTED" || !slices.Equal(store.events, []string{"options", "add"}) || store.added.NameCN.String() != " name " || store.added.Mode.String() != "wap" || store.added.ShowIndex != 0 || len(store.added.Remark) != 0 || store.added.UserID != 1001 || store.added.SiteID != 1000 {
		t.Fatal("Form-first original add/write differs", err, store.events, store.added)
	}
}

func TestNativeMemberUAAddScreenParsePrecedesRequiredNameAndWrite(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	out, err := service.LoadNativeMemberUAAdd(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=gomod&screen=bad&namecn=&mode="))
	var operation *NativeMemberUAOperationError
	if !errors.As(err, &operation) || operation.Stage != "original UA input normalization" || !slices.Equal(store.events, []string{"options"}) || len(operation.Receipts) != 0 || out.Model != nil {
		t.Fatal("screen failure was changed into a form/required-name no-op", err, store.events)
	}
}

func TestNativeMemberUAWriteFailureRetainsAttemptAndNeverRetries(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	store.fail = "select"
	out, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&action=OK&type=1"))
	var operation *NativeMemberUAOperationError
	if !errors.As(err, &operation) || operation.Stage != "original member UA select" || !operation.RetryForbidden || operation.CommonEffects == nil || len(operation.Receipts) != 1 || !operation.Receipts[0].Attempted || operation.Receipts[0].Committed || out.RedirectURL != "" || !slices.Equal(store.events, []string{"model", "select"}) {
		t.Fatal("failed attempted prefix was discarded/retried", err, store.events)
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("raw exception leaked")
	}
}
