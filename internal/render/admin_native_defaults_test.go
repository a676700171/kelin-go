package render

import (
	"fmt"
	stdhtml "html"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func nativeDefaultsRendererPage() AdminNativeDefaultsPage {
	p := AdminNativeDefaultsPage{SiteID: "1000", MoneyName: "站点币", Token: "csrf-token", Revision: "revision-token", Loaded: true}
	for field := range p.Params {
		p.Params[field] = fmt.Sprintf("stored-%d", field)
	}
	p.Params[64] = "SERVER-ONLY-PAR64-SECRET"
	return p
}

func TestNativeAdminDefaultsAvailableNavigationUsesRegisteredRoutes(t *testing.T) {
	for _, scenario := range []string{"loaded", "unloaded", "readonly", "pending", "error"} {
		p := nativeDefaultsRendererPage()
		p.AvailableOnly = true
		switch scenario {
		case "unloaded":
			p.Loaded = false
		case "readonly":
			p.ReadOnly = true
		case "pending":
			p.Pending = "store unavailable"
		case "error":
			p.Error = "validation error"
		}
		body := NativeAdminDefaults(p)
		backDisabled := false
		for _, n := range nativeDefaultsRendererNodes(t, body) {
			if n.Type != html.ElementNode {
				continue
			}
			if n.Data == "a" {
				href := nativeDefaultsRendererAttr(n, "href")
				t.Fatal("defaults invented navigation before the original parent is registered", scenario, href)
			}
			if n.Data == "span" && nativeDefaultsRendererAttr(n, "aria-disabled") == "true" {
				backDisabled = !nativeDefaultsRendererHasAttr(n, "href")
			}
		}
		if !backDisabled || !strings.Contains(body, "返回上级") || strings.Contains(body, "基本信息（待接线）") || strings.Contains(body, p.Params[64]) {
			t.Fatal("original parent navigation or opaque slot contract changed", scenario)
		}
	}
}

func TestNativeAdminDefaultsAvailableOnlyDoesNotChangeFormsOrLegacyNavigation(t *testing.T) {
	p := nativeDefaultsRendererPage()
	old := NativeAdminDefaults(p)
	oldControls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, old))
	p.AvailableOnly = true
	current := NativeAdminDefaults(p)
	controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, current))
	if len(controls) != len(oldControls) || len(controls) != 69 {
		t.Fatal("navigation mode changed complete editable defaults")
	}
	for name, previous := range oldControls {
		if len(controls[name]) != 1 || len(previous) != 1 || controls[name][0].Data != previous[0].Data || nativeDefaultsRendererAttr(controls[name][0], "value") != nativeDefaultsRendererAttr(previous[0], "value") || !slices.Equal(nativeDefaultsRendererSelected(controls[name][0]), nativeDefaultsRendererSelected(previous[0])) {
			t.Fatal("navigation mode changed stored control", name)
		}
	}
	p.AvailableOnly = false
	if NativeAdminDefaults(p) != old {
		t.Fatal("availability flag changed original fields or invented navigation")
	}
	p.BackURL = "/admin/basesitemodifywml.html"
	if !strings.Contains(NativeAdminDefaults(p), `href="/admin/basesitemodifywml.html"`) {
		t.Fatal("registered original parent was not connected")
	}
}

func nativeDefaultsRendererNodes(t *testing.T, body string) []*html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		nodes = append(nodes, n)
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return nodes
}

func nativeDefaultsRendererAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func nativeDefaultsRendererHasAttr(n *html.Node, key string) bool {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return true
		}
	}
	return false
}

func nativeDefaultsRendererControls(nodes []*html.Node) map[string][]*html.Node {
	controls := map[string][]*html.Node{}
	for _, n := range nodes {
		if n.Type != html.ElementNode || n.Data != "input" && n.Data != "select" && n.Data != "textarea" && n.Data != "button" {
			continue
		}
		if name := nativeDefaultsRendererAttr(n, "name"); name != "" {
			controls[name] = append(controls[name], n)
		}
	}
	return controls
}

func nativeDefaultsRendererSelected(n *html.Node) []string {
	var values []string
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "option" && nativeDefaultsRendererHasAttr(child, "selected") {
			values = append(values, nativeDefaultsRendererAttr(child, "value"))
		}
	}
	return values
}

func TestNativeAdminDefaultsRendererAll67SlotsAndNativeForm(t *testing.T) {
	p := nativeDefaultsRendererPage()
	body := NativeAdminDefaults(p)
	nodes := nativeDefaultsRendererNodes(t, body)
	controls := nativeDefaultsRendererControls(nodes)
	if len(controls) != 69 {
		t.Fatalf("named controls = %d, want 66 params plus action/csrf/revision", len(controls))
	}
	hidden := []int{6, 10, 11, 40, 42, 43, 44, 45}
	selects := []int{0, 1, 3, 4, 7, 17, 18, 19, 23, 24, 25, 26, 27, 28, 30, 31, 33, 34, 39, 46, 51, 52, 53, 54, 55, 56, 60, 63, 66}
	for field := 0; field < 67; field++ {
		name := fmt.Sprintf("par%d", field)
		if field == 64 {
			if len(controls[name]) != 0 || strings.Contains(body, p.Params[64]) {
				t.Fatal("server-only par64 was exposed or submitted")
			}
			continue
		}
		if len(controls[name]) != 1 {
			t.Fatalf("par%d control count %d", field, len(controls[name]))
		}
		n := controls[name][0]
		switch {
		case slices.Contains(hidden, field):
			if n.Data != "input" || nativeDefaultsRendererAttr(n, "type") != "hidden" {
				t.Fatalf("par%d must remain hidden", field)
			}
		case slices.Contains(selects, field):
			if n.Data != "select" {
				t.Fatalf("par%d must remain a select", field)
			}
		default:
			if n.Data != "input" || nativeDefaultsRendererAttr(n, "type") != "text" {
				t.Fatalf("par%d must remain a text input", field)
			}
		}
	}
	for _, n := range nodes {
		if n.Type == html.ElementNode && n.Data == "form" {
			if nativeDefaultsRendererAttr(n, "method") != "post" || nativeDefaultsRendererAttr(n, "action") != "/admin/sitedefaults.html" || nativeDefaultsRendererAttr(n, "accept-charset") != "utf-8" {
				t.Fatal("form is not direct native UTF-8 POST")
			}
		}
		if n.Type == html.ElementNode && n.Data == "label" {
			for _, field := range append(hidden, 64) {
				if nativeDefaultsRendererAttr(n, "for") == fmt.Sprintf("par%d", field) {
					t.Fatalf("hidden/unknown par%d received a fake visible setting", field)
				}
			}
		}
	}
	for name, value := range map[string]string{"action": "gomod", "csrf": p.Token, "revision": p.Revision, "par6": "0", "par40": "1"} {
		if len(controls[name]) != 1 || nativeDefaultsRendererAttr(controls[name][0], "value") != value {
			t.Fatal("missing or incorrect form contract", name)
		}
	}
	for _, field := range []int{10, 11, 42, 43, 44, 45} {
		if nativeDefaultsRendererAttr(controls[fmt.Sprintf("par%d", field)][0], "value") != p.Params[field] {
			t.Fatal("hidden stored value changed", field)
		}
	}
}

func TestNativeAdminDefaultsRendererExactSelectValues(t *testing.T) {
	p := nativeDefaultsRendererPage()
	expected := map[int][]string{
		0: {"0", "1", "2", "3", "4", "5"}, 1: {"0", "1", "2"}, 3: {"0", "2", "3"}, 4: {"0", "1"}, 7: {"0", "1", "2", "3"},
		17: {"0", "1"}, 18: {"0", "1"}, 19: {"0", "1"}, 23: {"0", "1"}, 24: {"0", "1", "2"},
		25: {"0", "1"}, 26: {"0", "1"}, 27: {"0", "1"}, 28: {"0", "1"}, 30: {"0", "1"}, 31: {"0", "1"},
		33: {"0", "1"}, 34: {"0", "1"}, 39: {"0", "1"}, 46: {"0", "1"}, 51: {"0", "1"}, 52: {"0", "1"},
		53: {"0", "1"}, 54: {"0", "1"}, 55: {"0", "1"}, 56: {"1", "2", "0"}, 60: {"0", "1"}, 63: {"0", "1"}, 66: {"0", "1"},
	}
	for field := range expected {
		p.Params[field] = "0"
	}
	controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, NativeAdminDefaults(p)))
	for field, want := range expected {
		n := controls[fmt.Sprintf("par%d", field)][0]
		var values []string
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == "option" {
				values = append(values, nativeDefaultsRendererAttr(child, "value"))
			}
		}
		want = append([]string{"0"}, want...)
		if !slices.Equal(values, want) || !slices.Equal(nativeDefaultsRendererSelected(n), []string{"0"}) {
			t.Fatalf("par%d values/selection %v/%v, want %v/0", field, values, nativeDefaultsRendererSelected(n), want)
		}
	}
	body := NativeAdminDefaults(p)
	for _, label := range []string{"0_禁用会员", "2_禁用会员和站长", "0_开启", "1_关闭", "0_显示", "1_隐藏", "0_隐藏", "1_显示", "1_进入我的地盘", "2_进入网站首页", "0_显示注册成功信息"} {
		if !strings.Contains(body, label) {
			t.Fatal("missing source option label", label)
		}
	}
}

func TestNativeAdminDefaultsRendererOriginalGroupsSizesAndNotes(t *testing.T) {
	p := nativeDefaultsRendererPage()
	body := NativeAdminDefaults(p)
	nodes := nativeDefaultsRendererNodes(t, body)
	controls := nativeDefaultsRendererControls(nodes)
	var groups [][]string
	var classes []string
	for _, n := range nodes {
		if n.Type != html.ElementNode || n.Data != "div" {
			continue
		}
		class := nativeDefaultsRendererAttr(n, "class")
		if class != "line1" && class != "line2" {
			continue
		}
		var names []string
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode || nativeDefaultsRendererAttr(child, "class") != "field" {
				continue
			}
			for field := child.FirstChild; field != nil; field = field.NextSibling {
				if field.Type == html.ElementNode && (field.Data == "input" || field.Data == "select") {
					names = append(names, nativeDefaultsRendererAttr(field, "name"))
				}
			}
		}
		groups, classes = append(groups, names), append(classes, class)
	}
	want := [][]int{{30}, {0, 1, 2, 7}, {3, 5}, {4, 12, 13, 16, 8, 9}, {}, {14, 15, 18, 19, 25, 26, 28, 27, 29, 22, 31, 53, 54}, {17, 20, 21}, {23, 24, 32}, {33, 34, 35}, {36, 37, 38}, {39, 59, 41}, {46}, {47, 48, 49, 50}, {51, 52, 63}, {55, 56, 57, 58, 60}, {}}
	if len(groups) != len(want) {
		t.Fatalf("original line groups=%d, want %d", len(groups), len(want))
	}
	for i, indexes := range want {
		var names []string
		for _, index := range indexes {
			names = append(names, fmt.Sprintf("par%d", index))
		}
		class := "line2"
		if i%2 == 1 {
			class = "line1"
		}
		if !slices.Equal(groups[i], names) || classes[i] != class {
			t.Fatalf("group %d=%v/%s, want %v/%s", i, groups[i], classes[i], names, class)
		}
	}
	for index, size := range map[int]string{8: "3", 9: "3", 13: "3", 14: "3", 15: "3", 16: "7", 36: "3", 37: "3", 38: "3", 41: "5", 47: "3", 48: "3", 49: "3", 50: "3", 57: "3", 61: "6", 62: "6", 65: "5"} {
		if nativeDefaultsRendererAttr(controls[fmt.Sprintf("par%d", index)][0], "size") != size {
			t.Fatal("original input size lost", index)
		}
	}
	for _, index := range []int{8, 9, 36, 37, 38, 47, 48, 49, 50, 57, 58, 65} {
		label := controls[fmt.Sprintf("par%d", index)][0].Parent.FirstChild
		if label.Data != "label" || label.NextSibling.Data == "br" {
			t.Fatal("original inline field was stacked", index)
		}
	}
	if prefix := controls["par16"][0].PrevSibling; prefix.Type != html.TextNode || prefix.Data != "#" {
		t.Fatal("watermark colour lost original # prefix")
	}
	before, note, after := strings.Index(body, `id="par9"`), strings.Index(body, "[10].[11]网站全局顶部/底部整合至“页面综合排版”"), strings.Index(body, `id="par14"`)
	if before < 0 || note <= before || after <= note {
		t.Fatal("global layout note was moved out of its original group")
	}
	for _, text := range []string{`class="subtitle">网站默认设置`, "电脑上 Ctrl+F 进行搜索", `type="submit" class="btn" value="保 存"`, "其它:是否防盗链，下载文件名带有本站域名等等，由超级管理员配置web.config！"} {
		if !strings.Contains(body, text) {
			t.Fatal("original page content missing", text)
		}
	}
	for _, invented := range []string{"<h1>", "<dl>", "UTF-16", "保存网站默认设置", "原页面提示", "未识别选项", "重新读取</a>"} {
		if strings.Contains(body, invented) {
			t.Fatal("redesigned presentation survived original parity repair", invented)
		}
	}
}

func TestNativeAdminDefaultsRendererRejectsUntrustedBackURL(t *testing.T) {
	for _, path := range []string{"/admin/siteinfo.html", "https://outside.example/", "javascript:alert(1)", "/old.aspx"} {
		p := nativeDefaultsRendererPage()
		p.BackURL = path
		for _, n := range nativeDefaultsRendererNodes(t, NativeAdminDefaults(p)) {
			if n.Type == html.ElementNode && n.Data == "a" {
				t.Fatal("unregistered or unsafe back URL became navigation", path)
			}
		}
	}
}

func TestNativeAdminDefaultsRendererUnknownSelectValuesStaySelected(t *testing.T) {
	for _, field := range []int{0, 3, 19, 33, 51, 52, 56, 63, 66} {
		for _, value := range []string{"", "01", " +1 ", "legacy-99", "&lt;tag&gt;"} {
			t.Run(fmt.Sprintf("%d/%q", field, value), func(t *testing.T) {
				p := nativeDefaultsRendererPage()
				p.Params[field] = value
				controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, NativeAdminDefaults(p)))
				selected := nativeDefaultsRendererSelected(controls[fmt.Sprintf("par%d", field)][0])
				if !slices.Equal(selected, []string{stdhtml.UnescapeString(value)}) {
					t.Fatal("unknown value was silently defaulted", selected)
				}
			})
		}
	}
}

func TestNativeAdminDefaultsRendererEscapesAllDataContexts(t *testing.T) {
	bad := `"><script>alert(1)</script><img src=x onerror=alert(1)>'&`
	p := nativeDefaultsRendererPage()
	p.SiteID, p.MoneyName, p.Token, p.Revision, p.Message = bad, bad, bad, bad, bad
	for field := range p.Params {
		if field != 64 {
			p.Params[field] = bad
		}
	}
	body := NativeAdminDefaults(p)
	nodes := nativeDefaultsRendererNodes(t, body)
	for _, n := range nodes {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "img") {
			t.Fatal("submitted markup became an element")
		}
		for _, attr := range n.Attr {
			if attr.Key == "onerror" || attr.Key == "onclick" {
				t.Fatal("submitted markup became an event handler")
			}
		}
	}
	controls := nativeDefaultsRendererControls(nodes)
	for _, name := range []string{"csrf", "revision", "par10", "par29", "par42"} {
		if nativeDefaultsRendererAttr(controls[name][0], "value") != bad {
			t.Fatal("attribute escaping did not preserve its actual value", name)
		}
	}
	if !slices.Equal(nativeDefaultsRendererSelected(controls["par0"][0]), []string{bad}) || strings.Contains(body, p.Params[64]) {
		t.Fatal("select escaping failed or par64 leaked")
	}
	p.Error, p.Pending = bad, bad
	body = NativeAdminDefaults(p)
	for _, n := range nativeDefaultsRendererNodes(t, body) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "img") {
			t.Fatal("error/pending markup became an element")
		}
	}
}

func TestNativeAdminDefaultsRendererStoredEntitiesAndEmptyValues(t *testing.T) {
	p := nativeDefaultsRendererPage()
	p.Params[10], p.Params[29] = "&lt;b&gt;top&lt;/b&gt;", "&amp;lt;script&amp;gt;"
	p.Params[48], p.Params[58], p.Params[61], p.Params[62] = "0", " ", "", ""
	p.Token, p.Revision = "&amp;opaque", "&lt;opaque"
	controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, NativeAdminDefaults(p)))
	for name, want := range map[string]string{"par10": "<b>top</b>", "par29": "&lt;script&gt;", "par48": "0", "par58": " ", "par61": "", "par62": "", "csrf": p.Token, "revision": p.Revision} {
		if nativeDefaultsRendererAttr(controls[name][0], "value") != want {
			t.Fatal("stored entity decoding or opaque token changed", name)
		}
	}
}

func TestNativeAdminDefaultsRendererUnloadedPendingReadonlyAndMissingProofNeverSubmit(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		change     func(*AdminNativeDefaultsPage)
	}{
		{"unloaded", "尚未读取有效的完整默认参数", func(p *AdminNativeDefaultsPage) { p.Loaded = false }},
		{"unknown protocol", "未知协议，未启用保存", func(p *AdminNativeDefaultsPage) { p.Loaded = false; p.Pending = "未知协议，未启用保存" }},
		{"pending", "存储服务未就绪", func(p *AdminNativeDefaultsPage) { p.Pending = "存储服务未就绪" }},
		{"read only", "当前配置只读", func(p *AdminNativeDefaultsPage) { p.ReadOnly = true }},
		{"missing token", "未取得有效表单令牌", func(p *AdminNativeDefaultsPage) { p.Token = "" }},
		{"missing revision", "未取得配置版本", func(p *AdminNativeDefaultsPage) { p.Revision = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := nativeDefaultsRendererPage()
			tc.change(&p)
			body := NativeAdminDefaults(p)
			for _, n := range nativeDefaultsRendererNodes(t, body) {
				if n.Type == html.ElementNode && (n.Data == "form" || n.Data == "input" || n.Data == "select" || n.Data == "button") {
					t.Fatal("unavailable state offered form controls", n.Data)
				}
			}
			if !strings.Contains(body, tc.want) || strings.Contains(body, p.Params[64]) {
				t.Fatal("missing honest state or leaked server-only data")
			}
			if !p.Loaded && strings.Contains(body, "stored-29") {
				t.Fatal("unloaded/unknown protocol displayed a fabricated config view")
			}
		})
	}
}

func TestNativeAdminDefaultsRendererMessagesOnlyFromConfirmedControllerView(t *testing.T) {
	p := nativeDefaultsRendererPage()
	body := NativeAdminDefaults(p)
	if strings.Contains(body, "更新成功") || strings.Contains(body, "保存成功") {
		t.Fatal("renderer invented a successful write")
	}
	p.Message = "controller-confirmed-save"
	if !strings.Contains(NativeAdminDefaults(p), p.Message) {
		t.Fatal("confirmed controller result not displayed")
	}
	for _, tc := range []struct {
		loaded           bool
		pending, failure string
	}{{false, "", ""}, {true, "pending", ""}, {true, "", "failed"}} {
		p.Loaded, p.Pending, p.Error = tc.loaded, tc.pending, tc.failure
		if strings.Contains(NativeAdminDefaults(p), p.Message) {
			t.Fatal("unloaded/pending/failed view falsely displayed success")
		}
	}
}

func TestNativeAdminDefaultsRendererNativeLinksCompactCSSAndForcedAuditNotice(t *testing.T) {
	p := nativeDefaultsRendererPage()
	p.Params[20], p.Params[30], p.ForceAudit = "/stored-old.aspx", "1", true
	body := NativeAdminDefaults(p)
	nodes := nativeDefaultsRendererNodes(t, body)
	css := false
	for _, n := range nodes {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && nativeDefaultsRendererAttr(n, "href") == "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3" {
			css = true
		}
		if n.Data == "a" && !strings.HasSuffix(nativeDefaultsRendererAttr(n, "href"), ".html") {
			t.Fatal("navigation still used an old page route")
		}
	}
	controls := nativeDefaultsRendererControls(nodes)
	if !css || !strings.Contains(body, "不能关闭内容审核") || !slices.Equal(nativeDefaultsRendererSelected(controls["par30"][0]), []string{"1"}) {
		t.Fatal("compact CSS or forced-audit display missing")
	}
	if nativeDefaultsRendererAttr(controls["par20"][0], "value") != p.Params[20] {
		t.Fatal("business data was mechanically changed to a new extension")
	}
}
