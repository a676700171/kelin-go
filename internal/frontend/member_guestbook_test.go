package frontend

import (
	"bytes"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// NOTRUN: these ordinary renderer tests require the complete sealed family.
func memberGuestbookFixture() MemberGuestbookView {
	page := memberMobileUAFixture(MemberMobileUAViewKind).PageContext
	link := func(key, path string, args map[string]string) BookListLink {
		q := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
		for key, value := range args {
			q.Set(key, value)
		}
		return BookListLink{Key: key, Label: key, URL: path + "?" + q.Encode()}
	}
	v := MemberGuestbookView{Page: page, Outcome: "READY_SOURCE", Version: "2", Order: "0", TargetUserIDText: "01001", Face: "face", SourceNonce: "54321", ContentInputName: "content", ContentPostFieldName: "content", PagerInputName: "page", Total: 30, PageSize: 10, CurrentPage: 3, Index: 20, ListAttempted: true, ListReached: true, Entries: []MemberGuestbookEntry{}, IPTimeText: "15", ZoneLimitText: "20"}
	v.Parent = link("parent", MemberUserInfoPath, map[string]string{"touserid": v.TargetUserIDText})
	v.MyFile = link("myfile", MyFilePath, nil)
	control := map[string]string{"action": "class", "page": "3", "touserid": v.TargetUserIDText, "ot": "0", "go": v.SourceNonce}
	v.OrderActions = []BookListLink{link("newest", MemberGuestbookPath, control)}
	control["ot"] = "1"
	v.OrderActions = append(v.OrderActions, link("earliest", MemberGuestbookPath, control))
	control["ot"] = "0"
	v.FacePicker = link("face", "/bbs/userguessbook_pic.html", control)
	v.Form = &MemberUserInfoGuestbookForm{ActionURL: MemberGuestbookPath, HiddenFields: []NativeHiddenField{{Name: "action", Value: "add"}, {Name: "touserid", Value: v.TargetUserIDText}, {Name: "siteid", Value: page.SiteID}, {Name: "face", Value: v.Face}, {Name: "classid", Value: page.ClassID}, {Name: "sid", Value: page.SID}}}
	fields := []NativeHiddenField{{Name: "action", Value: "class"}, {Name: "siteid", Value: page.SiteID}, {Name: "classid", Value: page.ClassID}, {Name: "touserid", Value: v.TargetUserIDText}, {Name: "ot", Value: v.Order}, {Name: "getTotal", Value: "30"}}
	q := url.Values{}
	for _, f := range fields {
		q.Set(f.Name, f.Value)
	}
	v.Pager = &MemberGuestbookPager{Version: "2", Language: page.Lang, Flag: "1", Mode: "classic", SourceLink: MemberGuestbookPath + "?" + q.Encode(), SourceNonce: v.SourceNonce, Total: 30, PageSize: 10, PageCount: 3, TopPage: 3, BottomPage: 3, TopVisible: true, TopWrapped: true, TopNext: 4, TopPrevious: 2, BottomVisible: true, BottomWrapped: true, BottomPreviousVisible: true, BottomNext: 4, BottomPrevious: 2, InputPage: 3, LoadMore: true, Classic: true, NeedsNativeScript: true, GETFields: fields}
	return v
}
func memberGuestbookText(v MemberGuestbookView) MemberGuestbookView {
	v.Version = "1"
	v.ContentInputName = "con" + v.SourceNonce + "tent"
	v.OrderActions = v.OrderActions[1:]
	v.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{}}
	p := *v.Pager
	p.Version = "1"
	p.TopWrapped = false
	p.TopTextBreak = true
	p.BottomWrapped = false
	p.TextForm = true
	p.LoadMore = false
	p.NeedsNativeScript = false
	p.GETFields = nil
	v.Pager = &p
	return v
}
func memberGuestbookBody(t *testing.T, v MemberGuestbookView) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMemberGuestbook(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
func memberGuestbookAddEntry(v *MemberGuestbookView, id string, number int64, alternate bool) {
	q := url.Values{"siteid": {v.Page.SiteID}, "classid": {v.Page.ClassID}, "action": {"go"}, "touserid": {v.TargetUserIDText}, "page": {"3"}, "reid": {id}, "ot": {v.Order}}
	v.Entries = append(v.Entries, MemberGuestbookEntry{Number: number, Alternate: alternate, Content: &BookViewContent{HTML: "<b>actual source content</b>"}, Reply: BookListLink{Key: "guestbook-reply", Label: "reply", URL: "/bbs/userguessbook_re.html?" + q.Encode()}})
}

func TestMemberGuestbookOriginalHTMLSlotsAndSixHiddenFields(t *testing.T) {
	body := memberGuestbookBody(t, memberGuestbookFixture())
	last := -1
	for _, slot := range []string{`class="subtitle"`, `class="content"`, `name="content"`, `name="action"`, `name="touserid"`, `name="siteid"`, `name="face"`, `name="classid"`, `name="sid"`, `name="g"`, `class="btSelect"`, `data-guestbook-list="1"`, `data-guestbook-pager="classic"`} {
		at := strings.Index(body, slot)
		if at <= last {
			t.Fatal("original guestbook form/slot order changed", slot)
		}
		last = at
	}
	for _, invented := range []string{`name="csrf"`, `name="actiontoken"`, `name="backurl"`, `name="r"`} {
		if strings.Contains(body, invented) {
			t.Fatal("invented standalone guestbook field", invented)
		}
	}
	if !strings.Contains(body, `rows="5"`) || !strings.Contains(body, `class="KL_textarea"`) || !strings.Contains(body, `value="01001"`) {
		t.Fatal("actual textarea/raw target disappeared")
	}
	if !strings.Contains(body, "<!--listS-->") || !strings.Contains(body, "<!--listE-->") {
		t.Fatal("original emitted HTML list markers disappeared")
	}
}
func TestMemberGuestbookTextNonceInputPostsContentThroughTrustedBridge(t *testing.T) {
	body := memberGuestbookBody(t, memberGuestbookText(memberGuestbookFixture()))
	if !strings.Contains(body, `name="con54321tent"`) || !strings.Contains(body, `maxlength="300"`) || !strings.Contains(body, `data-guestbook-post-field="content"`) || strings.Contains(body, `<textarea`) {
		t.Fatal("original TEXT nonce input/protocol disappeared")
	}
	if !strings.Contains(body, `disabled data-guestbook-bridge-submit="1"`) || strings.Contains(body, `<postfield`) || strings.Contains(body, `<go `) {
		t.Fatal("TEXT native bridge became legacy WML execution or unbridged submit")
	}
}
func TestMemberGuestbookTextTopTogglePagerAndTailOrder(t *testing.T) {
	v := memberGuestbookText(memberGuestbookFixture())
	v.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{{Text: "actual GetVS tail"}}}
	memberGuestbookAddEntry(&v, "77", 10, false)
	body := memberGuestbookBody(t, v)
	last := -1
	for _, slot := range []string{`data-guestbook-operation="parent"`, `data-guestbook-operation="earliest"`, `data-guestbook-form="text"`, `data-guestbook-top-pager="1"`, `data-guestbook-list="1"`, `data-guestbook-pager="classic"`, `actual GetVS tail`} {
		at := strings.Index(body, slot)
		if at <= last {
			t.Fatal("original TEXT source placement changed", slot)
		}
		last = at
	}
	if strings.Contains(body, `data-guestbook-operation="newest"`) {
		t.Fatal("TEXT fabricated a second order toggle")
	}
}
func TestMemberGuestbookNullAndCompletedEmptyBranchesRemainDistinct(t *testing.T) {
	v := memberGuestbookFixture()
	body := memberGuestbookBody(t, v)
	if strings.Contains(body, "\u6682\u65e0\u7559\u8a00\u8bb0\u5f55") {
		t.Fatal("completed empty list got null-only placeholder")
	}
	v.SourceListNil = true
	v.Entries = nil
	body = memberGuestbookBody(t, v)
	if !strings.Contains(body, `data-guestbook-null-list="1"`) {
		t.Fatal("original nil-list placeholder disappeared")
	}
}
func TestMemberGuestbookFloorsAlternationAndRealDeleteCapability(t *testing.T) {
	v := memberGuestbookFixture()
	memberGuestbookAddEntry(&v, "77", 10, false)
	memberGuestbookAddEntry(&v, "76", 9, true)
	del := v.Entries[0].Reply
	del.Key = "guestbook-delete"
	del.URL = strings.Replace(del.URL, "_re.html", "_del.html", 1)
	v.Entries[0].Delete = &del
	body := memberGuestbookBody(t, v)
	if !strings.Contains(body, "[10\u697c]") || !strings.Contains(body, "[9\u697c]") || !strings.Contains(body, `class="line1"`) || !strings.Contains(body, `class="line2"`) || strings.Count(body, `data-guestbook-operation="guestbook-delete"`) != 1 {
		t.Fatal("original floor/alternation/delete projection changed")
	}
}
func TestMemberGuestbookPendingRichEntryKeepsReplySlot(t *testing.T) {
	v := memberGuestbookFixture()
	memberGuestbookAddEntry(&v, "77", 10, false)
	v.Outcome = "PENDING"
	v.PendingReason = "real presentation pending"
	v.Entries[0].Content = nil
	v.Entries[0].PendingReason = "row transform pending"
	v.PendingSlots = []MemberUserInfoPendingSlot{{Key: "guestbook-content", Reason: "source transform unsupported"}}
	body := memberGuestbookBody(t, v)
	if !strings.Contains(body, `data-guestbook-operation="guestbook-reply"`) || !strings.Contains(body, "row transform pending") || !strings.Contains(body, "source transform unsupported") {
		t.Fatal("pending rich content removed original entry/capability position")
	}
}
func TestMemberGuestbookPendingFaceRetainsImageWithoutAnchor(t *testing.T) {
	v := memberGuestbookFixture()
	v.FacePicker.URL = ""
	v.FacePicker.PendingReason = "unbound real face registrar"
	body := memberGuestbookBody(t, v)
	if !strings.Contains(body, `src="/bbs/face/face.gif"`) || !strings.Contains(body, "unbound real face registrar") || strings.Contains(body, `<a href="/bbs/userguessbook_pic`) {
		t.Fatal("pending face picker fabricated link or removed actual image")
	}
}
func TestMemberGuestbookMissingNoncePreservesListAndHTMLForm(t *testing.T) {
	v := memberGuestbookFixture()
	v.SourceNonce = ""
	v.SourceNoncePending = true
	v.Pager.SourceNonce = ""
	for i := range v.OrderActions {
		v.OrderActions[i].URL = ""
		v.OrderActions[i].PendingReason = "source nonce pending"
	}
	v.FacePicker.URL = ""
	v.FacePicker.PendingReason = "source nonce pending"
	memberGuestbookAddEntry(&v, "77", 10, false)
	body := memberGuestbookBody(t, v)
	if !strings.Contains(body, `name="content"`) || !strings.Contains(body, "actual source content") || !strings.Contains(body, "original page nonce provider is not bound") {
		t.Fatal("missing display nonce prevented real list/native HTML form")
	}
	v = memberGuestbookText(v)
	v.ContentInputName = ""
	body = memberGuestbookBody(t, v)
	if strings.Contains(body, `data-guestbook-form="text"`) || !strings.Contains(body, "actual source content") {
		t.Fatal("missing TEXT nonce created fallback con0tent or discarded reached list")
	}
}
func TestMemberGuestbookOriginalInfoGuardsKeepFormAndList(t *testing.T) {
	for _, info := range []string{"OK", "NULL", "REPEAT", "WAITING", "MAX", "LOCK"} {
		t.Run(info, func(t *testing.T) {
			v := memberGuestbookFixture()
			v.Info = info
			v.ModerationNotice = info == "OK"
			memberGuestbookAddEntry(&v, "77", 10, false)
			body := memberGuestbookBody(t, v)
			if !strings.Contains(body, `name="content"`) || !strings.Contains(body, "actual source content") || !strings.Contains(body, `role="status"`) {
				t.Fatal("source guard became success-only redirect or discarded suffix list")
			}
		})
	}
}
func TestMemberGuestbookSourceErrorEscapesPublicErrorAndKeepsSafeForm(t *testing.T) {
	v := memberGuestbookFixture()
	v.Outcome = "SOURCE_ERROR"
	v.PublicError = "<script>not raw diagnostics</script>"
	v.ListReached = false
	v.SourceListNil = true
	v.Entries = nil
	body := memberGuestbookBody(t, v)
	if strings.Contains(body, v.PublicError) || !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, `name="content"`) {
		t.Fatal("source error leaked markup or removed original form")
	}
}
func TestMemberGuestbookSevenArgumentPagerDoesNotAcquireNonceFields(t *testing.T) {
	v := memberGuestbookFixture()
	data := memberGuestbookTemplateData{}
	if err := memberGuestbookPreparePager(v, &data); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{data.PagerDisplay.SourceLink, data.PagerDisplay.TopNextURL, data.PagerDisplay.NextURL, data.PagerDisplay.PreviousURL} {
		u, _ := url.Parse(raw)
		if u.Query().Has("go") || u.Query().Has("r") || u.Query().Has("sid") {
			t.Fatal("seven-argument pager acquired a nonce/SID", raw)
		}
	}
	if !reflect.DeepEqual(v.Pager.GETFields, data.PagerDisplay.Hidden) {
		t.Fatal("original pager GETFields order/value changed")
	}
}
func TestMemberGuestbookRejectsNonceOnReplyDeleteAndPager(t *testing.T) {
	for _, mutate := range []func(*MemberGuestbookView){func(v *MemberGuestbookView) { v.Pager.SourceLink += "&go=54321" }, func(v *MemberGuestbookView) {
		memberGuestbookAddEntry(v, "77", 10, false)
		v.Entries[0].Reply.URL += "&go=54321"
	}, func(v *MemberGuestbookView) { v.Pager.SourceNonce = "54322" }} {
		v := memberGuestbookFixture()
		mutate(&v)
		if ValidateMemberGuestbookView(v) == nil {
			t.Fatal("foreign nonce slot admitted")
		}
	}
}
func TestMemberGuestbookRejectsInventedTokensAndChangedHiddenContext(t *testing.T) {
	for _, field := range []NativeHiddenField{{Name: "csrf", Value: "fake"}, {Name: "go", Value: "54321"}, {Name: "backurl", Value: "/myfile.html"}} {
		v := memberGuestbookFixture()
		v.Form.HiddenFields = append(v.Form.HiddenFields, field)
		if ValidateMemberGuestbookView(v) == nil {
			t.Fatal("invented guestbook hidden admitted", field.Name)
		}
	}
	v := memberGuestbookFixture()
	v.Form.HiddenFields[1].Value = "1001"
	if ValidateMemberGuestbookView(v) == nil {
		t.Fatal("raw source target was normalized")
	}
}
func TestMemberGuestbookRejectsForeignDuplicateASPXAndWrongRowTargets(t *testing.T) {
	for _, mutate := range []func(*MemberGuestbookView){func(v *MemberGuestbookView) { v.Parent.URL += "&siteid=1000" }, func(v *MemberGuestbookView) {
		v.FacePicker.URL = strings.Replace(v.FacePicker.URL, "siteid=1000", "siteid=2000", 1)
	}, func(v *MemberGuestbookView) { v.Form.ActionURL = "/bbs/userguessbook.aspx" }, func(v *MemberGuestbookView) { v.Face = "../secret" }, func(v *MemberGuestbookView) {
		v.Pager.SourceLink = strings.Replace(v.Pager.SourceLink, ".html", ".aspx", 1)
	}} {
		v := memberGuestbookFixture()
		mutate(&v)
		if ValidateMemberGuestbookView(v) == nil {
			t.Fatal("invalid source context admitted")
		}
	}
}
func TestMemberGuestbookGroupedPagerHasOriginalThreeOrEightChoices(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		v := memberGuestbookFixture()
		v.Version = version
		p := v.Pager
		p.Version = version
		p.Flag = "3"
		p.Mode = "grouped"
		p.BottomWrapped = false
		p.BottomPreviousVisible = true
		p.InputPage = 4
		p.LoadMore = false
		p.Classic = false
		p.GETFields = nil
		p.GroupFirst = 1
		p.GroupLast = 3
		body := memberGuestbookBody(t, v)
		if !strings.Contains(body, `name="custompage"`) || !strings.Contains(body, `<strong>3</strong>`) {
			t.Fatal("source grouped choices/input disappeared", version)
		}
	}
}
func TestMemberGuestbookSelectPagerRangeStaysLazyAndActual(t *testing.T) {
	v := memberGuestbookFixture()
	p := v.Pager
	p.Flag = "2"
	p.Mode = "select"
	p.BottomWrapped = false
	p.InputPage = 0
	p.LoadMore = false
	p.Classic = false
	p.GETFields = nil
	p.SelectFirst = 1
	p.SelectLast = 3
	body := memberGuestbookBody(t, v)
	if !strings.Contains(body, `name="lp"`) || !strings.Contains(body, `data-guestbook-select-last="3"`) || strings.Count(body, "<option ") != 1 {
		t.Fatal("native select lost source range or eagerly expanded source pages")
	}
}
func TestMemberGuestbookUnknownPaginationPolicyKeepsOriginalNoClassicBranch(t *testing.T) {
	v := memberGuestbookFixture()
	p := v.Pager
	p.Flag = "unknown"
	p.BottomVisible = false
	p.BottomWrapped = false
	p.BottomPreviousVisible = false
	p.InputPage = 0
	p.LoadMore = false
	p.Classic = false
	p.NeedsNativeScript = false
	p.GETFields = nil
	body := memberGuestbookBody(t, v)
	if strings.Contains(body, `data-guestbook-pager=`) {
		t.Fatal("nonzero-class source no-pager branch got invented fallback")
	}
}
func TestMemberGuestbookGuestDisplayDoesNotInferMembership(t *testing.T) {
	v := memberGuestbookFixture()
	v.Page.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: LoginPath + "?siteid=1000", RegistrationPendingReason: "unbound"}
	if ValidateMemberGuestbookView(v) != nil {
		t.Fatal("public guestbook required a fabricated member principal")
	}
}
func TestMemberGuestbookDeniedRejectsPayloadAndRewardIsNotAListOutcome(t *testing.T) {
	v := memberGuestbookFixture()
	v.Outcome = "DENIED"
	if ValidateMemberGuestbookView(v) == nil {
		t.Fatal("denied source payload admitted")
	}
	v = MemberGuestbookView{Page: v.Page, Outcome: "DENIED", Version: "2"}
	body := memberGuestbookBody(t, v)
	if strings.Contains(body, "<form") || strings.Contains(body, `data-guestbook-list="1"`) {
		t.Fatal("denied generated source controls")
	}
	v = memberGuestbookFixture()
	v.Outcome = "REWARD"
	if ValidateMemberGuestbookView(v) == nil {
		t.Fatal("terminating reward became a guestbook list")
	}
}
func TestMemberGuestbookUnsafeRichIsAtomicAndSourceDTOUnchanged(t *testing.T) {
	v := memberGuestbookFixture()
	memberGuestbookAddEntry(&v, "77", 10, false)
	before := *v.Entries[0].Content
	hidden := append([]NativeHiddenField(nil), v.Form.HiddenFields...)
	_ = memberGuestbookBody(t, v)
	if !reflect.DeepEqual(before, *v.Entries[0].Content) || !reflect.DeepEqual(hidden, v.Form.HiddenFields) {
		t.Fatal("renderer mutated real source DTO")
	}
	v.Entries[0].Content = &BookViewContent{HTML: `<img src="/x" onerror="write()">`}
	var b bytes.Buffer
	if RenderMemberGuestbook(&b, v) == nil || b.Len() != 0 {
		t.Fatal("unsafe rich fragment wrote a partial page")
	}
}
