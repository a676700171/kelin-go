package frontend

import (
	"bytes"
	"context"
	"net/url"
	"strings"
	"testing"
)

// Ordinary authored tests: NOTRUN. No query, purchase or production provider.
func groupInfoFixture() GroupInfoView {
	page := groupBuyFixture().PageContext
	page.Navigation.State, page.Navigation.MyFileURL, page.Navigation.LogoutURL = NativeAccountGuest, "", ""
	v := GroupInfoView{PageContext: page, SourceVersion: "2", AdmissionConfirmed: true, DisplayConfirmed: true, FormattingConfirmed: true, ManagerConfirmed: true,
		CurrentIdentity: &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "actual-guest-identity"}}}, CurrentExpiry: "actual-original-expiry", BackURL: "/myfile.html?siteid=1000",
		Return: GroupBuyControl{URL: "/myfile.html?siteid=1000", Bound: true}, DefaultContactCount: 1,
		ContactNames: []*MyFileDisplayContent{{Parts: []MyFileDisplayPart{{Text: "actual-contact-identity"}}}}}
	for _, path := range groupInfoRulePaths {
		v.RuleLinks = append(v.RuleLinks, GroupBuyControl{URL: path + "?" + url.Values{"siteid": {v.SiteID}, "backurl": {v.BackURL}}.Encode(), Bound: true})
	}
	for _, id := range []string{"102", "104"} {
		q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}, "toid": {id}}
		v.Rows = append(v.Rows, GroupInfoRow{ID: id, PriceRank: "5", MoneyRate: "20", ExperienceRate: "50", Name: &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "actual-formatted-row-" + id}}}, Purchase: GroupBuyControl{URL: GroupBuyPath + "?" + q.Encode(), Bound: true}, Permission: GroupBuyControl{PendingReason: "real-groupview-registration-pending"}})
	}
	return v
}

func groupInfoHTML(t *testing.T, v GroupInfoView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderGroupInfoPage(&body, v); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func TestGroupInfoOriginalOrderDefaultAndAlternatingRows(t *testing.T) {
	v := groupInfoFixture()
	body := groupInfoHTML(t, v)
	groupBuyOrder(t, body, "actual-guest-identity", "class=\"right\">actual-original-expiry", "class=\"subtitle\">\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219", "\u8eab\u4efdID.\u5206\u7c7b\u540d_\u5e01\u589e%_\u7ecf\u9a8c\u589e%_\u9700RMB", "<b>0</b>.\u666e\u901a\u4f1a\u5458_0%_0%_\uffe50.00", "actual-formatted-row-102", "actual-formatted-row-104", "\u5141\u8bb8\u67e5\u770b\u4f1a\u5458\u8054\u7cfb\u4fe1\u606f\u6743\u9650\u6709", "actual-contact-identity", "\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e[35]", "\u67e5\u770b\u8bf4\u660e", "(1)", "(4)", "(5)\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219", "\u8fd4\u56de\u6e90\u6765\u9875", "data-native-slot=\"footer\"")
	if !strings.Contains(body, "class=\"line1\"><b>102</b>") || !strings.Contains(body, "class=\"line2\"><b>104</b>") || strings.Count(body, "class=\"line1\"") != 2 || !strings.Contains(body, "_20%_50%_\u6bcf\u6708\uffe55.00") || strings.Contains(body, "\u6dfb\u52a0\u5220\u9664\u7ba1\u7406") {
		t.Fatal("source default/row alternation/rate display or manager visibility changed")
	}
	if strings.Contains(body, "<form") || strings.Contains(strings.ToLower(body), ".aspx") || strings.Contains(body, "<script") {
		t.Fatal("read-only original leaf gained a submission/legacy/proxy/script flow")
	}
}

func TestGroupInfoBackendManagerAndGuestAdmission(t *testing.T) {
	v := groupInfoFixture()
	if err := ValidateGroupInfoView(v); err != nil {
		t.Fatal("original anonymous read gained IsLogin/SID authority gate", err)
	}
	v.Manager = true
	v.Manage = GroupBuyControl{PendingReason: "real-smalltypelist-registration-pending"}
	body := groupInfoHTML(t, v)
	groupBuyOrder(t, body, "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219</div>", "\u6dfb\u52a0\u5220\u9664\u7ba1\u7406", "\u8eab\u4efdID.\u5206\u7c7b\u540d")
	if !strings.Contains(body, "real-smalltypelist-registration-pending") {
		t.Fatal("manager control deleted because its target provider is pending")
	}
	v.ManagerConfirmed = false
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("frontend fabricated original |00|01 manager admission")
	}
	v = groupInfoFixture()
	v.Manage = GroupBuyControl{URL: "/bbs/smalltypelist.html?siteid=1000&systype=card", Bound: true}
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("nonmanager gained source-hidden management control")
	}
}

func TestGroupInfoActualNullVersusNonNullEmpty(t *testing.T) {
	v := groupInfoFixture()
	v.Rows = nil
	if strings.Contains(groupInfoHTML(t, v), "\u6ca1\u6709\u5efa\u5206\u7c7b") {
		t.Fatal("empty real query result forged as source null")
	}
	v.NullList = true
	body := groupInfoHTML(t, v)
	if !strings.Contains(body, "\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u6dfb\u52a0") || !strings.Contains(body, "<b>0</b>") {
		t.Fatal("source null tip or default row disappeared")
	}
	v.Rows = groupInfoFixture().Rows
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("null plus invented records accepted")
	}
}

func TestGroupInfoVersion35ActualPrefixNamesAndSpaceFallback(t *testing.T) {
	v := groupInfoFixture()
	v.DefaultContactCount = 2
	v.ContactNames = append(v.ContactNames, &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "another-formatted-contact"}}})
	body := groupInfoHTML(t, v)
	if !strings.Contains(body, "\u666e\u901a\u4f1a\u5458;\u666e\u901a\u4f1a\u5458;actual-contact-identity ; another-formatted-contact ; ") {
		t.Fatal("actual zero-token prefixes or ordered GetMyID suffixes changed")
	}
	v.DefaultContactCount = 1001
	for len(v.ContactNames) < 1001 {
		v.ContactNames = append(v.ContactNames, groupInfoFixture().ContactNames[0])
	}
	if err := ValidateGroupInfoView(v); err != nil {
		t.Fatal("frontend invented a 1000-contact original data-domain cap", err)
	}
	v.DefaultContactCount, v.ContactNames, v.ContactSpaceFallback = 0, nil, true
	body = groupInfoHTML(t, v)
	if !strings.Contains(body, "<div class=\"content\"> <br/><font color=\"#C0C0C0\" size=\"2\">") {
		t.Fatal("actual no-match one-space fallback normalized or prefix retained")
	}
	v.DefaultContactCount = 1
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("space fallback kept an ordinary-member prefix")
	}
	v = groupInfoFixture()
	v.ContactNames[0] = nil
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("missing actual GetMyID output silently flattened")
	}
}

func TestGroupInfoExactNativeLinksAndNoVersionOneSID(t *testing.T) {
	v := groupInfoFixture()
	for _, row := range v.Rows {
		u, _ := url.Parse(row.Purchase.URL)
		if len(u.Query()["sid"]) != 0 || u.Query().Get("classid") != v.ClassID || u.Query().Get("toid") != row.ID {
			t.Fatal("ver2 buy URL acquired ver1 SID or lost actual source fields")
		}
	}
	v.Rows[0].Purchase.URL += "&sid=actual-fixture-sid"
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("version1 purchase SID injected into version2")
	}
	v = groupInfoFixture()
	v.Rows[0].Permission = GroupBuyControl{URL: "/bbs/togroupview.html?siteid=1000&classid=0&toid=102", Bound: true}
	if !strings.Contains(groupInfoHTML(t, v), "class=\"urlbtn\" href=\"/bbs/togroupview.html") {
		t.Fatal("actually bound source permission control lost")
	}
	v.Rows[0].Permission.URL += "&sid=actual-fixture-sid"
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("permission link acquired a non-source SID")
	}
	v = groupInfoFixture()
	v.RuleLinks[3] = GroupBuyControl{PendingReason: "real-medal-rule-registration-pending"}
	if !strings.Contains(groupInfoHTML(t, v), "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219") {
		t.Fatal("pending original rule module deleted")
	}
	v.RuleLinks[0], v.RuleLinks[1] = v.RuleLinks[1], v.RuleLinks[0]
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("original ordered rule paths swapped")
	}
}

func TestGroupInfoDeniedAndOriginalNoReadyErrorSlot(t *testing.T) {
	v := groupInfoFixture()
	v.Message = groupBuyError("not-an-original-ready-ERROR-slot")
	if err := ValidateGroupInfoView(v); err == nil {
		t.Fatal("version1 ERROR inserted into original version2")
	}
	v = GroupInfoView{PageContext: groupInfoFixture().PageContext, SourceVersion: "2", AdmissionConfirmed: true, DisplayConfirmed: true, FormattingConfirmed: true, ManagerConfirmed: true, Denied: true, Message: groupBuyError("actual-admission-denied<&>")}
	body := groupInfoHTML(t, v)
	if !strings.Contains(body, "actual-admission-denied&lt;&amp;&gt;") || strings.Contains(body, "actual-guest-identity") || strings.Contains(body, "\u8d2d\u4e70/\u7eed\u8d39") {
		t.Fatal("real denied outcome swallowed or ready/private data exposed")
	}
	v.CurrentIdentity = groupInfoFixture().CurrentIdentity
	var out bytes.Buffer
	if err := RenderGroupInfoPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("denied outcome leaked original private fields or partial body")
	}
}

func TestGroupInfoCustomLayoutContextAndFormatterOnly(t *testing.T) {
	v := groupInfoFixture()
	v.Lang = "en"
	v.Rows[0].Name = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Image: &MyFileDisplayImage{URL: "/fixture/group.gif", Alt: ""}}, {Text: "actual-label<&>"}}}
	v.CustomLayout = &NativePageLayout{Template: "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native\">{{template \"native-header\" .Layout}}<div class=\"group-info-custom\">{{template \"native-page-body\" .Page}}</div>{{template \"native-footer\" .Layout}}</body></html>"}
	body := groupInfoHTML(t, v)
	if !strings.Contains(body, "group-info-custom") || !strings.Contains(body, "Time online </div>") || !strings.Contains(body, "actual-label&lt;&amp;&gt;") || !strings.Contains(body, "/fixture/group.gif") {
		t.Fatal("original title/custom body/safe formatter output changed")
	}
	v.FormattingConfirmed = false
	if data, err := RenderGroupInfoHTML(context.Background(), v); err == nil || data != nil {
		t.Fatal("raw stored metadata accepted as formatted group name")
	}
	v = groupInfoFixture()
	v.SourceVersion = "1"
	if _, err := RenderGroupInfoHTML(context.Background(), v); err == nil {
		t.Fatal("unsupported WML version silently rendered")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RenderGroupInfoHTML(ctx, groupInfoFixture()); err == nil {
		t.Fatal("cancelled render emitted ready body")
	}
}

func TestGroupBuyToOriginalGroupInfoReturnDisplayContract(t *testing.T) {
	buy := groupBuyFixture()
	buy.Links["up"] = GroupBuyControl{URL: GroupInfoPath + "?siteid=1000", Bound: true}
	if !strings.Contains(groupBuyHTML(t, buy), "href=\"/bbs/togroupinfo.html?siteid=1000\"") {
		t.Fatal("actually bound return leaf not exposed by purchase page")
	}
	info := groupInfoFixture()
	body := groupInfoHTML(t, info)
	if !strings.Contains(body, "href=\"/bbs/togroupbuy.html?") || !strings.Contains(body, "\u8d2d\u4e70/\u7eed\u8d39") {
		t.Fatal("original return leaf did not retain actual source purchase controls")
	}
	if buy.Purchase.Num != "2" || info.Rows[0].PriceRank != "5" {
		t.Fatal("presentation altered backend purchase/rule values")
	}
}
