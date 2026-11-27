package frontend

import (
	"bytes"
	"io"
	"maps"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func memberEditorFixture(kind MemberProfileEditorKind) MemberProfileEditorView {
	page := PageContext{SiteID: "1000", ClassID: "0", SID: "QA-EDITOR-SID", SiteName: "QA native site", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000&sid=QA-EDITOR-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=QA-EDITOR-SID", RegistrationPendingReason: "QA module pending"}}
	view := MemberProfileEditorView{PageContext: page, Kind: kind, Outcome: MemberEditorForm, Variant: MemberProfileViewHTML, Identity: &MemberProfileIdentity{UserID: "102", Username: "QA username", Nickname: "QA nickname"}, Directory: BookListLink{Key: "directory", Label: "QA return", URL: MemberProfileDirectoryPath + "?siteid=1000"}, Form: &MemberProfileEditorForm{ActionURL: memberEditorPaths[kind], HiddenFields: []NativeHiddenField{{"action", "gomod"}, {"siteid", "1000"}, {"classid", "0"}, {"sid", "QA-EDITOR-SID"}, {"csrf", "QA actual csrf"}}}}
	switch kind {
	case MemberEditorPassword:
		view.Form.Password = &MemberProfilePasswordEditor{}
	case MemberEditorNickname:
		back := MemberProfileDirectoryPath + "?siteid=1000"
		view.Form.Nickname = &MemberProfileNicknameEditor{Nickname: "QA actual nickname", MaxCharacters: 12, BackURL: back}
		view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{"backurl", back})
		view.SourceReturn = &BookListLink{Key: "source", Label: "QA source", URL: back}
	case MemberEditorAvatar:
		view.Form.Avatar = &MemberProfileAvatarEditor{CurrentAvatar: BookViewContent{HTML: `<img src="/images/current.gif" alt="QA current">`}, SystemIndex: 2, SystemImageURL: "/bbs/head/2.gif", HTTPPrefix: "https://qa.example.test/", Male: BookListLink{Key: "male", Label: "QA male", URL: "/bbs/modifyhead.html?siteid=1000&sysimg=1"}, Female: BookListLink{Key: "female", Label: "QA female", URL: "/bbs/modifyhead.html?siteid=1000&sysimg=63"}, Previous: &BookListLink{Key: "previous", Label: "QA previous", URL: "/bbs/modifyhead.html?siteid=1000&sysimg=1"}, Next: &BookListLink{Key: "next", Label: "QA next", URL: "/bbs/modifyhead.html?siteid=1000&sysimg=3"}}
		view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{"sysimg", "2"})
	case MemberEditorSignature:
		view.Form.Signature = &MemberProfileSignatureEditor{Remark: "QA actual signature", MaxCharacters: 200}
	case MemberEditorCard:
		view.Form.Card = &MemberProfileCardValues{Company: "QA company", Hidden: "1"}
	case MemberEditorFriends:
		view.Form.Friends = &MemberProfileFriendsValues{Purpose: "QA selected", Year: "1990", Month: "3", Day: "8", Other: "[b]QA UBB source[/b]"}
	case MemberEditorDevice:
		view.Identity = nil
		view.Form = nil
		view.Directory = BookListLink{}
		back := MemberProfileDirectoryPath + "?siteid=1000"
		link := func(key, path string, values url.Values) BookListLink {
			values.Set("siteid", "1000")
			values.Set("classid", "0")
			values.Set("backurl", back)
			return BookListLink{Key: key, Label: "QA " + key, URL: path + "?" + values.Encode()}
		}
		view.Device = &MemberProfileDeviceData{Current: "QA actual model", Type: "0", Search: MemberProfileDeviceSearch{ActionURL: memberEditorPaths[kind], Key: "N73", BackURL: back, PagerVersion: "3", PagerPageSize: 10, PagerCurrentPage: 1, HiddenFields: []NativeHiddenField{{"action", "class"}, {"siteid", "1000"}, {"classid", "0"}, {"totype", "0"}, {"backurl", back}, {"sid", "QA-EDITOR-SID"}}, PagerFields: []NativeHiddenField{{"action", "class"}, {"totype", "0"}, {"siteid", "1000"}, {"classid", "0"}, {"key", "N73"}, {"backurl", back}, {"getTotal", "12"}, {"tonamecn", ""}, {"tonameen", ""}, {"towidthpx", ""}, {"toheightpx", ""}, {"toosystem", ""}}}, Unset: link("unset", "/wapstyle/mobileua_view.html", url.Values{"action": {"OK"}, "id": {"0"}}), Add: link("add", "/wapstyle/mobileua_add.html", url.Values{}), Return: BookListLink{Key: "source", Label: "QA source", URL: back}, Home: BookListLink{Key: "home", Label: "QA home", URL: "/wapindex.html?siteid=1000"}, TopPager: &BookViewContent{}, BottomPager: &BookViewContent{}, Rows: []MemberProfileDeviceRow{{Index: 1, Link: link("model-42", "/wapstyle/mobileua_view.html", url.Values{"id": {"42"}, "key": {"N73"}})}, {Index: 2, Link: link("model-43", "/wapstyle/mobileua_view.html", url.Values{"id": {"43"}, "key": {"N73"}})}}}
		pagerQuery := url.Values{"action": {"class"}, "backurl": {back}, "classid": {"0"}, "getTotal": {"12"}, "key": {"N73"}, "siteid": {"1000"}, "tonamecn": {""}, "tonameen": {""}, "towidthpx": {""}, "toheightpx": {""}, "toosystem": {""}, "totype": {"0"}}
		pagerURL := "/wapstyle/mobileua.html?" + pagerQuery.Encode()
		encodedPagerURL := strings.ReplaceAll(pagerURL, "&", "&amp;")
		view.Device.TopPager.HTML = `<div class="btBox"><div class="bt2"><a href="` + encodedPagerURL + `&amp;page=2">下一页</a> <a href="` + encodedPagerURL + `&amp;page=0">上一页</a> </div></div>`
		view.Device.BottomPager.HTML = `<div class="pgs cl"><div class="pg"><strong>1</strong><a href="` + encodedPagerURL + `&amp;page=2" >2</a><label><input type="text" name="custompage" class="px" size="2" title="输入页码，按回车快速跳转" value="2" onkeydown="if(event.keyCode==13) {window.location='` + encodedPagerURL + `&amp;page=' + this.value;; doane(event);}"><span title="共 2 页"> / 2 页</span></label> <a href="` + encodedPagerURL + `&amp;page=2" class="nxt">下一页</a></div></div>`
		view.Device.Rows[0].Link.Label = "QA model N73(240\u00d7320)"
		view.Device.Rows[1].Link.Label = "QA model N95(240\u00d7320)"
		for _, kind := range []string{"4", "3", "1", "2", "0"} {
			view.Device.Tabs = append(view.Device.Tabs, MemberProfileDeviceTab{Type: kind, Link: link("type-"+kind, memberEditorPaths[MemberEditorDevice], url.Values{"totype": {kind}})})
		}
	}
	return view
}

func memberEditorRender(t *testing.T, view MemberProfileEditorView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderMemberProfileEditor(&out, view); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
func memberEditorAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}
func memberEditorWalk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		memberEditorWalk(child, visit)
	}
}
func memberEditorControls(t *testing.T, body string) []*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var result []*html.Node
	memberEditorWalk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "input" || n.Data == "select" || n.Data == "textarea") && memberEditorAttr(n, "name") != "" {
			result = append(result, n)
		}
	})
	return result
}
func memberEditorControl(t *testing.T, body, name string) *html.Node {
	t.Helper()
	for _, n := range memberEditorControls(t, body) {
		if memberEditorAttr(n, "name") == name {
			return n
		}
	}
	t.Fatal("missing original field", name)
	return nil
}

func TestMemberProfileEditorsAllOriginalFormsAndNoRedesign(t *testing.T) {
	for _, kind := range memberEditorOrder {
		t.Run(string(kind), func(t *testing.T) {
			body := memberEditorRender(t, memberEditorFixture(kind))
			for _, removed := range []string{"kl-native-card", "<h1", "<dl", "<table", ".aspx", "ZgotmplZ"} {
				if strings.Contains(body, removed) {
					t.Fatal("redesigned, legacy or inert page", removed)
				}
			}
			for _, control := range memberEditorControls(t, body) {
				for _, attr := range control.Attr {
					if attr.Key == "disabled" {
						t.Fatal("disabled original editor control")
					}
				}
			}
			if !strings.Contains(body, `<div class="subtitle">`) || !strings.Contains(body, `<div class="btBox">`) {
				t.Fatal("original layout omitted")
			}
		})
	}
}
func TestMemberProfileEditorPasswordOriginalControlsNeverReflectSecrets(t *testing.T) {
	body := memberEditorRender(t, memberEditorFixture(MemberEditorPassword))
	names := []string{"txtoldPW", "txtnewPW", "txtrePW"}
	for _, name := range names {
		n := memberEditorControl(t, body, name)
		if memberEditorAttr(n, "type") != "password" || memberEditorAttr(n, "maxlength") != "50" {
			t.Fatal("wrong original password control")
		}
		for _, attr := range n.Attr {
			if attr.Key == "value" {
				t.Fatal("password value attribute is forbidden")
			}
		}
	}
	if !strings.Contains(body, "\u786e\u8ba4\u65b0\u5bc6\u7801") || !strings.Contains(body, "&#27880;&#24847;") {
		t.Fatal("original password label/bookmark notice omitted")
	}
}
func TestMemberProfileEditorOriginalHiddenPlacementAndOrder(t *testing.T) {
	for _, kind := range memberEditorOrder[:6] {
		body := memberEditorRender(t, memberEditorFixture(kind))
		controls := memberEditorControls(t, body)
		var hidden []string
		for _, n := range controls {
			if memberEditorAttr(n, "type") == "hidden" {
				hidden = append(hidden, memberEditorAttr(n, "name"))
			}
		}
		want := []string{"action", "siteid", "classid", "sid", "csrf"}
		if kind == MemberEditorNickname {
			want = []string{"action", "siteid", "classid", "sid", "backurl", "csrf"}
		}
		if kind == MemberEditorAvatar {
			want = []string{"action", "siteid", "classid", "sysimg", "sid", "csrf"}
		}
		if !reflect.DeepEqual(hidden, want) {
			t.Fatal(kind, hidden, want)
		}
		firstHidden := strings.Index(body, `name="action"`)
		firstField := strings.Index(body, `data-member-editor-field=`)
		if kind == MemberEditorAvatar {
			firstField = strings.Index(body, `name="toheadimg"`)
		}
		if (firstHidden < firstField) != (kind == MemberEditorPassword || kind == MemberEditorNickname) {
			t.Fatal("original hidden location changed", kind)
		}
	}
}
func TestMemberProfileEditorNicknameAndSignatureActualLimitsAndText(t *testing.T) {
	nick := memberEditorRender(t, memberEditorFixture(MemberEditorNickname))
	signature := memberEditorRender(t, memberEditorFixture(MemberEditorSignature))
	if !strings.Contains(nick, "(1-12\u5b57\u5185)") || !strings.Contains(signature, "(0-200\u5b57\u5185)") || !strings.Contains(signature, "\u4fee\u6539\u6211\u7684\u8d44\u6599") {
		t.Fatal("configured original prompts replaced")
	}
	if memberEditorAttr(memberEditorControl(t, signature, "remark"), "maxlength") != "" || memberEditorAttr(memberEditorControl(t, nick, "tonickname"), "maxlength") != "50" {
		t.Fatal("original maximum changed")
	}
	if strings.Count(nick, `data-member-editor-link="source"`) != (1) {
		t.Fatal("HTML source return misplaced")
	}
}
func TestMemberProfileEditorAvatarOriginalSelectorPriorityAndEmptyB(t *testing.T) {
	view := memberEditorFixture(MemberEditorAvatar)
	body := memberEditorRender(t, view)
	if memberEditorAttr(memberEditorControl(t, body, "toheadimg"), "value") != "" || strings.Contains(body, `type="file"`) || !strings.Contains(body, "B(7") {
		t.Fatal("invented upload or reflected B value")
	}
	view.Form.Avatar.SystemIndex = 63
	view.Form.Avatar.SystemImageURL = "/bbs/head/63.gif"
	view.Form.Avatar.Next = nil
	view.Form.Avatar.Previous.URL = "/bbs/modifyhead.html?siteid=1000&sysimg=62"
	for i := range view.Form.HiddenFields {
		if view.Form.HiddenFields[i].Name == "sysimg" {
			view.Form.HiddenFields[i].Value = "63"
		}
	}
	body = memberEditorRender(t, view)
	if strings.Contains(body, `data-member-editor-link="next"`) {
		t.Fatal("63 must not have next")
	}
}
func TestMemberProfileEditorCardOriginal14FieldsAndVisibilityCurrentFirst(t *testing.T) {
	view := memberEditorFixture(MemberEditorCard)
	body := memberEditorRender(t, view)
	names := []string{"ltd", "realname", "zhiye", "mobile", "tel", "email", "website", "address", "post", "sale", "nameid", "bank", "cardnum", "ishidden"}
	previous := -1
	for _, name := range names {
		index := strings.Index(body, `data-member-editor-field="`+name+`"`)
		if index <= previous {
			t.Fatal("missing/reordered card field", name)
		}
		previous = index
	}
	if memberEditorAttr(memberEditorControl(t, body, "ltd"), "maxlength") != "150" {
		t.Fatal("HTML company original maxlength150")
	}
	selectNode := memberEditorControl(t, body, "ishidden")
	for n := selectNode.FirstChild; n != nil; n = n.NextSibling {
		if n.Data == "option" {
			if memberEditorAttr(n, "value") != "1" {
				t.Fatal("current visibility must be first")
			}
			break
		}
	}
	view.Variant = MemberProfileViewText
	view.TextTail = &MemberProfileViewTextTail{}
	body = memberEditorRender(t, view)
	if memberEditorAttr(memberEditorControl(t, body, "ltd"), "maxlength") != "100" || memberEditorAttr(memberEditorControl(t, body, "sale"), "maxlength") != "" {
		t.Fatal("TEXT original field maxima not preserved")
	}
}
func TestMemberProfileEditorFriendsAll33OriginalFieldsAndOptionLists(t *testing.T) {
	body := memberEditorRender(t, memberEditorFixture(MemberEditorFriends))
	names := []string{"purpost", "name", "sex", "age", "cm", "kg", "city", "Y", "M", "D", "nation", "star", "blood", "education", "profession", "monthpay", "religion", "love", "nature", "looks", "marriage", "qq", "email", "speciality", "condition", "aphorism", "loveclothes", "lovestar", "loveanimal", "lovefood", "lovecolor", "lovemusic", "other"}
	previous := -1
	for _, name := range names {
		index := strings.Index(body, `data-member-editor-field="`+name+`"`)
		if index <= previous {
			t.Fatal("missing/reordered friends field", name)
		}
		previous = index
	}
	if len(names) != 33 {
		t.Fatal("fixture field count drift")
	}
	for name, count := range map[string]int{"Y": 52, "M": 13, "D": 32, "purpost": 14, "profession": 22} {
		n := memberEditorControl(t, body, name)
		actual := 0
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Data == "option" {
				actual++
			}
		}
		if actual != count {
			t.Fatal(name, actual, count)
		}
	}
	other := memberEditorControl(t, body, "other")
	if other.Data != "textarea" || memberEditorAttr(other, "rows") != "5" || memberEditorAttr(other, "style") != "width:100%" {
		t.Fatal("UBB textarea must retain original5 rows/full width")
	}
	if !strings.Contains(body, "value=\"\u66f4\u65b0\u4fdd\u5b58\"") {
		t.Fatal("original save submit missing")
	}
}
func TestMemberProfileEditorFriendsTextOnlyWAP2Capability(t *testing.T) {
	view := memberEditorFixture(MemberEditorFriends)
	view.Variant = MemberProfileViewText
	view.Form = nil
	view.WAP2Editor = &BookListLink{Key: "wap2-editor", Label: "QA WAP2", URL: "/bbs/modifyuserfriends.html?siteid=1000&ver=2"}
	view.TextTail = &MemberProfileViewTextTail{}
	body := memberEditorRender(t, view)
	if strings.Contains(body, `name="purpost"`) || !strings.Contains(body, "\u8fdb\u5165WAP2.0\u754c\u9762\u8bbe\u7f6e") {
		t.Fatal("invented TEXT editor or omitted actual WAP2 entry")
	}
}
func TestMemberProfileEditorFeedbackRetainsOriginalOddWording(t *testing.T) {
	for _, code := range []string{"NULL", "OLDERR", "TWOERR"} {
		view := memberEditorFixture(MemberEditorPassword)
		view.Outcome = MemberEditorInvalid
		view.Feedback.Code = code
		body := memberEditorRender(t, view)
		want, _ := memberEditorFeedback(view.Kind, view.Outcome, view.Feedback)
		if !strings.Contains(body, want) {
			t.Fatal("original feedback changed", code)
		}
	}
	view := memberEditorFixture(MemberEditorNickname)
	view.Outcome = MemberEditorInvalid
	view.Feedback.Code = "HASEXIST"
	memberEditorRender(t, view)
}
func TestMemberProfileEditorSuccessRequiresActualOwnerAndPasswordReceipt(t *testing.T) {
	for _, kind := range memberEditorOrder[:6] {
		view := memberEditorFixture(kind)
		view.Outcome = MemberEditorUpdated
		if err := ValidateMemberProfileEditorView(view); err == nil {
			t.Fatal("fake success accepted", kind)
		}
		view.Receipt = &MemberProfileEditorReceipt{Kind: kind, UserID: "102", Committed: true, ReadBackVerified: true, PasswordSessionsInvalidated: kind == MemberEditorPassword}
		memberEditorRender(t, view)
		view.Receipt.UserID = "103"
		if err := ValidateMemberProfileEditorView(view); err == nil {
			t.Fatal("different owner receipt accepted")
		}
	}
}
func TestMemberProfileEditorRejectsMixedPayloadAndInvalidContext(t *testing.T) {
	tests := []func(*MemberProfileEditorView){func(v *MemberProfileEditorView) { v.Form.Card = &MemberProfileCardValues{} }, func(v *MemberProfileEditorView) { v.Form.ActionURL = "/bbs/modifypw.aspx" }, func(v *MemberProfileEditorView) { v.Form.HiddenFields[3].Value = "other-member" }, func(v *MemberProfileEditorView) {
		v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"csrf", "duplicate"})
	}, func(v *MemberProfileEditorView) { v.Form.HiddenFields[4].Value = "" }, func(v *MemberProfileEditorView) { v.Identity.UserID = "00102" }}
	for i, change := range tests {
		view := memberEditorFixture(MemberEditorPassword)
		change(&view)
		if err := ValidateMemberProfileEditorView(view); err == nil {
			t.Fatal("invalid projection accepted", i)
		}
	}
}
func TestMemberProfileEditorEscapesApprovedPlainValuesAndErrors(t *testing.T) {
	view := memberEditorFixture(MemberEditorSignature)
	view.Form.Signature.Remark = `"><script>bad()</script>`
	view.Outcome = MemberEditorInvalid
	view.Feedback.ErrorText = `<img src=x onerror=bad()>`
	body := memberEditorRender(t, view)
	if strings.Contains(body, "<script>bad()") || strings.Contains(body, "<img src=x") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("plain projection was executable")
	}
}
func TestMemberProfileDeviceRejectsGenericPagerAndUnsafeMarkup(t *testing.T) {
	view := memberEditorFixture(MemberEditorDevice)
	back := view.Device.Search.BackURL
	query := url.Values{
		"action": {"class"}, "backurl": {back}, "classid": {"0"}, "getTotal": {"12"},
		"key": {"N73"}, "siteid": {"1000"}, "tonamecn": {""}, "tonameen": {""}, "towidthpx": {""},
		"toheightpx": {""}, "toosystem": {""}, "totype": {"0"},
	}
	view.Device.Search.PagerFields = nil
	for key, values := range query {
		view.Device.Search.PagerFields = append(view.Device.Search.PagerFields, NativeHiddenField{Name: key, Value: values[0]})
	}
	encoded := strings.ReplaceAll(query.Encode(), "&", "&amp;")
	href := `<a href="/wapstyle/mobileua.html?` + encoded + `&amp;page=2">下一页</a> `
	form := `<form name="go" method="get" action="/wapstyle/mobileua.html"><input type="text" name="page" value="1" size="3"/>`
	for key, values := range query {
		for _, value := range values {
			form += `<input type="hidden" name="` + key + `" value="` + url.QueryEscape(value) + `" />`
		}
	}
	form += `<input type="submit" name="go" value="翻页"/></form>`
	content := &BookViewContent{HTML: `<div class="showpage">` + href + `</div><div class="showpage">第 1/2 页,共 12 条<br/>` + form + `</div>`}
	if _, err := memberEditorDevicePager(view, content, "bottom"); err == nil {
		t.Fatal("generic pager was accepted in place of the reference layout")
	}
	for _, invalid := range []string{
		strings.Replace(content.HTML, "/wapstyle/mobileua.html?", "https://outside.invalid/?", 1),
		strings.Replace(content.HTML, "&amp;key=N73", "", 1),
		strings.Replace(content.HTML, "<form name=", "<script>bad()</script><form name=", 1),
		strings.Replace(content.HTML, `name="tonamecn" value=""`, `name="tonamecn" onerror="bad()"`, 1),
	} {
		if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: invalid}, "bottom"); err == nil {
			t.Fatal("unsafe or context-losing pager source accepted", invalid)
		}
	}
	empty := view
	empty.Device = new(MemberProfileDeviceData)
	*empty.Device = *view.Device
	empty.Device.Search.PagerFields = append([]NativeHiddenField(nil), view.Device.Search.PagerFields...)
	empty.Device.Search.PagerVersion = "3"
	empty.Device.Search.PagerPageSize = 3
	empty.Device.Search.PagerCurrentPage = 0
	emptyQuery := maps.Clone(query)
	emptyQuery.Set("getTotal", "0")
	for i := range empty.Device.Search.PagerFields {
		if empty.Device.Search.PagerFields[i].Name == "getTotal" {
			empty.Device.Search.PagerFields[i].Value = "0"
		}
	}
	emptyURL := "/wapstyle/mobileua.html?" + emptyQuery.Encode()
	emptyEncodedURL := strings.ReplaceAll(emptyURL, "&", "&amp;")
	var emptyPager strings.Builder
	emptyPager.WriteString(`<div class="pgs cl"><div class="pg">`)
	for page := int64(-7); page < 0; page++ {
		value := strconv.FormatInt(page, 10)
		emptyPager.WriteString(`<a href="` + emptyEncodedURL + `&amp;page=` + value + `" >` + value + `</a>`)
	}
	emptyPager.WriteString(`<strong>0</strong><label><input type="text" name="custompage" class="px" size="2" title="输入页码，按回车快速跳转" value="1" onkeydown="if(event.keyCode==13) {window.location='` + emptyEncodedURL + `&amp;page=' + this.value;; doane(event);}"><span title="共 0 页"> / 0 页</span></label> <a href="` + emptyEncodedURL + `&amp;page=1" class="nxt">下一页</a></div></div>`)
	if _, err := memberEditorDevicePager(empty, &BookViewContent{HTML: emptyPager.String()}, "bottom"); err != nil {
		t.Fatal("reference WEB empty-list page window rejected", err)
	}
	empty.Device.Search.PagerVersion = "2"
	for _, placement := range []string{"top", "bottom"} {
		if _, err := memberEditorDevicePager(empty, &BookViewContent{}, placement); err != nil {
			t.Fatal("reference WAP2 empty pager rejected", placement, err)
		}
	}
}

func TestMemberProfileDeviceReferencePagersPreserveNativeContext(t *testing.T) {
	view := memberEditorFixture(MemberEditorDevice)
	back := view.Device.Search.BackURL
	query := url.Values{
		"action": {"class"}, "backurl": {back}, "classid": {"0"}, "getTotal": {"12"},
		"key": {"N73"}, "siteid": {"1000"}, "tonamecn": {""}, "tonameen": {""}, "towidthpx": {""},
		"toheightpx": {""}, "toosystem": {""}, "totype": {"0"},
	}
	view.Device.Search.PagerFields = nil
	for key, values := range query {
		view.Device.Search.PagerFields = append(view.Device.Search.PagerFields, NativeHiddenField{Name: key, Value: values[0]})
	}
	view.Device.Search.PagerVersion = "3"
	view.Device.Search.PagerPageSize = 3
	view.Device.Search.PagerCurrentPage = 2
	base := "/wapstyle/mobileua.html?" + query.Encode()
	encodedBase := strings.ReplaceAll(base, "&", "&amp;")
	pageLink := func(page, class string) string {
		classAttr := ""
		if class != "" {
			classAttr = ` class="` + class + `"`
		}
		return `<a href="` + encodedBase + `&amp;page=` + page + `"` + classAttr + `>`
	}
	desktop := `<div class="pgs cl"><div class="pg">` + pageLink("1", "prev") + `&nbsp;&nbsp;</a><a href="` + encodedBase + `&amp;page=1" >1</a><strong>2</strong><a href="` + encodedBase + `&amp;page=3" >3</a><a href="` + encodedBase + `&amp;page=4" >4</a><label><input type="text" name="custompage" class="px" size="2" title="输入页码，按回车快速跳转" value="3" onkeydown="if(event.keyCode==13) {window.location='` + encodedBase + `&amp;page=' + this.value;; doane(event);}"><span title="共 4 页"> / 4 页</span></label> <a href="` + encodedBase + `&amp;page=3" class="nxt">下一页</a></div></div>`
	if rendered, err := memberEditorDevicePager(view, &BookViewContent{HTML: desktop}, "bottom"); err != nil || !strings.Contains(string(rendered), "encodeURIComponent(this.value)") || strings.Contains(string(rendered), "doane(event)") {
		t.Fatal("reference WEB pager did not preserve a safe native Enter jump", err, string(rendered))
	}
	view.Device.Search.PagerVersion = "2"
	wapTop := `<div class="btBox"><div class="bt2">` + pageLink("3", "") + `下一页</a> ` + pageLink("1", "") + `上一页</a> </div></div>`
	if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: wapTop}, "top"); err != nil {
		t.Fatal("reference WAP2 top pager rejected", err)
	}
	wapBottom := `<div class="btBox"><div class="bt2">` + pageLink("3", "") + `下一页</a> ` + pageLink("1", "") + `上一页</a> </div></div><div class="showpage">第 2/4 页，共 12 条 <form name="go" method="get" action="/wapstyle/mobileua.html"><input type="text" name="page" value="2" style="width:30px" data-role="none"/>`
	for key, values := range query {
		for _, value := range values {
			wapBottom += `<input type="hidden" name="` + key + `" value="` + url.QueryEscape(value) + `" />`
		}
	}
	wapBottom += `<input type="submit" name="go" class="urlbtn" value="翻页" data-role="none"/></form></div>`
	if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: wapBottom}, "bottom"); err != nil {
		t.Fatal("reference WAP2 bottom pager rejected", err)
	}
	view.Device.Search.PagerPageSize = 12
	view.Device.Search.PagerCurrentPage = 1
	singleWAP2Bottom := strings.ReplaceAll(wapBottom, `&amp;page=3`, `&amp;page=2`)
	singleWAP2Bottom = strings.Replace(singleWAP2Bottom, `&amp;page=1"`, `&amp;page=0"`, 1)
	singleWAP2Bottom = strings.Replace(singleWAP2Bottom, `2/4`, `1/1`, 1)
	singleWAP2Bottom = strings.Replace(singleWAP2Bottom, `name="page" value="2"`, `name="page" value="1"`, 1)
	if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: singleWAP2Bottom}, "bottom"); err != nil {
		t.Fatal("reference single-page WAP2 bottom form rejected", err)
	}
	if _, err := memberEditorDevicePager(view, &BookViewContent{}, "top"); err != nil {
		t.Fatal("reference single-page top pager should be empty", err)
	}
	view.Device.Search.PagerVersion = "5"
	view.Device.Search.PagerPageSize = 3
	view.Device.Search.PagerCurrentPage = 2
	if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: desktop}, "bottom"); err != nil {
		t.Fatal("reference non-WAP WEB version rejected desktop pager layout", err)
	}
	view.Device.Search.PagerVersion = "2"
	view.Device.Search.PagerPageSize = 3
	view.Device.Search.PagerCurrentPage = 2
	formParts := strings.SplitN(wapBottom, ` <form name="go"`, 2)
	missingWAP2Form := formParts[0] + `</div>`
	formStart := strings.Index(wapBottom, `<form name="go"`)
	formEnd := strings.Index(wapBottom[formStart:], `</form>`) + formStart + len(`</form>`)
	formMarkup := wapBottom[formStart:formEnd]
	withoutWAP2Form := strings.Replace(wapBottom, formMarkup, "", 1)
	misplacedWAP2Form := strings.Replace(withoutWAP2Form, `</div></div>`, formMarkup+`</div></div>`, 1)
	for _, invalid := range []string{
		strings.ReplaceAll(desktop, "tonameen=", "tonameen=attacker"),
		strings.Replace(desktop, "class=\"px\"", "class=\"px\" onclick=\"bad()\"", 1),
		strings.Replace(desktop, `onkeydown="if(event.keyCode==13)`, `onkeydown="bad();if(event.keyCode==13)`, 1),
		strings.Replace(desktop, `name="custompage"`, `name="page"`, 1),
		strings.Replace(desktop, `&amp;page=4"`, `&amp;page=2147483647"`, 1),
		strings.Replace(desktop, `value="3" onkeydown`, `value="4" onkeydown`, 1),
		strings.Replace(desktop, `class="pgs cl"`, `class="pgs"`, 1),
		strings.Replace(wapBottom, `data-role="none"`, `data-role="none" autofocus`, 1),
		strings.Replace(wapBottom, `name="page" value="2"`, `name="page" value="3"`, 1),
		missingWAP2Form,
		misplacedWAP2Form,
	} {
		placement := "bottom"
		if strings.Contains(invalid, `class="pgs cl"`) {
			view.Device.Search.PagerVersion = "3"
		} else {
			view.Device.Search.PagerVersion = "2"
			if strings.Contains(invalid, `class="btBox"`) && !strings.Contains(invalid, `class="showpage"`) {
				placement = "top"
			}
		}
		if _, err := memberEditorDevicePager(view, &BookViewContent{HTML: invalid}, placement); err == nil {
			t.Fatal("unsafe or context-changing reference pager accepted", invalid)
		}
	}
}

func TestMemberProfileDevicePagerKeepsEmptyRequestKeyAfterAutoFill(t *testing.T) {
	view := memberEditorFixture(MemberEditorDevice)
	view.Device.Search.Key = "Nokia N73"
	for i := range view.Device.Search.PagerFields {
		if view.Device.Search.PagerFields[i].Name == "key" {
			view.Device.Search.PagerFields[i].Value = ""
		}
	}
	for _, source := range []*BookViewContent{view.Device.TopPager, view.Device.BottomPager} {
		if source == nil {
			t.Fatal("reference pager is missing")
		}
		source = &BookViewContent{HTML: strings.ReplaceAll(source.HTML, "key=N73", "key=")}
		placement := "top"
		if strings.Contains(source.HTML, `class="pgs cl"`) {
			placement = "bottom"
		}
		if _, err := memberEditorDevicePager(view, source, placement); err != nil {
			t.Fatal("pager raw empty key was confused with displayed auto-fill", placement, err)
		}
	}
}

func TestMemberProfileEditorDeviceOriginalSearchTabsAndAlternatingRows(t *testing.T) {
	body := memberEditorRender(t, memberEditorFixture(MemberEditorDevice))
	if memberEditorAttr(memberEditorControl(t, body, "key"), "size") != "15" || memberEditorAttr(memberEditorControl(t, body, "totype"), "value") != "0" || !strings.Contains(body, `class="btSelect"`) || !strings.Contains(body, `class="line1"`) || !strings.Contains(body, `class="line2"`) {
		t.Fatal("device original form/tabs/rows changed")
	}
	previous := -1
	for _, kind := range []string{"4", "3", "1", "2", "0"} {
		index := strings.Index(body, `data-member-editor-link="type-`+kind+`"`)
		if index <= previous {
			t.Fatal("device tab order changed")
		}
		previous = index
	}
	view := memberEditorFixture(MemberEditorDevice)
	view.Variant = MemberProfileViewText
	view.TextTail = &MemberProfileViewTextTail{}
	body = memberEditorRender(t, view)
	if memberEditorAttr(memberEditorControl(t, body, "key"), "size") != "8" {
		t.Fatal("TEXT original search size8 changed")
	}
}
func TestMemberProfileEditorDeviceGroupingAndEmptyRecords(t *testing.T) {
	for _, kind := range []string{"1", "2", "3"} {
		view := memberEditorFixture(MemberEditorDevice)
		view.Device.Type = kind
		view.Device.TopPager = nil
		view.Device.BottomPager = nil
		view.Device.Rows = nil
		view.Device.NoRecords = true
		body := memberEditorRender(t, view)
		if !strings.Contains(body, "&#26597;&#26080;&#35760;&#24405;") {
			t.Fatal("original no record omitted")
		}
	}
	view := memberEditorFixture(MemberEditorDevice)
	view.Device.Tabs = view.Device.Tabs[:4]
	if err := ValidateMemberProfileEditorView(view); err == nil {
		t.Fatal("missing original device tab accepted")
	}
	for _, operation := range []string{"unset", "add"} {
		view = memberEditorFixture(MemberEditorDevice)
		if operation == "unset" {
			view.Device.Unset.URL = ""
		} else {
			view.Device.Add.URL = ""
		}
		if err := ValidateMemberProfileEditorView(view); err == nil {
			t.Fatal("missing routed device operation accepted", operation)
		}
	}
	view = memberEditorFixture(MemberEditorDevice)
	view.Device.Unset.URL = strings.Replace(view.Device.Unset.URL, "id=0", "id=42", 1)
	if err := ValidateMemberProfileEditorView(view); err == nil {
		t.Fatal("wrong unset operation accepted")
	}
}
func TestMemberProfileEditorDeviceFastOriginalBrandsAndModelWrapping(t *testing.T) {
	view := memberEditorFixture(MemberEditorDevice)
	v := view.Device
	v.Type = "4"
	v.Rows = nil
	v.TopPager = nil
	v.BottomPager = nil
	back := v.Search.BackURL
	link := func(key, path, label string, q url.Values) BookListLink {
		q.Set("siteid", "1000")
		q.Set("classid", "0")
		q.Set("backurl", back)
		return BookListLink{Key: key, Label: label, URL: path + "?" + q.Encode()}
	}
	for i, brand := range []string{"\u8bfa\u57fa\u4e9a", "\u7d22\u7231", "\u6469\u6258\u7f57\u62c9", "\u591a\u666e\u8fbe", "\u4e09\u661f"} {
		group := MemberProfileDeviceFastGroup{Brand: link("brand-"+strconv.Itoa(i), memberEditorPaths[MemberEditorDevice], brand, url.Values{"totype": {"0"}})}
		for j := 0; j < 5; j++ {
			group.Models = append(group.Models, link("model-"+strconv.Itoa(i)+"-"+strconv.Itoa(j), "/wapstyle/mobileua_view.html", "QA model", url.Values{"id": {strconv.Itoa(100 + i*10 + j)}}))
		}
		v.FastGroups = append(v.FastGroups, group)
	}
	for i, row := range [][]string{{"OPPO", "HTC", "\u897f\u95e8\u5b50", "\u91d1\u7acb"}, {"\u5929\u8bed", "\u590f\u65b0", "\u590f\u666e", "\u8054\u60f3"}} {
		var links []BookListLink
		for j, brand := range row {
			links = append(links, link("other-"+strconv.Itoa(i)+"-"+strconv.Itoa(j), memberEditorPaths[MemberEditorDevice], brand, url.Values{"totype": {"0"}}))
		}
		v.OtherBrands = append(v.OtherBrands, links)
	}
	more := link("more-brands", memberEditorPaths[MemberEditorDevice], "QA more", url.Values{"totype": {"1"}})
	v.MoreBrands = &more
	body := memberEditorRender(t, view)
	if strings.Count(body, `>QA model</a>`) != 25 || !strings.Contains(body, "&#26356;&#22810;&#21697;&#29260;") {
		t.Fatal("fast group content omitted")
	}
	v.FastGroups = v.FastGroups[:4]
	if err := ValidateMemberProfileEditorView(view); err == nil {
		t.Fatal("partial quick mode accepted")
	}
}
func TestMemberProfileEditorSourceSIDAndCrossSiteLinksRejected(t *testing.T) {
	for _, bad := range []string{MemberProfileDirectoryPath + "?siteid=1001", MemberProfileDirectoryPath + "?siteid=1000&sid=OTHER", MemberProfileDirectoryPath + "?siteid=1000&SID=QA-EDITOR-SID", MemberProfileDirectoryPath + "?siteid=1000&siteid=1000"} {
		view := memberEditorFixture(MemberEditorNickname)
		view.Form.Nickname.BackURL = bad
		view.SourceReturn.URL = bad
		for i := range view.Form.HiddenFields {
			if view.Form.HiddenFields[i].Name == "backurl" {
				view.Form.HiddenFields[i].Value = bad
			}
		}
		if err := ValidateMemberProfileEditorView(view); err == nil {
			t.Fatal("unconfirmed source context accepted", bad)
		}
	}
}
func TestMemberProfileEditorValidationDoesNotMutateCaller(t *testing.T) {
	view := memberEditorFixture(MemberEditorDevice)
	copy := append([]MemberProfileDeviceTab(nil), view.Device.Tabs...)
	if err := RenderMemberProfileEditor(io.Discard, view); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(copy, view.Device.Tabs) {
		t.Fatal("renderer modified service tab data")
	}
}
