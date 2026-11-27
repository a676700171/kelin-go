package main

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// Source-only ordinary unit tests. Route and DTO fixtures below are not live
// account admission, storage effects, SQL evidence or an 8080 verification.
func nativeAccountGuestbookTestSource() httpapp.NativeMemberGuestbookView {
	page := frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "SID1-2-0-0-0-320", SiteName: "Fixture site", Lang: "0",
		Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember, LoginURL: frontend.LoginPath + "?siteid=1000",
			MyFileURL: frontend.MyFilePath + "?siteid=1000&sid=SID1-2-0-0-0-320", LogoutURL: frontend.LogoutPath + "?siteid=1000&sid=SID1-2-0-0-0-320", RegistrationPendingReason: "unbound"}}
	link := func(key, path string, extra map[string]string) frontend.BookListLink {
		q := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
		for name, value := range extra {
			q.Set(name, value)
		}
		return frontend.BookListLink{Key: key, Label: key, URL: path + "?" + q.Encode()}
	}
	view := httpapp.NativeMemberGuestbookView{Page: page, Outcome: "READY_SOURCE", Version: "2", LPage: "original", Order: "0", TargetUserIDText: "01001",
		Face: "face", IPTimeText: "15", ZoneLimitText: "20", SourceNonce: "54321", ContentInputName: "content", ContentPostFieldName: "content", PagerInputName: "page",
		Total: 30, PageSize: 10, CurrentPage: 3, Index: 20, ListAttempted: true, ListReached: true, Entries: []httpapp.NativeMemberGuestbookEntry{}}
	view.Parent = link("parent", frontend.MemberUserInfoPath, map[string]string{"touserid": view.TargetUserIDText})
	view.MyFile = link("myfile", frontend.MyFilePath, nil)
	control := map[string]string{"action": "class", "page": "3", "touserid": view.TargetUserIDText, "ot": "0", "go": view.SourceNonce}
	view.OrderActions = []frontend.BookListLink{link("newest", frontend.MemberGuestbookPath, control)}
	control["ot"] = "1"
	view.OrderActions = append(view.OrderActions, link("earliest", frontend.MemberGuestbookPath, control))
	control["ot"] = "0"
	view.FacePicker = link("face", "/bbs/userguessbook_pic.html", control)
	view.Form = &frontend.MemberUserInfoGuestbookForm{ActionURL: frontend.MemberGuestbookPath, HiddenFields: []frontend.NativeHiddenField{
		{Name: "action", Value: "add"}, {Name: "touserid", Value: view.TargetUserIDText}, {Name: "siteid", Value: page.SiteID},
		{Name: "face", Value: view.Face}, {Name: "classid", Value: page.ClassID}, {Name: "sid", Value: page.SID}}}
	fields := []auth.NativeMemberGuestbookPagerField{{Name: "action", Value: "class"}, {Name: "siteid", Value: page.SiteID},
		{Name: "classid", Value: page.ClassID}, {Name: "touserid", Value: view.TargetUserIDText}, {Name: "ot", Value: view.Order}, {Name: "getTotal", Value: "30"}}
	view.Pager = &auth.NativeMemberGuestbookPager{Version: "2", Language: page.Lang, Flag: "1", Mode: "classic",
		SourceLink: "/bbs/userGuessBook.aspx?action=class&amp;siteid=1000&amp;classid=7&amp;touserid=01001&amp;ot=0&amp;getTotal=30", SourceNonce: view.SourceNonce,
		Total: 30, PageSize: 10, PageCount: 3, TopPage: 3, BottomPage: 3, TopVisible: true, TopWrapped: true, TopNext: 4, TopPrevious: 2,
		BottomVisible: true, BottomWrapped: true, BottomPreviousVisible: true, BottomNext: 4, BottomPrevious: 2, InputPage: 3,
		LoadMore: true, Classic: true, NeedsNativeScript: true, GETFields: fields}
	return view
}

func nativeAccountGuestbookTestBind(t *testing.T) *nativeAccountMemberGuestbookFrontend {
	t.Helper()
	r := &nativeAccountMemberGuestbookFrontend{}
	engine := gin.New()
	for _, path := range []string{frontend.HomepagePath, frontend.MemberUserInfoPath, httpapp.NativeMemberGuestbookPath} {
		engine.GET(path, func(*gin.Context) {})
		engine.POST(path, func(*gin.Context) {})
	}
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeAccountGuestbookFactorySharesOneUnboundAssetRenderer(t *testing.T) {
	renderer, assets, err := nativeAccountMemberGuestbookFrontendRoutes()
	if err != nil {
		t.Fatal(err)
	}
	r, ok := renderer.(*nativeAccountMemberGuestbookFrontend)
	a, assetOK := assets.(*nativeAccountMemberGuestbookFrontend)
	if !ok || !assetOK || r != a || r.engine != nil {
		t.Fatal("factory did not share one actual unbound adapter")
	}
	rendered, err := renderer.RenderNativeMemberGuestbook(context.Background(), nativeAccountGuestbookTestSource())
	if err == nil || len(rendered.Body) != 0 {
		t.Fatal("unmounted renderer manufactured route admission")
	}
}

func TestNativeAccountGuestbookAssetsRequireAllSameEnginePairsAndRegisterOnce(t *testing.T) {
	for _, missing := range []string{frontend.HomepagePath, frontend.MemberUserInfoPath, httpapp.NativeMemberGuestbookPath} {
		engine := gin.New()
		r := &nativeAccountMemberGuestbookFrontend{}
		for _, path := range []string{frontend.HomepagePath, frontend.MemberUserInfoPath, httpapp.NativeMemberGuestbookPath} {
			engine.GET(path, func(*gin.Context) {})
			if path != missing {
				engine.POST(path, func(*gin.Context) {})
			}
		}
		before := len(engine.Routes())
		if r.RegisterNativeRoutes(engine) == nil || r.engine != nil || len(engine.Routes()) != before {
			t.Fatal("missing actual pair admitted assets", missing)
		}
	}
	r := nativeAccountGuestbookTestBind(t)
	if len(r.engine.Routes()) != 8 {
		t.Fatal("assets registrar claimed a page or omitted a sealed asset")
	}
	before := len(r.engine.Routes())
	if r.RegisterNativeRoutes(r.engine) == nil || r.RegisterNativeRoutes(gin.New()) == nil || len(r.engine.Routes()) != before {
		t.Fatal("adapter registered twice or moved engines")
	}
	duplicate := &nativeAccountMemberGuestbookFrontend{}
	if duplicate.RegisterNativeRoutes(r.engine) == nil || duplicate.engine != nil || len(r.engine.Routes()) != before {
		t.Fatal("duplicate assets were not rejected atomically")
	}
	paths := map[string]int{}
	for _, route := range r.engine.Routes() {
		paths[route.Method+" "+route.Path]++
	}
	if paths["GET "+frontend.MemberGuestbookStylesheetPath] != 1 || paths["GET "+frontend.MemberGuestbookScriptPath] != 1 ||
		paths["GET "+httpapp.NativeMemberGuestbookPath] != 1 || paths["POST "+httpapp.NativeMemberGuestbookPath] != 1 {
		t.Fatal("page and assets lost separate ownership", paths)
	}
}

func TestNativeAccountGuestbookPagerProjectionPreservesOriginalRawQuery(t *testing.T) {
	view := nativeAccountGuestbookTestSource()
	raw := "ot=0&getTotal=30&touserid=%30%31%30%30%31&classid=7&siteid=1000&action=class"
	for _, source := range []string{"/bbs/userGuessBook.aspx?" + raw, "/bbs/userGuessBook.aspx?" + strings.ReplaceAll(raw, "&", "&amp;")} {
		actual, err := nativeAccountGuestbookPagerSource(source, view)
		if err != nil || actual != frontend.MemberGuestbookPath+"?"+raw {
			t.Fatal("purpose projection rebuilt/normalized original query", actual, err)
		}
		u, _ := url.Parse(actual)
		for _, name := range []string{"go", "r", "sid", "page", "backurl"} {
			if u.Query().Has(name) {
				t.Fatal("pager acquired a non-source field", name)
			}
		}
	}
}

func TestNativeAccountGuestbookPagerProjectionRejectsForeignOrWidenedPurpose(t *testing.T) {
	view := nativeAccountGuestbookTestSource()
	original := strings.ReplaceAll(view.Pager.SourceLink, "&amp;", "&")
	for _, source := range []string{
		strings.Replace(original, "userGuessBook.aspx", "userguessbook.aspx", 1), strings.Replace(original, "userGuessBook.aspx", "userguessbook.html", 1),
		"https://foreign.invalid" + original, "//foreign.invalid" + original, original + "#section", original + "&siteid=1000",
		original + "&go=54321", original + "&sid=SID1-2-0-0-0-320", original + "&page=3", original + "&backurl=/myfile.html",
		strings.Replace(original, "touserid=01001", "touserid=1001", 1), strings.Replace(original, "action=class", "action=add", 1),
		strings.Replace(original, "/bbs/", "/%62bs/", 1), original + "&r=54321", original + "&unknown=1",
	} {
		if actual, err := nativeAccountGuestbookPagerSource(source, view); err == nil || actual != "" {
			t.Fatal("foreign/widened source admitted", source, actual)
		}
	}
}

func TestNativeAccountGuestbookMirrorsEverySafeScalarAndActualEntry(t *testing.T) {
	source := nativeAccountGuestbookTestSource()
	source.Info, source.PublicError, source.PendingReason, source.ModerationNotice = "OK", "actual public error", "actual pending", true
	content := &frontend.BookViewContent{HTML: "<b>actual entry</b>"}
	reply := frontend.BookListLink{Key: "guestbook-reply", Label: "reply", PendingReason: "actual reply unbound"}
	deletion := frontend.BookListLink{Key: "guestbook-delete", Label: "delete", PendingReason: "actual delete unbound"}
	source.Items = []frontend.BookViewContent{{HTML: "<b>redundant Items must not replace Entries</b>"}}
	source.Entries = []httpapp.NativeMemberGuestbookEntry{{Number: 10, Content: content, Reply: reply, Delete: &deletion},
		{Number: 9, Alternate: true, PendingReason: "actual second row pending", Reply: reply}}
	source.PendingSlots = []httpapp.NativeMemberUserInfoPendingSlot{{Key: "guestbook-content", Reason: "actual source transform pending"}}
	actual, err := nativeAccountGuestbookView(source)
	if err != nil {
		t.Fatal(err)
	}
	a, s := reflect.ValueOf(actual), reflect.ValueOf(source)
	for i := 0; i < a.NumField(); i++ {
		name := a.Type().Field(i).Name
		if name == "Entries" || name == "PendingSlots" || name == "Pager" {
			continue
		}
		value := s.FieldByName(name)
		if !value.IsValid() || !reflect.DeepEqual(a.Field(i).Interface(), value.Interface()) {
			t.Fatal("safe DTO field was altered/omitted", name)
		}
	}
	expected := []frontend.MemberGuestbookEntry{{Number: 10, Content: content, Reply: reply, Delete: &deletion},
		{Number: 9, Alternate: true, PendingReason: "actual second row pending", Reply: reply}}
	if !reflect.DeepEqual(actual.Entries, expected) || actual.Entries[0].Delete == source.Entries[0].Delete || actual.Entries[1].Delete != nil ||
		!reflect.DeepEqual(actual.PendingSlots, []frontend.MemberUserInfoPendingSlot{{Key: "guestbook-content", Reason: "actual source transform pending"}}) {
		t.Fatal("actual content/capability/pending slots were recalculated")
	}
	ap, sp := reflect.ValueOf(*actual.Pager), reflect.ValueOf(*source.Pager)
	for i := 0; i < ap.NumField(); i++ {
		name := ap.Type().Field(i).Name
		if name == "SourceLink" || name == "GETFields" {
			continue
		}
		value := sp.FieldByName(name)
		if !value.IsValid() || !reflect.DeepEqual(ap.Field(i).Interface(), value.Interface()) {
			t.Fatal("pager scalar changed", name)
		}
	}
	if len(actual.Pager.GETFields) != len(source.Pager.GETFields) {
		t.Fatal("pager field cardinality changed")
	}
	for i, field := range source.Pager.GETFields {
		if actual.Pager.GETFields[i] != (frontend.NativeHiddenField{Name: field.Name, Value: field.Value}) {
			t.Fatal("pager field order/value changed")
		}
	}
}

func TestNativeAccountGuestbookNilEmptyAndReachedPendingWitnessesStayDistinct(t *testing.T) {
	for _, nonnil := range []bool{false, true} {
		source := nativeAccountGuestbookTestSource()
		source.SourceListNil = !nonnil
		source.Entries, source.PendingSlots, source.Pager.GETFields = nil, nil, nil
		if nonnil {
			source.Entries = []httpapp.NativeMemberGuestbookEntry{}
			source.PendingSlots = []httpapp.NativeMemberUserInfoPendingSlot{}
			source.Pager.GETFields = []auth.NativeMemberGuestbookPagerField{}
		}
		actual, err := nativeAccountGuestbookView(source)
		if err != nil || (actual.Entries != nil) != nonnil || (actual.PendingSlots != nil) != nonnil || (actual.Pager.GETFields != nil) != nonnil ||
			actual.SourceListNil != source.SourceListNil || !actual.ListAttempted || !actual.ListReached {
			t.Fatal("nil/completed-empty/reached distinction was lost", actual, err)
		}
	}
	source := nativeAccountGuestbookTestSource()
	source.Outcome = "PENDING"
	source.Entries = []httpapp.NativeMemberGuestbookEntry{{Number: 10, PendingReason: "actual row pending", Reply: frontend.BookListLink{Key: "guestbook-reply", Label: "reply", PendingReason: "unbound"}}}
	actual, err := nativeAccountGuestbookView(source)
	if err != nil || actual.Entries[0].Content != nil || actual.Entries[0].Delete != nil || !actual.ListReached || actual.Outcome != "PENDING" {
		t.Fatal("pending content invented an item or lost source completion")
	}
}

func TestNativeAccountGuestbookResolvedNonceCannotBeReplacedAtPagerBoundary(t *testing.T) {
	source := nativeAccountGuestbookTestSource()
	source.Pager.SourceNonce = "54322"
	if actual, err := nativeAccountGuestbookView(source); err == nil || actual.Pager != nil {
		t.Fatal("mismatched actual nonce guessed a pager nonce")
	}
	source = nativeAccountGuestbookTestSource()
	source.SourceNonce = ""
	source.SourceNoncePending = true
	source.Pager.SourceNonce = ""
	actual, err := nativeAccountGuestbookView(source)
	if err != nil || actual.SourceNonce != "" || actual.Pager.SourceNonce != "" || !actual.SourceNoncePending {
		t.Fatal("missing actual nonce was manufactured")
	}
}

func TestNativeAccountGuestbookRenderUsesActualFrontendAndBranchStatus(t *testing.T) {
	r := nativeAccountGuestbookTestBind(t)
	for _, branch := range []struct {
		outcome string
		status  int
	}{{"READY_SOURCE", 200}, {"PENDING", 503}, {"SOURCE_ERROR", 200}, {"DENIED", 403}} {
		source := nativeAccountGuestbookTestSource()
		source.Outcome = branch.outcome
		if branch.outcome == "PENDING" {
			source.PendingReason = "actual source pending"
		}
		if branch.outcome == "SOURCE_ERROR" {
			source.PublicError = "native guestbook list failed"
			source.ListReached = false
			source.SourceListNil = true
			source.Entries = nil
		}
		if branch.outcome == "DENIED" {
			source = httpapp.NativeMemberGuestbookView{Page: source.Page, Outcome: "DENIED", Version: "2", SourceListNil: true}
		}
		rendered, err := r.RenderNativeMemberGuestbook(context.Background(), source)
		if err != nil || rendered.Status != branch.status || rendered.ContentType != "text/html; charset=utf-8" || len(rendered.Body) == 0 {
			t.Fatal("actual source branch/status failed", branch, err)
		}
		body := string(rendered.Body)
		if branch.outcome != "DENIED" && (!strings.Contains(body, `data-guestbook-list="1"`) || !strings.Contains(body, `name="content"`)) {
			t.Fatal("ordinary branch bypassed actual guestbook frontend")
		}
		if branch.outcome == "DENIED" && (strings.Contains(body, "<form") || strings.Contains(body, `data-guestbook-list="1"`)) {
			t.Fatal("denied branch leaked source controls")
		}
	}
}

func TestNativeAccountGuestbookTEXTMissingNonceKeepsAlreadyReachedRows(t *testing.T) {
	r := nativeAccountGuestbookTestBind(t)
	source := nativeAccountGuestbookTestSource()
	source.Version = "1"
	source.ContentInputName = "con54321tent"
	source.OrderActions = source.OrderActions[1:]
	source.TextTail = &frontend.MemberProfileViewTextTail{Parts: []frontend.MemberProfileViewTailPart{}}
	source.Pager.Version = "1"
	source.Pager.TopWrapped = false
	source.Pager.TopTextBreak = true
	source.Pager.BottomWrapped = false
	source.Pager.TextForm = true
	source.Pager.LoadMore = false
	source.Pager.NeedsNativeScript = false
	source.Pager.GETFields = nil
	source.Entries = []httpapp.NativeMemberGuestbookEntry{{Number: 10, Content: &frontend.BookViewContent{HTML: "<b>actual reached row</b>"},
		Reply: frontend.BookListLink{Key: "guestbook-reply", Label: "reply", PendingReason: "actual reply unbound"}}}
	rendered, err := r.RenderNativeMemberGuestbook(context.Background(), source)
	if err != nil || !strings.Contains(string(rendered.Body), `name="con54321tent"`) || !strings.Contains(string(rendered.Body), `data-guestbook-post-field="content"`) {
		t.Fatal("TEXT actual nonce/input was not carried", err)
	}
	source.Outcome = "PENDING"
	source.SourceNonce = ""
	source.SourceNoncePending = true
	source.ContentInputName = ""
	source.Pager.SourceNonce = ""
	source.OrderActions[0].URL = ""
	source.OrderActions[0].PendingReason = "source nonce pending"
	source.FacePicker.URL = ""
	source.FacePicker.PendingReason = "source nonce pending"
	rendered, err = r.RenderNativeMemberGuestbook(context.Background(), source)
	if err != nil || rendered.Status != 503 || !strings.Contains(string(rendered.Body), "actual reached row") || strings.Contains(string(rendered.Body), `data-guestbook-form="text"`) {
		t.Fatal("missing nonce prevented reached list or created a fallback input", err)
	}
}

func TestNativeAccountGuestbookRewardMapsActualReceiptPageAndEmptyReturnOnly(t *testing.T) {
	r := nativeAccountGuestbookTestBind(t)
	source := nativeAccountGuestbookTestSource()
	source.Outcome = "REWARD_NOTICE"
	source.Reward = &frontend.MemberUserInfoRewardReceipt{ViewerUserID: "1000", TaskCount: "3", MoneyName: "fixture coin", Money: "4", Experience: "5", Completed: true, ReadBackVerified: true}
	source.Parent = frontend.BookListLink{Key: "parent", URL: "/must-not-become-home.aspx"}
	before := *source.Reward
	actual, err := r.reward(source)
	if err != nil || actual.PageContext.Navigation != source.Page.Navigation || actual.Admission != nil || actual.Data != nil ||
		!actual.RewardNotice.Completed || !actual.RewardNotice.ReadBackVerified || !actual.RewardNotice.SourceReturnEmpty || actual.ErrorReturn != (frontend.BookListLink{}) ||
		actual.Home.URL != frontend.HomepagePath+"?siteid=1000" || *source.Reward != before {
		t.Fatal("reward manufactured admission/home/receipt or mutated source", actual, err)
	}
	rendered, err := r.RenderNativeMemberGuestbook(context.Background(), source)
	if err != nil || rendered.Status != 200 || len(rendered.Body) == 0 || strings.Contains(string(rendered.Body), "<form") || strings.Contains(string(rendered.Body), `data-guestbook-list=`) {
		t.Fatal("terminating reward became a guestbook list", err)
	}
	source.RewardBackURL = frontend.MyFilePath + "?siteid=1000&sid=" + source.Page.SID
	source.Reward.SourceReturnEmpty = true
	actual, err = r.reward(source)
	if err != nil || actual.RewardNotice.SourceReturnEmpty || actual.ErrorReturn.Key != "source" || actual.ErrorReturn.URL != source.RewardBackURL {
		t.Fatal("nonempty actual tip return was erased", actual, err)
	}
	if _, err := r.RenderNativeMemberGuestbook(context.Background(), source); err != nil {
		t.Fatal("actual native nonempty tip return failed", err)
	}
}

func TestNativeAccountGuestbookRewardCannotManufactureCompletedOrMemberWitness(t *testing.T) {
	r := nativeAccountGuestbookTestBind(t)
	for _, missing := range []string{"completed", "readback", "member", "receipt", "foreign-return", "wrong-outcome"} {
		source := nativeAccountGuestbookTestSource()
		source.Outcome = "REWARD_NOTICE"
		source.Reward = &frontend.MemberUserInfoRewardReceipt{ViewerUserID: "1000", TaskCount: "3", MoneyName: "fixture coin", Money: "4", Experience: "5", Completed: true, ReadBackVerified: true}
		switch missing {
		case "completed":
			source.Reward.Completed = false
		case "readback":
			source.Reward.ReadBackVerified = false
		case "member":
			source.Page.Navigation = &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest, LoginURL: frontend.LoginPath + "?siteid=1000", RegistrationPendingReason: "unbound"}
		case "receipt":
			source.Reward = nil
		case "foreign-return":
			source.RewardBackURL = "https://foreign.invalid/myfile.html"
		case "wrong-outcome":
			source.Outcome = "READY_SOURCE"
		}
		rendered, err := r.RenderNativeMemberGuestbook(context.Background(), source)
		if err == nil || len(rendered.Body) != 0 {
			t.Fatal("missing actual reward witness produced HTML", missing)
		}
	}
}

func TestNativeAccountGuestbookRenderingIsAtomicAndNeverHandlesRedirect(t *testing.T) {
	r := nativeAccountGuestbookTestBind(t)
	source := nativeAccountGuestbookTestSource()
	source.Outcome = "REDIRECT"
	if actual, err := r.RenderNativeMemberGuestbook(context.Background(), source); err == nil || len(actual.Body) != 0 {
		t.Fatal("renderer handled backend redirect")
	}
	source = nativeAccountGuestbookTestSource()
	source.Entries = []httpapp.NativeMemberGuestbookEntry{{Number: 10, Content: &frontend.BookViewContent{HTML: `<img src="/x" onerror="write()">`},
		Reply: frontend.BookListLink{Key: "guestbook-reply", Label: "reply", PendingReason: "actual unbound"}}}
	if actual, err := r.RenderNativeMemberGuestbook(context.Background(), source); err == nil || len(actual.Body) != 0 {
		t.Fatal("invalid source content produced partial HTML")
	}
	source = nativeAccountGuestbookTestSource()
	source.Pager.GETFields = append(source.Pager.GETFields, auth.NativeMemberGuestbookPagerField{Name: "go", Value: source.SourceNonce})
	if actual, err := r.RenderNativeMemberGuestbook(context.Background(), source); err == nil || len(actual.Body) != 0 {
		t.Fatal("actual renderer admitted widened source GETFields")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if actual, err := r.RenderNativeMemberGuestbook(ctx, nativeAccountGuestbookTestSource()); !errors.Is(err, context.Canceled) || len(actual.Body) != 0 {
		t.Fatal("cancelled context produced a page", err)
	}
}
