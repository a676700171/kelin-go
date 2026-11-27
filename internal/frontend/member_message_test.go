package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func MemberMessageTestPage() PageContext {
	return PageContext{SiteID: "1000", ClassID: "12", SID: "synthetic-test-only", SiteName: "Message test fixture", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000",
			MyFileURL: "/myfile.html?siteid=1000&classid=12&sid=synthetic-test-only",
			LogoutURL: "/waplogout.html?siteid=1000&classid=12&sid=synthetic-test-only", RegistrationPendingReason: "Test fixture has no registration"}}
}

func MemberMessageTestHidden(action string, csrf bool) []NativeHiddenField {
	fields := []NativeHiddenField{{Name: "action", Value: action}, {Name: "classid", Value: "12"}, {Name: "siteid", Value: "1000"},
		{Name: "types", Value: "0"}, {Name: "issystem", Value: "0"}, {Name: "page", Value: "2"}, {Name: "backurl", Value: "/myfile.html?siteid=1000"}, {Name: "sid", Value: "synthetic-test-only"}}
	if csrf {
		fields = append(fields, NativeHiddenField{Name: "csrf", Value: "synthetic-admitted-nonce"})
	}
	return fields
}

func MemberMessageTestReturns() []MemberMessageLink {
	return []MemberMessageLink{{Key: "parent", Label: "\u8fd4\u56de\u4e0a\u7ea7", URL: "/bbs/messagelist.html?siteid=1000&classid=12&types=0&issystem=0&page=2"},
		{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?siteid=1000"}}
}

func MemberMessageTestCompose() MemberMessageView {
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageComposeKind, Outcome: MemberMessageFormReady,
		Compose: &MemberMessageCompose{Imports: []MemberMessageLink{{Key: "friend", Label: "\u5bfc\u5165\u6211\u7684\u597d\u53cbID", URL: MemberMessageComposePath + "?siteid=1000&classid=12&who=friend"}},
			Form: &MemberMessageForm{ActionURL: MemberMessageComposePath, HiddenFields: MemberMessageTestHidden("gomod", true), Recipients: "123.456", Content: "Actual request text", Title: "Optional title", NeedPassword: true}},
		ReturnLinks: MemberMessageTestReturns()}
}

func MemberMessageTestList() MemberMessageView {
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageListKind, Outcome: MemberMessageReady,
		List: &MemberMessageList{Types: "0", IsSystem: "0", BoxTitle: "\u6536\u4ef6\u7bb1", Total: "0", RowsState: MemberMessageEmpty, EmptyMessage: "\u6682\u65e0\u6536\u4ef6\u7bb1\u4fe1\u606f\uff01",
			Tabs: []MemberMessageTab{{MemberMessageLink: MemberMessageLink{Key: "inbox", Label: "\u6536\u4fe1\u7bb1", URL: MemberMessageListPath + "?siteid=1000&types=0&issystem=0"}, Selected: true},
				{MemberMessageLink: MemberMessageLink{Key: "sent", Label: "\u53d1\u4fe1\u7bb1", URL: MemberMessageListPath + "?siteid=1000&types=2&issystem=0"}},
				{MemberMessageLink: MemberMessageLink{Key: "saved", Label: "\u6536\u85cf\u5939", URL: MemberMessageListPath + "?siteid=1000&types=0&issystem=2"}}},
			Search:       &MemberMessageSearchForm{ActionURL: MemberMessageListPath, HiddenFields: MemberMessageTestHidden("class", false), Placeholder: "\u641c\u7d220\u6761\u5185\u4fe1"},
			SystemNotice: &MemberMessageRow{Nickname: "\u7cfb\u7edf\u901a\u77e5", Title: "Actual system summary", URL: MemberMessageListPath + "?siteid=1000&types=0&issystem=1", Avatar: MemberMessageImage{URL: MemberMessageAssetPath + "xttz.png"}},
			SendLink:     &MemberMessageLink{Key: "send", Label: "\u53d1\u9001\u4fe1\u606f", URL: MemberMessageComposePath + "?siteid=1000&classid=12&types=0"},
			ClearLink:    &MemberMessageLink{Key: "clear", Label: "\u6e05\u7a7a\u6536\u4ef6\u7bb1", URL: MemberMessageDeletePath + "?siteid=1000&action=delall&types=0&issystem=0"}}, ReturnLinks: MemberMessageTestReturns()}
}

func MemberMessageTestDetail() MemberMessageView {
	hidden := append(MemberMessageTestHidden("gomod", true), NativeHiddenField{Name: "toid", Value: "7"}, NativeHiddenField{Name: "title", Value: ""}, NativeHiddenField{Name: "touseridlist", Value: "123"})
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageDetailKind, Outcome: MemberMessageReady,
		Detail: &MemberMessageDetail{ID: "7", PeerID: "123", PeerNickname: "Actual peer", Online: true,
			BackLink:    MemberMessageLink{Key: "back", Label: "Back", URL: MemberMessageListPath + "?siteid=1000&page=2"},
			RefreshLink: MemberMessageLink{Key: "refresh", Label: "Refresh", URL: MemberMessageDetailPath + "?siteid=1000&id=7&r=original-refresh"},
			ReplyForm:   &MemberMessageForm{ActionURL: MemberMessageComposePath, HiddenFields: hidden, Reply: true}, RowsState: MemberMessageRecords,
			Rows: []MemberMessageChatRow{{ID: "7", Date: "2026-11-17", ContentHTML: "<p>Actual <strong>message</strong></p>", Selected: true, Avatar: MemberMessageImage{URL: MemberMessageAssetPath + "xttz.png"}, ProfileLink: MemberMessageLink{Key: "peer", Label: "Peer", URL: "/bbs/userinfo.html?siteid=1000&touserid=123"}}},
			DeleteLinks: []MemberMessageLink{{Key: "delete-current", Label: "\u5220\u9664\u672c\u6761\u4f1a\u8bdd", URL: MemberMessageDeletePath + "?siteid=1000&id=7&action=del"},
				{Key: "delete-page", Label: "\u5220\u9664\u672c\u9875\u4f1a\u8bdd", URL: MemberMessageDeletePath + "?siteid=1000&id=7&action=delother"}},
			ViewLinks: []MemberMessageLink{{Key: "save", Label: "\u8f6c\u5b58\u5230\u6536\u85cf\u5939", URL: MemberMessageListPath + "?siteid=1000&id=7&action=save"},
				{Key: "return-list", Label: "\u8fd4\u56de\u4e0a\u7ea7\u5217\u8868", URL: MemberMessageListPath + "?siteid=1000&page=2"}}}, ReturnLinks: MemberMessageTestReturns()}
}

func TestMemberMessageComposeOriginalFieldsOrderAndNoPasswordEcho(t *testing.T) {
	view := MemberMessageTestCompose()
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	last := -1
	for _, field := range []string{"name=\"touseridlist\"", "name=\"content\" rows=\"5\"", "name=\"title\"", "type=\"password\" name=\"needpw\" value=\"\"", "name=\"action\"", "type=\"submit\" name=\"g\""} {
		at := strings.Index(body, field)
		if at <= last {
			t.Fatalf("original field order missing: %s", field)
		}
		last = at
	}
	if strings.Contains(body, ".aspx") || strings.Contains(body, "<card") || !strings.Contains(body, "123.456") || !strings.Contains(body, "kl-member-messages") {
		t.Fatal("compose presentation differs")
	}
}

func TestMemberMessageListOriginalTabsSearchSystemAndEmpty(t *testing.T) {
	var out bytes.Buffer
	if err := MemberMessageRender(&out, MemberMessageTestList()); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"message-nav", "message-search-form", "name=\"key\"", "message-list", "xttz.png", "data-member-message-slot=\"empty\"", "action=delall"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("original list part missing: %s", part)
		}
	}
	view := MemberMessageTestList()
	view.List.EmptyMessage = ""
	if MemberMessageValidateView(view) == nil {
		t.Fatal("unconfirmed empty query was accepted")
	}
}

func TestMemberMessageAllOriginalMailboxBranchesAndUnreadRecords(t *testing.T) {
	for _, mode := range [][2]string{{"0", "0"}, {"2", "0"}, {"0", "1"}, {"0", "2"}} {
		view := MemberMessageTestList()
		list := view.List
		list.Types, list.IsSystem = mode[0], mode[1]
		list.ClearLink.URL = MemberMessageDeletePath + "?siteid=1000&action=delall&types=" + mode[0] + "&issystem=" + mode[1]
		for i := range list.Tabs {
			list.Tabs[i].Selected = mode == [2]string{"0", "0"} && i == 0 || mode == [2]string{"2", "0"} && i == 1 || mode == [2]string{"0", "2"} && i == 2
		}
		for i := range list.Search.HiddenFields {
			if list.Search.HiddenFields[i].Name == "types" {
				list.Search.HiddenFields[i].Value = mode[0]
			}
			if list.Search.HiddenFields[i].Name == "issystem" {
				list.Search.HiddenFields[i].Value = mode[1]
			}
		}
		list.RowsState, list.EmptyMessage, list.Total = MemberMessageRecords, "", "1"
		list.Rows = []MemberMessageRow{{ID: "7", Nickname: "Actual <peer>", Title: "Actual & subject", Date: "2026-11-17", Unread: true,
			URL: MemberMessageDetailPath + "?siteid=1000&types=" + mode[0] + "&issystem=" + mode[1] + "&id=7&page=2&key=query", Avatar: MemberMessageImage{URL: MemberMessageAssetPath + "xttz.png"}}}
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "data-member-message-unread") || !strings.Contains(out.String(), "Actual &lt;peer&gt;") || !strings.Contains(out.String(), "key=query") {
			t.Fatal("mailbox branch lost original state or escaped row")
		}
	}
}

func TestMemberMessageDetailOriginalReplyAndConversationTools(t *testing.T) {
	var out bytes.Buffer
	if err := MemberMessageRender(&out, MemberMessageTestDetail()); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"message-top", "message-search-huifu", "name=\"content\" rows=\"3\"", "name=\"toid\"", "name=\"touseridlist\"", "class=\"l2\"", "action=delother", "action=save", "<strong>message</strong>"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("original conversation part missing: %s", part)
		}
	}
	if strings.Contains(out.String(), "name=\"needpw\"") {
		t.Fatal("detail invented the commented password field")
	}
}

func TestMemberMessageOriginalSendOutcomeMessagesAndFreshForms(t *testing.T) {
	for _, outcome := range []MemberMessageOutcome{MemberMessageRepeat, MemberMessageRequired, MemberMessageWaiting, MemberMessagePasswordError, MemberMessageBatchLimit, MemberMessageDailyLimit, MemberMessageLocked, MemberMessageAllDenied} {
		view := MemberMessageTestCompose()
		view.Outcome, view.Message = outcome, "Actual backend outcome message"
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Actual backend outcome message") || !strings.Contains(out.String(), "data-member-message-slot=\"compose-form\"") || strings.Contains(out.String(), "data-member-message-slot=\"receipt\"") {
			t.Fatal("send error changed into success or dead form")
		}
	}
}

func TestMemberMessageDeleteOriginalGETAndAdmittedPOST(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		c := &MemberMessageConfirmation{Method: method, ActionURL: MemberMessageDeletePath + "?siteid=1000&action=godel&id=7", Label: "\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01"}
		if method == "POST" {
			c.ActionURL = MemberMessageDeletePath
			c.HiddenFields = append(MemberMessageTestHidden("godel", true), NativeHiddenField{Name: "id", Value: "7"})
		}
		view := MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageDeleteKind, Outcome: MemberMessageConfirm, Delete: &MemberMessageDelete{Operation: "del", Confirmation: c}, ReturnLinks: MemberMessageTestReturns()}
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		if method == "GET" && strings.Contains(out.String(), "data-member-message-slot=\"delete-confirmation\">\n<form") {
			t.Fatal("original confirmation acquired invented form")
		}
		if method == "POST" && !strings.Contains(out.String(), "method=\"post\"") {
			t.Fatal("admitted POST was not rendered")
		}
	}
}

func TestMemberMessageNoEmptySuccessOrDirtyReceipt(t *testing.T) {
	view := MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageComposeKind, Outcome: MemberMessageOK, ReturnLinks: MemberMessageTestReturns()}
	if MemberMessageValidateView(view) == nil {
		t.Fatal("empty success was accepted")
	}
	view.Receipt = &MemberMessageReceipt{Operation: "send", Message: "Actual confirmed result", WriteConfirmed: true, ReadbackConfirmed: false}
	if MemberMessageValidateView(view) == nil {
		t.Fatal("write without readback was accepted")
	}
	view.Receipt.ReadbackConfirmed = true
	if err := MemberMessageValidateView(view); err != nil {
		t.Fatal(err)
	}
	view.Compose = MemberMessageTestCompose().Compose
	if MemberMessageValidateView(view) == nil {
		t.Fatal("terminal success rendered a dirty form")
	}
}

func TestMemberMessagePublicDenialStripsAllPrivateSlots(t *testing.T) {
	view := MemberMessageTestCompose()
	view.Outcome = MemberMessageDenied
	view.Message = "Denied by actual service"
	view.Compose.Form.Content = "private-dirty-content"
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private-dirty-content", "synthetic-test-only", "name=\"touseridlist\"", "data-account-link=\"myfile\"", "data-account-link=\"logout\""} {
		if strings.Contains(out.String(), private) {
			t.Fatalf("public denial leaked %s", private)
		}
	}
}

func TestMemberMessageUnsafeContentFormScopeAndFragmentsAreAtomic(t *testing.T) {
	cases := []MemberMessageView{MemberMessageTestCompose(), MemberMessageTestCompose(), MemberMessageTestDetail(), MemberMessageTestCompose()}
	cases[0].Compose.Form.HiddenFields[2].Value = "1001"
	cases[1].Compose.Form.HiddenFields = MemberMessageTestHidden("gomod", false)
	cases[2].Detail.Rows[0].ContentHTML = "<script>unsafe()</script>"
	cases[3].TopAd = &BookListFragment{Template: "<div id=\"member-message-content\">fake slot</div>"}
	for _, view := range cases {
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("invalid private page was not atomic")
		}
	}
}
