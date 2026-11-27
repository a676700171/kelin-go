package frontend

import (
	"bytes"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func memberMobileUAFixture(kind MemberMobileUAKind) MemberMobileUAView {
	page := PageContext{SiteID: "1000", ClassID: "7", SID: "SID1-2-0-0-0-320", SiteName: "Actual site", Lang: "0", Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000&sid=SID1-2-0-0-0-320", LogoutURL: LogoutPath + "?siteid=1000&sid=SID1-2-0-0-0-320", RegistrationPendingReason: "unbound"}}
	back := MyFilePath + "?siteid=1000&sid=SID1-2-0-0-0-320"
	link := func(key, path string, extra url.Values) BookListLink {
		q := url.Values{"siteid": {"1000"}, "classid": {"7"}, "backurl": {back}}
		for name, values := range extra {
			q[name] = values
		}
		return BookListLink{Key: key, Label: key, URL: path + "?" + q.Encode()}
	}
	view := MemberMobileUAView{PageContext: page, Kind: kind, Outcome: MemberMobileUAForm, Variant: MemberProfileViewHTML, Home: BookListLink{Key: "home", Label: "home", URL: HomepagePath + "?siteid=1000"}, SourceReturn: BookListLink{Key: "source", Label: "source", URL: back}}
	if kind == MemberMobileUAViewKind {
		view.Data = &MemberMobileUADetail{ID: "42", Mode: "Actual model", NameCN: "Actual brand", NameEN: "ACTUAL", Series: "Actual series", OSystem: "Actual OS", WidthPX: "240", HeightPX: "320", Version: "WAP2.0", SelectScreen: link("select-screen", MemberMobileUAViewPath, url.Values{"action": {"OK"}, "type": {"1"}, "id": {"42"}}), SelectFullWidth: link("select-full-width", MemberMobileUAViewPath, url.Values{"action": {"OK"}, "type": {"1"}, "id": {"42"}, "width": {"0"}}), Correct: BookListLink{Key: "correct", Label: "correct", PendingReason: "correction registrar unbound"}, Reselect: link("reselect", "/wapstyle/mobileua.html", url.Values{"action": {"OK"}, "key": {"Actual"}})}
		view.Timer = &MemberMobileUATimer{Seconds: 30, URL: MyFilePath + "?siteid=1000&sid=SID1-2-0-0-42-320"}
	} else {
		view.Form = &MemberMobileUAAddForm{ActionURL: MemberMobileUAAddPath, NameCN: "Actual brand", NameEN: "ACTUAL", Mode: "Actual model", Series: "Actual series", OSystem: "Actual OS", Screen: "240X320", Version: "WAP2.0", Brands: []MemberMobileUAOption{{Value: "Actual brand", Label: "Actual brand"}}, Serials: []MemberMobileUAOption{}, Platforms: []MemberMobileUAOption{}, Screens: []MemberMobileUAOption{{Value: "240X320", Label: "240X320"}}, HiddenFields: []NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "id", Value: ""}, {Name: "classid", Value: "7"}, {Name: "siteid", Value: "1000"}, {Name: "backurl", Value: back}, {Name: "sid", Value: page.SID}}}
		view.Parent = link("parent", "/wapstyle/mobileua.html", url.Values{"key": {"Actual"}})
	}
	return view
}

func memberMobileUARender(t *testing.T, view MemberMobileUAView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderMemberMobileUA(&out, view); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestMemberMobileUAOriginalDetailRowsAndGETSelection(t *testing.T) {
	if !memberMobileUAPositiveID("2147483648") || memberMobileUAInsertID("2147483648") {
		t.Fatal("UA model Int64 and inserted identity Int32 boundaries were conflated")
	}
	body := memberMobileUARender(t, memberMobileUAFixture(MemberMobileUAViewKind))
	last := -1
	for _, key := range []string{"mode", "brand", "series", "system", "screen", "version"} {
		position := strings.Index(body, `data-mobileua-row="`+key+`"`)
		if position <= last {
			t.Fatal("original UA row order changed", key)
		}
		last = position
	}
	if !strings.Contains(body, "240X320") || !strings.Contains(body, "action=OK") || !strings.Contains(body, "width=0") || strings.Contains(body, "<form") {
		t.Fatal("detail selector changed from original GET anchors")
	}
	if !strings.Contains(body, `data-mobileua-operation="correct"`) || !strings.Contains(body, "correction registrar unbound") {
		t.Fatal("unbound correction was hidden")
	}
}

func TestMemberMobileUATimerUsesOriginalPageWidthNotModelWidth(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAViewKind)
	body := memberMobileUARender(t, view)
	if !strings.Contains(body, `data-mobileua-timer-seconds="30"`) || !strings.Contains(body, "SID1-2-0-0-42-320") {
		t.Fatal("original detail timer missing")
	}
	view.Timer.URL = strings.Replace(view.Timer.URL, "42-320", "42-240", 1)
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("timer used model width instead of original page width")
	}
}

func TestMemberMobileUAOriginalAddFormFieldsAndNoInventedToken(t *testing.T) {
	body := memberMobileUARender(t, memberMobileUAFixture(MemberMobileUAAddKind))
	last := -1
	for _, field := range []string{"namecn", "nameen", "mode", "series", "osystem", "screen", "version", "action", "id", "classid", "siteid", "backurl", "sid"} {
		position := strings.Index(body, `name="`+field+`"`)
		if position <= last {
			t.Fatal("original UA form control order changed", field)
		}
		last = position
	}
	for _, invented := range []string{`name="csrf"`, `name="actiontoken"`, `name="showindex"`, `name="remark"`} {
		if strings.Contains(body, invented) {
			t.Fatal("invented UA form field", invented)
		}
	}
	if !strings.Contains(body, `method="post"`) || !strings.Contains(body, `name="action" value="gomod"`) || !strings.Contains(body, `name="id" value=""`) {
		t.Fatal("original add protocol changed")
	}
}

func TestMemberMobileUAAddOptionOrderDuplicatesAndCurrentValuesPreserved(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAAddKind)
	view.Form.Brands = []MemberMobileUAOption{{Value: "one", Label: "First"}, {Value: "one", Label: "Second"}}
	before := view.Form.Brands
	body := memberMobileUARender(t, view)
	if strings.Index(body, "First") > strings.Index(body, "Second") || strings.Count(body, `value="one"`) != 2 || !reflect.DeepEqual(before, view.Form.Brands) {
		t.Fatal("original option list reordered/deduplicated/mutated")
	}
}

func TestMemberMobileUAInvalidFormRetainsOptionsButSuccessRequiresReceipt(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAAddKind)
	view.Outcome = MemberMobileUAInvalid
	view.Feedback.Code = "ERR"
	body := memberMobileUARender(t, view)
	if !strings.Contains(body, `name="namecn"`) || !strings.Contains(body, "Actual brand") {
		t.Fatal("invalid add lost original form values")
	}
	view.Outcome = MemberMobileUACommitted
	view.Form = nil
	view.Feedback.Code = ""
	view.Receipt = &MemberMobileUAReceipt{InsertID: "91", Committed: true, ReadBackVerified: true}
	body = memberMobileUARender(t, view)
	if strings.Contains(body, "<form") || !strings.Contains(body, "\u63d0\u4ea4\u6210\u529f") {
		t.Fatal("source add success retained form or lost exact tip")
	}
	view.Receipt.ReadBackVerified = false
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("unverified add success admitted")
	}
}

func TestMemberMobileUAGuestDetailDoesNotRequireInventedMember(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAViewKind)
	view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: LoginPath + "?siteid=1000", RegistrationPendingReason: "unbound"}
	if ValidateMemberMobileUAView(view) != nil {
		t.Fatal("source guest UA display was forced into a member owner")
	}
}

func TestMemberMobileUASafeOutcomesRejectPrivatePayloadAndRenderNoForm(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAAddKind)
	view.Outcome = MemberMobileUAPending
	view.Form = nil
	view.SourceReturn.URL = MyFilePath + "?siteid=1000"
	body := memberMobileUARender(t, view)
	if strings.Contains(body, "<form") || strings.Contains(body, "Actual model") {
		t.Fatal("pending UA leaked original private/form data")
	}
	view.Form = memberMobileUAFixture(MemberMobileUAAddKind).Form
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("pending UA admitted a form")
	}
}

func TestMemberMobileUARejectsWrongTargetsDuplicateQueriesAndTokenFields(t *testing.T) {
	for _, change := range []func(*MemberMobileUAView){
		func(v *MemberMobileUAView) { v.Data.SelectScreen.URL += "&id=42" },
		func(v *MemberMobileUAView) {
			v.Data.SelectScreen.URL = strings.Replace(v.Data.SelectScreen.URL, "siteid=1000", "siteid=2000", 1)
		},
		func(v *MemberMobileUAView) {
			v.Data.SelectFullWidth.URL = strings.Replace(v.Data.SelectFullWidth.URL, "width=0", "width=240", 1)
		},
		func(v *MemberMobileUAView) { v.Timer.Seconds = 10 },
	} {
		view := memberMobileUAFixture(MemberMobileUAViewKind)
		change(&view)
		if ValidateMemberMobileUAView(view) == nil {
			t.Fatal("invalid source UA target admitted")
		}
	}
	view := memberMobileUAFixture(MemberMobileUAAddKind)
	view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{Name: "csrf", Value: "fake"})
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("invented UA add token admitted")
	}
}

func TestMemberMobileUATextVariantKeepsOriginalTailAndReturnPlacement(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAAddKind)
	view.Variant = MemberProfileViewText
	view.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{{Text: "actual source tail"}}}
	body := memberMobileUARender(t, view)
	if !strings.Contains(body, `<p align="left">`) || !strings.Contains(body, "actual source tail") || !strings.Contains(body, `data-mobileua-operation="home"`) {
		t.Fatal("TEXT source layout or tail omitted")
	}
	view.TextTail = nil
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("missing actual source tail silently admitted")
	}
}

func TestMemberMobileUAAtomicEscapingAndRendererNonmutation(t *testing.T) {
	view := memberMobileUAFixture(MemberMobileUAViewKind)
	view.Data.Mode = "<script>actual text</script>"
	before := *view.Data
	body := memberMobileUARender(t, view)
	if strings.Contains(body, "<script>actual text") || !reflect.DeepEqual(before, *view.Data) {
		t.Fatal("UA text escaped incorrectly or source DTO mutated")
	}
	view.Data.Description = &BookViewContent{HTML: `<script>unsafe</script>`}
	var out bytes.Buffer
	if RenderMemberMobileUA(&out, view) == nil || out.Len() != 0 {
		t.Fatal("invalid description wrote partial UA page")
	}
}
