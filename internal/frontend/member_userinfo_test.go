package frontend

import (
	"bytes"
	"io"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func memberUserInfoFixture() MemberUserInfoView {
	page := PageContext{SiteID: "1000", ClassID: "7", SID: "QA-USERINFO-SID", SiteName: "QA native site", Lang: "0", Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000&sid=QA-USERINFO-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=QA-USERINFO-SID", RegistrationPendingReason: "QA module pending"}}
	link := func(key, path string, q url.Values) BookListLink {
		q.Set("siteid", "1000")
		return BookListLink{Key: key, Label: "QA " + key, URL: path + "?" + q.Encode()}
	}
	target := url.Values{"touserid": {"102"}, "classid": {"0"}}
	view := MemberUserInfoView{PageContext: page, Outcome: MemberUserInfoReady, Admission: &MemberUserInfoAdmission{ViewerUserID: "101", TargetUserID: "102", PageFlowCompleted: true}, Home: link("home", "/wapindex.html", url.Values{})}
	v := &MemberUserInfoData{UserID: "102", Nickname: "QA actual nickname", Pronoun: "\u4ed6", Fans: "19", Popularity: "37", BackgroundURL: MemberUserInfoAssetPath + "bg.jpg", StatusImageURL: MemberUserInfoAssetPath + "mr.png", Avatar: BookViewContent{HTML: `<img src="/images/actual-head.gif" alt="QA actual head">`}, Signature: BookViewContent{HTML: `<b>QA actual signature</b>`}, Follow: link("follow", "/bbs/friendlist.html", url.Values{"action": {"addfriend"}, "friendtype": {"0"}, "touserid": {"102"}, "backurl": {MyFilePath + "?siteid=1000"}}), Message: link("message", "/bbs/messagelist_add.html", url.Values{"action": {"gomod"}, "touseridlist": {"102"}, "classid": {"7"}}), NicknameAction: link("nickname", "/bbs/userinfomore.html", url.Values{"touserid": {"102"}}), Profile: MemberUserInfoProfileRows{UserIDDecoration: BookViewContent{HTML: `<img src="/images/actual-time.gif" alt="QA exact duration">`}, Honour: BookViewContent{HTML: `<img src="/images/actual-medal.gif" alt="QA medal">`}, Experience: "321", Level: "QA level", Money: "123.45", SexLabel: "\u7537", Age: "23", Permissions: "QA public permission label", Clan: BookViewContent{HTML: `<a href="/clan/book_list.html?siteid=1000">QA actual clan</a>`}, Rank: link("rank", "/bbs/tolvlinfo.html", url.Values{"backurl": {MemberUserInfoPath + "?siteid=1000&touserid=101"}}), Transfer: link("transfer", "/bbs/tomoney.html", url.Values{"backurl": {MemberUserInfoPath + "?siteid=1000&touserid=102"}}), Bank: link("bank", "/bbs/tomybankmoney.html", url.Values{"backurl": {MemberUserInfoPath + "?siteid=1000&touserid=102"}}), Identity: link("identity", "/bbs/togroupinfo.html", url.Values{})}, ActivitiesMore: link("activities-more", "/bbs/book_list_log.html", url.Values{"action": {"my"}, "classid": {"0"}, "touserid": {"102"}}), MicroblogsMore: link("microblogs-more", "/rizhi/book_list.html", url.Values{"classid": {"0"}, "myfriends": {"0"}, "touserid": {"102"}}), PhotosMore: link("photos-more", "/album/myalbum.html", url.Values{"classid": {"0"}, "touserid": {"102"}}), GuestbookMore: link("guestbook-more", "/bbs/userguessbook.html", url.Values{"action": {"search"}, "classid": {"7"}, "touserid": {"102"}}), GuestbookForm: &MemberUserInfoGuestbookForm{ActionURL: "/bbs/userguessbook.html", HiddenFields: []NativeHiddenField{{"action", "add"}, {"touserid", "102"}, {"siteid", "1000"}, {"classid", "7"}, {"sid", "QA-USERINFO-SID"}}}}
	v.Stats = []MemberUserInfoStat{
		{Key: "posts", Count: "11", Link: link("posts", "/bbs/book_list.html", url.Values{"action": {"search"}, "classid": {"0"}, "key": {"102"}, "type": {"pub"}})},
		{Key: "replies", Count: "22", Link: link("replies", "/bbs/book_re_my.html", url.Values{"action": {"class"}, "classid": {"0"}, "touserid": {"102"}})},
		{Key: "photos", Count: "4", Link: link("photos", "/album/myalbum.html", target)},
		{Key: "microblogs", Count: "3", Link: link("microblogs", "/rizhi/book_list.html", url.Values{"classid": {"0"}, "myfriends": {"0"}, "touserid": {"102"}})},
		{Key: "guestbook", Count: "5", Link: link("guestbook", "/bbs/userguessbook.html", url.Values{"action": {"search"}, "classid": {"7"}, "touserid": {"102"}})},
	}
	v.Icons = []MemberUserInfoIconOperation{
		{Key: "couples", Link: link("couples", "/yuehui/book_list.html", url.Values{"key": {"101"}, "type": {"touserid"}, "action": {"search"}, "classid": {"7"}})},
		{Key: "friends", Link: link("friends", "/bbs/friendlist.html", url.Values{"classid": {"7"}, "friendtype": {"0"}, "backurl": {MyFilePath + "?siteid=1000"}})},
		{Key: "broadcast", Link: link("broadcast", "/guangbo/book_list.html", target)},
		{Key: "profile", Link: link("profile", "/bbs/userinfomore.html", url.Values{"touserid": {"102"}, "backurl": {MyFilePath + "?siteid=1000"}})},
	}
	view.Data = v
	return view
}
func memberUserInfoRender(t *testing.T, view MemberUserInfoView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderMemberUserInfo(&out, view); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func memberUserInfoAttribute(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}
func memberUserInfoWalk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		memberUserInfoWalk(child, visit)
	}
}
func memberUserInfoControls(t *testing.T, body string) []*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var controls []*html.Node
	memberUserInfoWalk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "input" || n.Data == "select" || n.Data == "textarea") && memberUserInfoAttribute(n, "name") != "" {
			controls = append(controls, n)
		}
	})
	return controls
}
func memberUserInfoControl(t *testing.T, body, name string) *html.Node {
	t.Helper()
	for _, n := range memberUserInfoControls(t, body) {
		if memberUserInfoAttribute(n, "name") == name {
			return n
		}
	}
	t.Fatal("missing original userinfo control", name)
	return nil
}

func TestMemberUserInfoOriginalFullSpaceStructureAndAllOperations(t *testing.T) {
	body := memberUserInfoRender(t, memberUserInfoFixture())
	for _, class := range []string{"userinfoqj", "userinfotop", "userinfobg", "userinfotx", "userinfohxcd", "userinfolcd", "userinfoerjicd", "userinfoxcd", "userinfoxcti", "userinfoxcimg", "userinfoline5"} {
		if !strings.Contains(body, class) {
			t.Fatal("original space block missing", class)
		}
	}
	for _, key := range []string{"home", "history-back", "follow", "message", "nickname", "rank", "transfer", "bank", "identity", "couples", "friends", "broadcast", "profile", "activities-more", "microblogs-more", "photos-more", "guestbook-more"} {
		if !strings.Contains(body, `data-userinfo-operation="`+key+`"`) {
			t.Fatal("original action omitted", key)
		}
	}
	for _, bad := range []string{"kl-native-card", "<h1", "<dl", "<table", `href="#"`, ".aspx", "ZgotmplZ"} {
		if strings.Contains(body, bad) {
			t.Fatal("redesigned/legacy/inert userinfo", bad)
		}
	}
}
func TestMemberUserInfoOriginalFiveStatsEightRowsAndFourIconsOrder(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Profile.ManagedClasses = &BookViewContent{HTML: `<a href="/bbs/book_list.html?siteid=1000&amp;classid=9">QA actual managed class</a>`}
	body := memberUserInfoRender(t, view)
	for prefix, keys := range map[string][]string{"stat": {"posts", "replies", "photos", "microblogs", "guestbook"}, "row": {"id", "honour", "experience", "money", "identity", "permissions", "moderator", "clan"}, "icon": {"couples", "friends", "broadcast", "profile"}, "preview": {"activities", "microblogs", "album", "guestbook"}} {
		previous := -1
		for _, key := range keys {
			index := strings.Index(body, `data-userinfo-`+prefix+`="`+key+`"`)
			if index <= previous || strings.Count(body, `data-userinfo-`+prefix+`="`+key+`"`) != 1 {
				t.Fatal("original row/group order differs", prefix, key)
			}
			previous = index
		}
	}
}
func TestMemberUserInfoOwnNicknameAndBackgroundOtherPageHasNoEditor(t *testing.T) {
	view := memberUserInfoFixture()
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, "data-userinfo-background-url") {
		t.Fatal("other user's background became editable")
	}
	view.Admission.ViewerUserID = "102"
	view.Data.Pronoun = "\u6211"
	view.Data.BackgroundSettings = &BookListLink{Key: "background", Label: "QA background", URL: "/background/book_list.html?siteid=1000&classid=7"}
	view.Data.NicknameAction.URL = "/bbs/modifynick.html?siteid=1000"
	view.Data.Icons[0].Link.URL = strings.Replace(view.Data.Icons[0].Link.URL, "key=101", "key=102", 1)
	body = memberUserInfoRender(t, view)
	if !strings.Contains(body, `data-userinfo-background-url="/background/book_list.html?siteid=1000&amp;classid=7"`) || !strings.Contains(body, `href="/bbs/modifynick.html?siteid=1000"`) || !strings.Contains(body, "\u6211\u7684\u52a8\u6001") {
		t.Fatal("own original nickname/background/pronoun branch missing")
	}
}
func TestMemberUserInfoAdminCapabilitiesAreProducerOnlyNotPermissionInference(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Profile.Permissions = "00 ADMIN manager"
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, `data-userinfo-operation="ledger"`) || strings.Contains(body, `data-userinfo-operation="manage-honour"`) {
		t.Fatal("renderer inferred privileges from public text")
	}
	view.Data.Profile.Permissions = "ordinary display text"
	view.Data.Profile.ManageHonour = &BookListLink{Key: "manage-honour", Label: "QA manager", URL: "/xinzhang/book_view_my.html?siteid=1000&classid=7"}
	view.Data.Profile.AdminMoney = &MemberUserInfoAdminMoneyOperations{Ledger: BookListLink{Key: "ledger", Label: "QA ledger", URL: "/bbs/banklist.html?siteid=1000&classid=7&key=102"}, RMB: BookListLink{Key: "rmb", Label: "QA RMB", URL: "/chinabank_wap/banklist.html?siteid=1000&sid=QA-USERINFO-SID"}}
	body = memberUserInfoRender(t, view)
	for _, key := range []string{"manage-honour", "ledger", "rmb"} {
		if !strings.Contains(body, `data-userinfo-operation="`+key+`"`) {
			t.Fatal("approved original manager capability omitted", key)
		}
	}
}
func TestMemberUserInfoOriginalGuestbookFormFieldsAndCompactLayout(t *testing.T) {
	body := memberUserInfoRender(t, memberUserInfoFixture())
	controls := memberUserInfoControls(t, body)
	var hidden []string
	forms := strings.Count(body, `<form name="f5"`)
	for _, n := range controls {
		if memberUserInfoAttribute(n, "type") == "hidden" {
			hidden = append(hidden, memberUserInfoAttribute(n, "name"))
		}
	}
	if forms != 1 || !reflect.DeepEqual(hidden, []string{"action", "touserid", "siteid", "classid", "sid"}) || !strings.Contains(body, `action="/bbs/userguessbook.html" method="post"`) {
		t.Fatal("original real guestbook form/order lost")
	}
	content := memberUserInfoControl(t, body, "content")
	if memberUserInfoAttribute(content, "type") != "text" || memberUserInfoAttribute(content, "size") != "8" || memberUserInfoAttribute(content, "placeholder") != "\u6211\u6765\u8e29\u8e29" || memberUserInfoAttribute(content, "maxlength") != "" {
		t.Fatal("original single-line guestbook control was redesigned")
	}
}
func TestMemberUserInfoOriginalNullAndEmptyPreviewDifferences(t *testing.T) {
	view := memberUserInfoFixture()
	body := memberUserInfoRender(t, view)
	for _, value := range []string{"(\u6682\u65e0\u52a8\u6001)", "(\u6682\u65e0\u5fae\u535a)", "(\u6682\u65e0\u76f8\u7247)"} {
		if !strings.Contains(body, value) {
			t.Fatal("original null placeholder omitted", value)
		}
	}
	if strings.Contains(body, "(\u6682\u65e0\u7559\u8a00)") {
		t.Fatal("unwritten original strhtml guestbook placeholder was invented")
	}
	view.Data.Activities = []MemberUserInfoActivity{}
	view.Data.Microblogs = []BookListLink{}
	view.Data.Photos = []MemberUserInfoPhoto{}
	body = memberUserInfoRender(t, view)
	if strings.Contains(body, "(\u6682\u65e0") {
		t.Fatal("empty non-null lists were confused with null")
	}
}
func TestMemberUserInfoActualRichActivityMicroblogAlbumAndGuestbook(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Activities = []MemberUserInfoActivity{{TimeAgo: "QA exact time", Content: BookViewContent{HTML: `<a href="/bbs/book_view.html?siteid=1000&amp;classid=9&amp;id=42">QA actual activity</a>`}}}
	view.Data.Microblogs = []BookListLink{{Key: "microblog-42", Label: "12345678901234567890EXTRA", URL: "/rizhi/book_view.html?siteid=1000&classid=9&id=42"}}
	view.Data.Photos = []MemberUserInfoPhoto{{Link: BookListLink{Key: "photo-43", Label: "QA photo", URL: "/album/book_view.html?siteid=1000&classid=9&id=43"}, ImageURL: "/album/upload/qa.gif"}}
	view.Data.Guestbook = []BookViewContent{{HTML: `<b>QA actual guestbook</b>`}}
	body := memberUserInfoRender(t, view)
	for _, value := range []string{"QA exact time\u524d", `<b>QA actual guestbook</b>`, `src="/album/upload/qa.gif"`, `>12345678901234567890</a>`} {
		if !strings.Contains(body, value) {
			t.Fatal("actual original preview projection omitted", value)
		}
	}
	if strings.Contains(body, "EXTRA") || view.Data.Microblogs[0].Label != "12345678901234567890EXTRA" {
		t.Fatal("original20-unit title display or nonmutation failed")
	}
}
func TestMemberUserInfoRejectsMissingCapabilitiesAdmissionAndWrongTargets(t *testing.T) {
	tests := []func(*MemberUserInfoView){func(v *MemberUserInfoView) { v.Admission.PageFlowCompleted = false }, func(v *MemberUserInfoView) { v.Data.UserID = "103" }, func(v *MemberUserInfoView) { v.Data.Stats = v.Data.Stats[:4] }, func(v *MemberUserInfoView) { v.Data.Icons = v.Data.Icons[:3] }, func(v *MemberUserInfoView) { v.Data.GuestbookForm = nil }, func(v *MemberUserInfoView) {
		v.Data.Message.URL = "/bbs/messagelist_add.html?siteid=1000&classid=7&action=gomod&touseridlist=103"
	}, func(v *MemberUserInfoView) {
		v.Data.Stats[0].Link.URL = "/bbs/book_list.html?siteid=1000&classid=0&action=search&key=103&type=pub"
	}, func(v *MemberUserInfoView) { v.Data.StatusImageURL = "/images/invented-status.png" }}
	for i, change := range tests {
		view := memberUserInfoFixture()
		change(&view)
		if err := ValidateMemberUserInfoView(view); err == nil {
			t.Fatal("partial/unadmitted/wrong-target userinfo accepted", i)
		}
	}
}
func TestMemberUserInfoNoGuessingMoneyAgeOrExistingMaskBridge(t *testing.T) {
	view := memberUserInfoFixture()
	body := memberUserInfoRender(t, view)
	if !strings.Contains(body, "123.45") || !strings.Contains(body, "23\u5c81") || strings.Contains(body, "\u5df2\u9690\u85cf") {
		t.Fatal("latest approved display was masked by renderer policy")
	}
	view.Data.Profile.Money = "QA approved money projection"
	view.Data.Profile.Age = "QA approved age projection"
	body = memberUserInfoRender(t, view)
	if !strings.Contains(body, "QA approved money projection") || !strings.Contains(body, "QA approved age projection") {
		t.Fatal("renderer replaced real approved projection")
	}
}
func TestMemberUserInfoSafeOutcomesCannotLeakTargetProjection(t *testing.T) {
	for _, outcome := range []MemberUserInfoOutcome{MemberUserInfoInvalid, MemberUserInfoMissing, MemberUserInfoLocked, MemberUserInfoDenied, MemberUserInfoPending} {
		view := memberUserInfoFixture()
		view.Outcome = outcome
		if err := ValidateMemberUserInfoView(view); err == nil {
			t.Fatal("unavailable state accepted private target data")
		}
		view.Data = nil
		view.Admission = nil
		view.ErrorReturn = BookListLink{Key: "source", Label: "QA source", URL: MyFilePath + "?siteid=1000"}
		body := memberUserInfoRender(t, view)
		if strings.Contains(body, "QA actual nickname") || strings.Contains(body, "name=\"content\"") {
			t.Fatal("unavailable page leaked form/profile")
		}
	}
}
func TestMemberUserInfoEscapesPlainTextAndRejectsUnresolvedLegacyRich(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Nickname = `<script>bad()</script>`
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, "<script>bad()") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("plain nickname became executable")
	}
	view = memberUserInfoFixture()
	view.Data.Activities = []MemberUserInfoActivity{{TimeAgo: "QA", Content: BookViewContent{HTML: "unresolved [sid]"}}}
	if err := ValidateMemberUserInfoView(view); err == nil {
		t.Fatal("unresolved original session marker accepted")
	}
	view = memberUserInfoFixture()
	view.Data.BackgroundURL = `/bg.jpg");color:red;/*`
	if err := ValidateMemberUserInfoView(view); err == nil {
		t.Fatal("injected background CSS accepted")
	}
}
func TestMemberUserInfoCrossSiteDuplicateAndUnconfirmedSIDRejected(t *testing.T) {
	for _, bad := range []string{"/bbs/tomoney.html?siteid=1001", "/bbs/tomoney.html?siteid=1000&siteid=1000", "/bbs/tomoney.html?siteid=1000&sid=OTHER", "/bbs/tomoney.html?siteid=1000&SID=QA-USERINFO-SID"} {
		view := memberUserInfoFixture()
		view.Data.Profile.Transfer.URL = bad
		if err := ValidateMemberUserInfoView(view); err == nil {
			t.Fatal("unconfirmed native context accepted", bad)
		}
	}
}
func TestMemberUserInfoRenderingDoesNotMutateServiceProjection(t *testing.T) {
	view := memberUserInfoFixture()
	stats := append([]MemberUserInfoStat(nil), view.Data.Stats...)
	icons := append([]MemberUserInfoIconOperation(nil), view.Data.Icons...)
	if err := RenderMemberUserInfo(io.Discard, view); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stats, view.Data.Stats) || !reflect.DeepEqual(icons, view.Data.Icons) || view.Data.Follow.Label != "QA follow" {
		t.Fatal("renderer changed caller data")
	}
}

func TestMemberUserInfoOriginalRewardTipRequiresActualCompletedReceipt(t *testing.T) {
	view := memberUserInfoFixture()
	view.Outcome = MemberUserInfoRewardNotice
	view.Data = nil
	view.Admission = nil
	view.ErrorReturn = BookListLink{Key: "source", Label: "QA return", URL: MyFilePath + "?siteid=1000"}
	if err := ValidateMemberUserInfoView(view); err == nil {
		t.Fatal("fake daily reward notice accepted")
	}
	view.RewardNotice = &MemberUserInfoRewardReceipt{ViewerUserID: "101", TaskCount: "3", MoneyName: "QA coins", Money: "10", Experience: "5", Completed: true, ReadBackVerified: true}
	body := memberUserInfoRender(t, view)
	if !strings.Contains(body, "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u62103\u4e2a\u4efb\u52a1\uff0c\u9001QA coins:10\u4e2a\uff1b\u9001\u7ecf\u9a8c:5\u4e2a\u3002") || strings.Contains(body, "name=\"content\"") {
		t.Fatal("original terminating reward tip differs or profile form leaked")
	}
	view.RewardNotice.ReadBackVerified = false
	if err := ValidateMemberUserInfoView(view); err == nil {
		t.Fatal("unverified reward notice accepted")
	}
}
