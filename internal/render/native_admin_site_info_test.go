package render

import (
	"strings"
	"testing"

	nethtml "golang.org/x/net/html"
	"kelin-go/internal/repository"
)

func nativeSiteInfoRenderPage() AdminNativeSiteInfoPage {
	return AdminNativeSiteInfoPage{SiteID: "1000", Token: "token", BackURL: "/admin/sitebasetree.html", Loaded: true,
		Site: repository.NativeAdminSiteInfo{SiteID: 1000, OwnerID: 1000, Revision: strings.Repeat("a", 64),
			Fields: [12]string{"title", "coin", "10", "1000", "1024", "jpg", "filter", "UA", "IP", "welcome", "100", "1"},
			VIP: true, Audit: true, Space: "50", UsedSpace: "20", EndTime: "2026-12-01(15天)",
			Types: []repository.NativeAdminSiteInfoType{{ID: 1, Name: "type-one"}, {ID: 2, Name: "type-two"}}}}
}

func TestNativeAdminSiteInfoRenderLatestControlOrderAndMailMeaning(t *testing.T) {
	body := NativeAdminSiteInfo(nativeSiteInfoRenderPage())
	doc, err := nethtml.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var fields []string
	var visit func(*nethtml.Node)
	visit = func(node *nethtml.Node) {
		if node.Type == nethtml.ElementNode && (node.Data == "input" || node.Data == "textarea" || node.Data == "select") {
			name, kind := "", ""
			for _, attribute := range node.Attr {
				if attribute.Key == "name" { name = attribute.Val }
				if attribute.Key == "type" { kind = attribute.Val }
			}
			if name != "csrf" && name != "revision" && name != "action" && name != "g" { fields = append(fields, name) }
			if name == "MailServer" && node.Data != "textarea" { t.Fatal("registration message lost textarea") }
			if name == "MailServerPassWord" && kind != "text" { t.Fatal("registration gift mistaken for a password") }
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling { visit(child) }
	}
	visit(doc)
	expected := "sitename,sitemoneyname,MaxPerPage_Default,MaxPerPage_Content,MaxFileSize,UpFileType,charfilter,UAFilter,IPFilter,MailServer,MailServerPassWord,sitetype"
	if strings.Join(fields, ",") != expected { t.Fatal("original visible form order changed", fields) }
	for _, required := range []string{"新会员注册短信息(250字)", "新会员注册送币(4位)", `rows="6"`, "优先级一在【页面综合排版】", "正站长身份访问不过滤", `value="确定更新"`, `href="/admin/sitebasetree.html"`} {
		if !strings.Contains(body, required) { t.Fatal("latest original control or text missing", required) }
	}
	if strings.Contains(body, ".aspx") || strings.Contains(body, "SMTP") || strings.Contains(body, "name=\"sid\"") { t.Fatal("old route or secret field returned") }
}

func TestNativeAdminSiteInfoRenderConfirmedAndRequiredHideOriginalForm(t *testing.T) {
	for _, saved := range []bool{true, false} {
		page := nativeSiteInfoRenderPage()
		page.Loaded, page.Saved, page.Required = false, saved, !saved
		body := NativeAdminSiteInfo(page)
		if strings.Contains(body, "<form") || strings.Contains(body, `name="sitename"`) { t.Fatal("original result branch must hide the form") }
		text := "更新成功！"
		if !saved { text = "带*号不能为空！" }
		if !strings.Contains(body, text) || !strings.Contains(body, "返回上级") { t.Fatal("original branch or parent target missing") }
	}
}

func TestNativeAdminSiteInfoRenderStoredEntitiesAndUnboundTargets(t *testing.T) {
	page := nativeSiteInfoRenderPage()
	page.Site.Fields[0] = `a&amp;&lt;input name=bad&gt;`
	page.Site.Fields[9] = `&lt;/textarea&gt;&lt;script&gt;bad&lt;/script&gt;`
	page.Site.Types[0].Name = `one&amp;&lt;script&gt;bad&lt;/script&gt;`
	page.BackURL = "https://unrelated.test/login.aspx"
	body := NativeAdminSiteInfo(page)
	if strings.Contains(body, "<script>") || strings.Contains(body, "<input name=bad>") || strings.Contains(body, "unrelated.test") { t.Fatal("stored entity or unbound target injection") }
	if !strings.Contains(body, `value="a&amp;&lt;input name=bad&gt;"`) || !strings.Contains(body, "内容过滤替换字符</span>") { t.Fatal("original entity decoding or unavailable control changed") }
	if !strings.Contains(body, `1_one&amp;&lt;script&gt;bad&lt;/script&gt;`) || page.Site.Types[0].Name != `one&amp;&lt;script&gt;bad&lt;/script&gt;` { t.Fatal("category entity decoding or caller slice changed") }
}
