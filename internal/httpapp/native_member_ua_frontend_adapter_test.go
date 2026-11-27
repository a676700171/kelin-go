package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// NOTRUN. These callbacks exercise the real source executor boundary, not
// live option SQL, autocommit, affected-row or readback evidence.
type nativeUAFrontendFlowStore struct {
	*nativeUAFlowStore
	options  repository.NativeMemberUAOptions
	receipt  repository.NativeMemberUserInfoReceipt
	addError error
}

func (f *nativeUAFrontendFlowStore) Options(context.Context) (repository.NativeMemberUAOptions, error) {
	return f.options, f.event("options")
}

func (f *nativeUAFrontendFlowStore) Add(_ context.Context, model auth.NativeMemberUA) (repository.NativeMemberUserInfoReceipt, error) {
	f.added = model
	if err := f.event("add"); err != nil {
		return f.receipt, err
	}
	return f.receipt, f.addError
}

func nativeUAFrontendFlowAdapter(t *testing.T) (NativeMemberUAFrontendAdapter, *nativeUAFrontendFlowStore) {
	t.Helper()
	service, store, _ := nativeUAFlowService(t)
	text := legacy.TextFromString
	callback := &nativeUAFrontendFlowStore{
		nativeUAFlowStore: store,
		options:           repository.NativeMemberUAOptions{Brand: []legacy.Text{text("brand")}, Platform: []legacy.Text{text("platform")}, Screen: []legacy.Text{text("240X320")}, Series: []legacy.Text{text("series")}},
		receipt:           repository.NativeMemberUserInfoReceipt{Stage: "native-ua-add", Attempted: true, Committed: true, ReadBackVerified: true, Affected: 1, InsertID: 91},
	}
	service.Store = callback
	return NewNativeMemberUAFrontendAdapter(service), callback
}

func TestNativeMemberUAFrontendGuestRedirectHasNoViewOrInventedUpdate(t *testing.T) {
	for _, query := range []string{"&id=0", "&id=7&action=OK&type=1"} {
		adapter, store := nativeUAFrontendFlowAdapter(t)
		out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, false, query))
		if err != nil || out.Status != http.StatusFound || out.RedirectURL == "" || !reflect.DeepEqual(out.View, frontend.MemberMobileUAView{}) || slices.Contains(store.events, "select") {
			t.Fatal("guest redirect acquired UI or member write", err, out, store.events)
		}
		sid := nativeUAFlowSID(t, out.RedirectURL)
		if len(sid) != 6 || sid[0] != "" {
			t.Fatal("guest redirect invented source SID1", sid)
		}
	}
}

func TestNativeMemberUAFrontendMemberSelectionAndUnsetReachOneSourceWrite(t *testing.T) {
	for _, tc := range []struct {
		query  string
		events []string
		ua     int64
	}{
		{"&id=0", []string{"select"}, 0},
		{"&id=7&action=OK&type=1&width=0", []string{"model", "select"}, 7},
	} {
		adapter, store := nativeUAFrontendFlowAdapter(t)
		out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, tc.query))
		if err != nil || out.Status != http.StatusFound || !reflect.DeepEqual(out.View, frontend.MemberMobileUAView{}) || !slices.Equal(store.events, tc.events) || store.selected != [3]int64{1000, 1001, tc.ua} {
			t.Fatal("adapter replaced or retried selection", err, out, store.events)
		}
		sid := nativeUAFlowSID(t, out.RedirectURL)
		if len(sid) != 6 || sid[5] != "0" || store.model.WidthPX != 240 {
			t.Fatal("redirect changed source local/full width semantics", sid)
		}
	}
}

func TestNativeMemberUAFrontendDetailUsesActualModelAndPageWidthTimer(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	store.model.Series, store.model.Version = legacy.TextFromString("series"), legacy.TextFromString("WAP2.0")
	store.model.Remark = legacy.TextFromString("not displayed in source detail")
	out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&display_ver=2&display_cs=0&display_lang=0&display_myua=0&display_width=320"))
	if err != nil || out.Status != http.StatusOK || out.View.Outcome != frontend.MemberMobileUAForm || out.View.Data == nil || out.View.Timer == nil || !slices.Equal(store.events, []string{"model"}) {
		t.Fatal("detail lost actual source branch", err, out, store.events)
	}
	data := out.View.Data
	if data.ID != "7" || data.Mode != "wap" || data.NameCN != "model" || data.NameEN != "MODEL" || data.Series != "series" || data.OSystem != "os" || data.WidthPX != "240" || data.HeightPX != "320" || data.Version != "WAP2.0" || data.Description != nil {
		t.Fatal("detail altered fields or exposed unrendered Remark", data)
	}
	sid := nativeUAFlowSID(t, out.View.Timer.URL)
	if out.View.Timer.Seconds != 30 || len(sid) != 6 || sid[4] != "7" || sid[5] != "320" {
		t.Fatal("timer substituted model width", sid)
	}
	full, _ := url.Parse(data.SelectFullWidth.URL)
	home, _ := url.Parse(out.View.Home.URL)
	if full.Query().Get("width") != "0" || full.Query().Get("action") != "OK" || full.Query().Get("type") != "1" || home.Query().Get("classid") != "0" || data.Correct.URL != "" || data.Correct.PendingReason == "" {
		t.Fatal("source GET controls/capabilities changed", data)
	}
	if err := frontend.ValidateMemberMobileUAView(out.View); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberUAFrontendAddMapsCompletedOptionCategoriesAndSixSourceFields(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&key=source"))
	if err != nil || out.View.Form == nil || out.View.Outcome != frontend.MemberMobileUAForm || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("add form duplicated/omitted source option boundary", err, out, store.events)
	}
	form := out.View.Form
	if len(form.Brands) != 1 || form.Brands[0] != (frontend.MemberMobileUAOption{Value: "brand", Label: "brand"}) || form.Platforms[0].Value != "platform" || form.Screens[0].Value != "240X320" || form.Serials[0].Value != "series" || form.Screen != "0X0" || form.Mode != "" {
		t.Fatal("source options or initial model became placeholders", form)
	}
	fields := map[string]string{}
	for _, field := range form.HiddenFields {
		fields[field.Name] = field.Value
	}
	if len(fields) != 6 || fields["action"] != "gomod" || fields["id"] != "" || fields["siteid"] != "1000" || fields["classid"] != out.View.ClassID || fields["sid"] != out.View.SID || fields["backurl"] != out.View.SourceReturn.URL {
		t.Fatal("source hidden ABI changed", fields)
	}
	for _, forbidden := range []string{"csrf", "token", "actiontoken"} {
		if _, exists := fields[forbidden]; exists {
			t.Fatal("invented private command field", forbidden)
		}
	}
	parent, _ := url.Parse(out.View.Parent.URL)
	if parent.Path != NativeMemberUAListPath || parent.Query().Get("key") != "source" || parent.Query().Get("action") != "" || parent.Query().Get("backurl") != out.View.SourceReturn.URL {
		t.Fatal("parent changed source return", out.View.Parent)
	}
	form.HiddenFields[0].Value = "changed"
	if adapter.Service.Routes[NativeMemberUAAddPath] != true {
		t.Fatal("UI mutation changed capabilities")
	}
}

func TestNativeMemberUAFrontendSuccessfulEmptyOptionsAreNonnilWithoutDefaultRows(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	store.options = repository.NativeMemberUAOptions{}
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, ""))
	if err != nil || out.View.Form == nil || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("successful zero-row source options denied", err)
	}
	for _, options := range [][]frontend.MemberMobileUAOption{out.View.Form.Brands, out.View.Form.Platforms, out.View.Form.Screens, out.View.Form.Serials} {
		if options == nil || len(options) != 0 {
			t.Fatal("empty completed query fabricated defaults or stayed nil", options)
		}
	}
}

func TestNativeMemberUAFrontendInvalidUsesNormalizedSourceModelWithoutWrite(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=gomod&screen=240X320&namecn=&nameen=NAME&mode=+wap+&series=S&osystem=OS&version=V"))
	if err != nil || out.View.Outcome != frontend.MemberMobileUAInvalid || out.View.Feedback.Code != "ERR" || out.View.Form == nil || out.View.Receipt != nil || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("invalid branch became write/no-op", err, out, store.events)
	}
	form := out.View.Form
	if form.NameCN != "" || form.NameEN != "NAME" || form.Mode != "wap" || form.Series != "S" || form.OSystem != "OS" || form.Screen != "240X320" || form.Version != "V" {
		t.Fatal("invalid model was reread or renormalized", form)
	}
}

func TestNativeMemberUAFrontendCommittedUsesReceiptIdentityNotZeroModel(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	request := nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=wrong")
	request.Method = http.MethodPost
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Body = io.NopCloser(strings.NewReader("action=gomod&screen=240X320&namecn=+brand+&nameen=NAME&mode=+wap+&series=S&osystem=OS&version=V"))
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), request)
	if err != nil || out.View.Outcome != frontend.MemberMobileUACommitted || out.View.Receipt == nil || out.View.Receipt.InsertID != "91" || !out.View.Receipt.Committed || !out.View.Receipt.ReadBackVerified || out.View.Form != nil || out.View.Data != nil || !slices.Equal(store.events, []string{"options", "add"}) || store.added.ID != 0 || store.added.NameCN.String() != " brand " || store.added.Mode.String() != "wap" {
		t.Fatal("source write/receipt was replaced, retried or guessed", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendSourceFailureKeepsOriginalOperationError(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	store.fail = "select"
	out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&action=OK&type=1"))
	operation, ok := err.(*NativeMemberUAOperationError)
	if !ok || operation.Stage != "original member UA select" || !operation.RetryForbidden || operation.CommonEffects == nil || len(operation.Receipts) != 1 || !operation.Receipts[0].Attempted || !reflect.DeepEqual(out, frontend.MemberMobileUAResult{}) || !slices.Equal(store.events, []string{"model", "select"}) {
		t.Fatal("adapter wrapped/dropped source error or retried write", err, store.events)
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("raw source exception leaked")
	}
}

func TestNativeMemberUAFrontendRejectedIdentityKeepsCommittedPrefix(t *testing.T) {
	for _, mutate := range []func(*repository.NativeMemberUserInfoReceipt){
		func(r *repository.NativeMemberUserInfoReceipt) { r.Stage = "add" },
		func(r *repository.NativeMemberUserInfoReceipt) { r.InsertID = 0 },
		func(r *repository.NativeMemberUserInfoReceipt) { r.InsertID = 2147483648 },
	} {
		adapter, store := nativeUAFrontendFlowAdapter(t)
		mutate(&store.receipt)
		out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=gomod&screen=240X320&namecn=B&mode=M"))
		operation, ok := err.(*NativeMemberUAOperationError)
		if !ok || operation.Stage != "native UA frontend projection" || !operation.RetryForbidden || operation.CommonEffects == nil || len(operation.Receipts) != 1 || operation.Receipts[0] != store.receipt || !reflect.DeepEqual(out, frontend.MemberMobileUAResult{}) || !slices.Equal(store.events, []string{"options", "add"}) {
			t.Fatal("invalid identity became success or lost committed prefix", err, out, store.events)
		}
	}
}

func TestNativeMemberUAFrontendUnboundFormIsPendingAfterReachedOptions(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	delete(adapter.Service.Routes, NativeMemberUAAddPath)
	var diagnostic *NativeMemberUAOperationError
	adapter.Report = func(err *NativeMemberUAOperationError) { diagnostic = err }
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, ""))
	if err != nil || out.Status != http.StatusServiceUnavailable || out.View.Outcome != frontend.MemberMobileUAPending || out.View.Form != nil || out.View.Receipt != nil || diagnostic == nil || diagnostic.CommonEffects == nil || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("unbound form became fake form or stopped source options", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendUnboundReturnAfterWriteKeepsDiagnosticPrefix(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	delete(adapter.Service.Routes, frontend.HomepagePath)
	out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=0"))
	var operation *NativeMemberUAOperationError
	if !errors.As(err, &operation) || !operation.RetryForbidden || len(operation.Receipts) != 1 || !operation.Receipts[0].ReadBackVerified || !reflect.DeepEqual(out, frontend.MemberMobileUAResult{}) || !slices.Equal(store.events, []string{"select"}) {
		t.Fatal("unbound return lost reached unset or guessed home", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendMissingDoesNotInventDetail(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	store.model = nil
	out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7"))
	if err != nil || out.Status != http.StatusNotFound || out.View.Outcome != frontend.MemberMobileUAMissing || out.View.Data != nil || out.View.Form != nil || out.View.Timer != nil || !slices.Equal(store.events, []string{"model"}) {
		t.Fatal("missing model became placeholder", err, out)
	}
}

func TestNativeMemberUAFrontendDeniedKeepsAdmissionAndDoesNotReadUAModel(t *testing.T) {
	service, store, fixture := nativeUAFlowService(t)
	fixture.envelope.site.UAFilter = "bot"
	adapter := NewNativeMemberUAFrontendAdapter(service)
	request := nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7")
	request.Header.Set("User-Agent", "unit-BOT")
	out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), request)
	if err != nil || out.Status != http.StatusForbidden || out.View.Outcome != frontend.MemberMobileUADenied || out.View.Data != nil || out.View.Form != nil || out.View.Timer != nil || out.View.SID != "" || len(store.events) != 0 || fixture.profileReads != 0 {
		t.Fatal("adapter reopened denied UA read/member admission", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendTextUsesReachedSourceTail(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	// Projection-only dormant ver1 contract: latest PageWap upgrades real ver1
	// requests to HTML2 before this branch. No request or write is claimed TEXT.
	source, err := adapter.Service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7"))
	if err != nil || source.Outcome != "READY_SOURCE" || source.TextTail != nil || len(source.Receipts) != 0 {
		t.Fatal("projection fixture did not reach the ordinary read-only source", err, source)
	}
	source.TextTail = nativeProfileSourceTextTail()
	out, err := adapter.project(source, frontend.MemberMobileUAViewKind)
	if err != nil || out.View.Variant != frontend.MemberProfileViewText || out.View.TextTail == nil || len(out.View.TextTail.Parts) != 0 || out.View.Data == nil || !slices.Equal(store.events, []string{"model"}) {
		t.Fatal("text source result acquired fabricated tail or changed reads", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendOptionFailureDoesNotInventEmptyCompletedQueries(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	store.fail = "options"
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, ""))
	operation, ok := err.(*NativeMemberUAOperationError)
	if !ok || operation.Stage != "original UA four option-category reads" || !reflect.DeepEqual(out, frontend.MemberMobileUAResult{}) || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("failed option chain became empty ready form or was retried", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendScreenParseFailureIsNotInvalidForm(t *testing.T) {
	adapter, store := nativeUAFrontendFlowAdapter(t)
	out, err := adapter.LoadMemberMobileUAAddPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, "&action=gomod&screen=bad&namecn=&mode="))
	operation, ok := err.(*NativeMemberUAOperationError)
	if !ok || operation.Stage != "original UA input normalization" || !reflect.DeepEqual(out, frontend.MemberMobileUAResult{}) || !slices.Equal(store.events, []string{"options"}) {
		t.Fatal("screen parse order was changed into required-name feedback", err, out, store.events)
	}
}

func TestNativeMemberUAFrontendProjectionClonesFieldsAndRouteCapabilities(t *testing.T) {
	service, _, _ := nativeUAFlowService(t)
	adapter := NewNativeMemberUAFrontendAdapter(service)
	delete(service.Routes, NativeMemberUAAddPath)
	if !adapter.Service.Routes[NativeMemberUAAddPath] {
		t.Fatal("constructor retained mutable parent route map")
	}
	source, err := adapter.Service.LoadNativeMemberUAAdd(context.Background(), nativeUAFlowRequest(t, NativeMemberUAAddPath, true, ""))
	if err != nil {
		t.Fatal(err)
	}
	out, err := adapter.project(source, frontend.MemberMobileUAAddKind)
	if err != nil || out.View.Form == nil {
		t.Fatal(err)
	}
	out.View.Form.HiddenFields[0].Value = "changed"
	out.View.Form.Brands[0].Value = "changed"
	if source.Form.HiddenFields[0].Value != "gomod" || source.Options.Brand[0].String() != "brand" {
		t.Fatal("projection aliases source command/options")
	}
}

func TestNativeMemberUAFrontendRegistrarDoesNotClaimExistingList(t *testing.T) {
	adapter, _ := nativeUAFrontendFlowAdapter(t)
	view, err := frontend.NewMemberMobileUAFrontend(adapter)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := view.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, route := range engine.Routes() {
		paths[route.Path]++
	}
	if paths[NativeMemberUAListPath] != 0 || paths[NativeMemberUAViewPath] != 2 || paths[NativeMemberUAAddPath] != 2 || len(engine.Routes()) != 6 {
		t.Fatal("detail/add registrar replaced device list or added handlers", paths)
	}
}
