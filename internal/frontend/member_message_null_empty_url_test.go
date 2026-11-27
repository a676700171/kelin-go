package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func TestMemberMessageListDistinguishesOriginalNullAndNonNullEmpty(t *testing.T) {
	for _, null := range []bool{true, false} {
		view := MemberMessageTestList()
		original := "\u6ca1\u6709" + view.List.BoxTitle + "\u4fe1\u606f\uff01"
		if null {
			view.List.RowsState, view.List.Rows, view.List.EmptyMessage = MemberMessageEmpty, nil, original
		} else {
			view.List.RowsState, view.List.Rows, view.List.EmptyMessage = MemberMessageRecords, []MemberMessageRow{}, ""
		}
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if strings.Contains(body, `data-member-message-slot="empty"`) != null || strings.Contains(body, original) != null {
			t.Fatal("original null-only list message was conflated with a non-null empty list", null)
		}
		for _, marker := range []string{`class="message-nav"`, `id="message-search-form"`, `class="message-list"`, `xttz.png`, `data-member-message-link="send"`, `data-member-message-link="clear"`} {
			if !strings.Contains(body, marker) {
				t.Fatal("null/empty correction removed original list structure", marker)
			}
		}
	}
}

func TestMemberMessageDetailOriginalNullAndEmptyHaveNoInventedTip(t *testing.T) {
	var previous string
	for _, state := range []MemberMessageRowsState{MemberMessageEmpty, MemberMessageRecords} {
		view := MemberMessageTestDetail()
		view.Detail.RowsState, view.Detail.Rows, view.Detail.EmptyMessage = state, nil, ""
		if state == MemberMessageRecords {
			view.Detail.Rows = []MemberMessageChatRow{}
		}
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if strings.Contains(body, `data-member-message-slot="empty"`) || strings.Contains(body, `data-member-message-row=`) {
			t.Fatal("detail null/empty query manufactured an original-absent message or row")
		}
		for _, marker := range []string{`class="message-top"`, `data-member-message-slot="reply-form"`, `data-member-message-slot="chat"`, `data-member-message-link="delete-current"`, `data-member-message-link="save"`, MemberMessageLabels(view.Lang)["Recent"]} {
			if !strings.Contains(body, marker) {
				t.Fatal("detail null/empty correction removed original structure", marker)
			}
		}
		if previous != "" && previous != body {
			t.Fatal("original detail null and non-null empty queries rendered differently")
		}
		previous = body
	}
}

func TestMemberMessageRowsStatesStillRequireExplicitConfirmation(t *testing.T) {
	for _, tc := range []struct {
		state            MemberMessageRowsState
		count            int
		empty            string
		listOK, detailOK bool
	}{
		{MemberMessageRecords, 0, "", true, true},
		{MemberMessageRecords, 1, "", true, true},
		{MemberMessageEmpty, 0, "Actual original null-list message", true, false},
		{MemberMessageEmpty, 0, "", false, true},
		{MemberMessageEmpty, 1, "", false, false},
		{MemberMessageRecords, 0, "Invented empty detail message", false, false},
		{MemberMessageRecords, -1, "", false, false},
		{MemberMessageRowsState(""), 0, "", false, false},
		{MemberMessageRowsState("UNCONFIRMED"), 0, "", false, false},
	} {
		if (MemberMessageValidateRows(tc.state, tc.count, tc.empty) == nil) != tc.listOK || (MemberMessageValidateDetailRows(tc.state, tc.count, tc.empty) == nil) != tc.detailOK {
			t.Fatal("explicit original null/empty state validation changed", tc)
		}
	}
}

func memberMessageSuccessorReturn(path, nested string) string {
	query := url.Values{"siteid": {"1000"}}
	if nested != "" {
		query.Set("backurl", nested)
	}
	return path + "?" + query.Encode()
}

func TestMemberMessageNestedNativeReturnsPreserveScopeAndSearchText(t *testing.T) {
	page := MemberMessageTestPage()
	leaf := "/myfile.html?siteid=1000&sid=" + url.QueryEscape(page.SID) + "&key=" + url.QueryEscape("literal .aspx / old search text")
	target := memberMessageSuccessorReturn(MemberMessageListPath, leaf)
	for _, value := range []string{
		MemberMessageListPath + "?siteid=1000&key=" + url.QueryEscape("/waplogin.aspx?sid=ordinary-search-text"),
		MemberMessageListPath + "?siteid=1000&backurl=",
		target,
		memberMessageSuccessorReturn(MemberMessageListPath, target),
		memberMessageSuccessorReturn(MemberMessageListPath, "/myfile.html?siteid=1000&%73id="+url.QueryEscape(page.SID)),
	} {
		if err := MemberMessageURL(value, page, MemberMessageListPath); err != nil {
			t.Fatal("valid native return or ordinary search text was rejected", value, err)
		}
	}
	for i := 0; i < 3; i++ {
		target = memberMessageSuccessorReturn(MemberMessageListPath, target)
	}
	if err := MemberMessageURL(target, page); err != nil {
		t.Fatal("four native return levels must remain accepted", err)
	}
	if MemberMessageURL(memberMessageSuccessorReturn(MemberMessageListPath, target), page) == nil {
		t.Fatal("unbounded nested return URLs were accepted")
	}
}

func TestMemberMessageNestedReturnsRejectForeignOrMultiplyEncodedNavigation(t *testing.T) {
	page := MemberMessageTestPage()
	for _, nested := range []string{
		"https://outside.invalid/myfile.html?siteid=1000",
		"//outside.invalid/myfile.html?siteid=1000",
		"/waplogin.aspx?siteid=1000",
		"/../myfile.html?siteid=1000",
		"/myfile.html?siteid=1001",
		"/myfile.html?siteid=1000&sid=foreign-captured-sid",
		"/myfile.html?siteid=1000&SID=" + url.QueryEscape(page.SID),
		"/myfile.html?siteid=1000&sid=" + url.QueryEscape(page.SID) + "&sid=" + url.QueryEscape(page.SID),
		"/myfile.html?siteid=1000&password=not-a-real-password",
		"/myfile.html?siteid=1000#unexpected-fragment",
		"/myfile.html?siteid=%zz",
		url.QueryEscape("/myfile.html?siteid=1000&sid=foreign-captured-sid"),
		url.QueryEscape("/myfile.html"),
		"/my%2566ile.html?siteid=1000",
		"/myfile.html?siteid=1000&%2573id=foreign-captured-sid",
		"/myfile.html?siteid=1000&%2562ackurl=" + url.QueryEscape("/myfile.html?sid=foreign-captured-sid"),
	} {
		if MemberMessageURL(memberMessageSuccessorReturn(MemberMessageListPath, nested), page) == nil {
			t.Fatal("unsafe nested navigation was accepted", nested)
		}
	}
	if MemberMessageURL(MemberMessageListPath+"?siteid=1000&%2562ackurl="+url.QueryEscape("/myfile.html?sid=foreign-captured-sid"), page) == nil {
		t.Fatal("double-encoded top-level backurl field bypassed recursive validation")
	}
}

func TestMemberMessagePublicReturnsRejectSIDAtEveryNestedLevelAtomically(t *testing.T) {
	for _, nested := range []string{
		"/myfile.html?siteid=1000&sid=foreign-captured-sid",
		"/myfile.html?siteid=1000&sid=synthetic-test-only",
		memberMessageSuccessorReturn("/myfile.html", "/wapindex.html?siteid=1000&sid=foreign-captured-sid"),
		"/myfile.html?siteid=1000&%2573id=foreign-captured-sid",
	} {
		view := MemberMessageTestCompose()
		view.Outcome, view.Message = MemberMessageDenied, "Actual public denial"
		view.ReturnLinks = []MemberMessageLink{{Key: "parent", Label: "Back", URL: memberMessageSuccessorReturn(MemberMessageListPath, nested)}}
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("public nested return leaked captured SID or wrote a partial page", nested)
		}
	}
	view := MemberMessageTestCompose()
	view.Outcome, view.Message = MemberMessageDenied, "Actual public denial"
	view.ReturnLinks = []MemberMessageLink{{Key: "parent", Label: "Back", URL: memberMessageSuccessorReturn(MemberMessageListPath, "/wapindex.html?siteid=1000&key="+url.QueryEscape("literal .aspx text"))}}
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal("public native return without SID was rejected", err)
	}
	if strings.Contains(out.String(), "synthetic-test-only") || strings.Contains(out.String(), `data-member-message-slot="compose-form"`) {
		t.Fatal("public safe return restored private state")
	}
}

func TestMemberMessageHiddenBackURLUsesSameNestedScopeGuard(t *testing.T) {
	view := MemberMessageTestCompose()
	for i := range view.Compose.Form.HiddenFields {
		if view.Compose.Form.HiddenFields[i].Name == "backurl" {
			view.Compose.Form.HiddenFields[i].Value = memberMessageSuccessorReturn("/myfile.html", "/wapindex.html?siteid=1000&sid=synthetic-test-only")
		}
	}
	if err := MemberMessageValidateView(view); err != nil {
		t.Fatal("same-identity native form return was rejected", err)
	}
	for i := range view.Compose.Form.HiddenFields {
		if view.Compose.Form.HiddenFields[i].Name == "backurl" {
			view.Compose.Form.HiddenFields[i].Value = memberMessageSuccessorReturn("/myfile.html", "/wapindex.html?siteid=1000&sid=foreign-captured-sid")
		}
	}
	var out bytes.Buffer
	out.WriteString("unchanged")
	if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
		t.Fatal("hidden nested return bypassed scope checks or wrote a partial form")
	}
}

func TestMemberMessageEmptySuccessorPreservesPrivateAndReceiptGuards(t *testing.T) {
	for _, mutate := range []func(*MemberMessageView){
		func(v *MemberMessageView) { v.Navigation.State = NativeAccountGuest },
		func(v *MemberMessageView) { v.Detail.ReplyForm.HiddenFields = MemberMessageTestHidden("gomod", false) },
		func(v *MemberMessageView) { v.Detail.BackLink.URL = MemberMessageListPath + "?siteid=1001" },
		func(v *MemberMessageView) {
			v.Detail.RefreshLink.URL = MemberMessageDetailPath + "?siteid=1000&sid=foreign-captured-sid"
		},
		func(v *MemberMessageView) {
			v.Receipt = &MemberMessageReceipt{Operation: "send", WriteConfirmed: true, ReadbackConfirmed: true}
		},
		func(v *MemberMessageView) { v.Detail.RowsState = MemberMessageRowsState("") },
		func(v *MemberMessageView) { v.Detail.EmptyMessage = "Invented detail empty message" },
	} {
		view := MemberMessageTestDetail()
		view.Detail.RowsState, view.Detail.Rows, view.Detail.EmptyMessage = MemberMessageEmpty, nil, ""
		mutate(&view)
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("null/empty correction weakened private admission, form, URL or receipt guard")
		}
	}
}
