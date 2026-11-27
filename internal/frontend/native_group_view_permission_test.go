package frontend

import (
	"bytes"
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Authored ordinary tests, NOTRUN. No real store, service or network is used.
func groupViewPermissionFixture(version string) GroupViewPermissionView {
	ordered := func(text string) *MyFileDisplayContent {
		return &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: text}}}
	}
	list := &GroupViewPermissionList{
		Subtitle: ordered("actual-class-title"), CurrentToID: "102", CurrentToIDNameRaw: "raw/current/RawCurrent", CurrentIdentity: ordered("actual-showImg-current"),
		Definitions: []GroupViewPermissionDefinition{{"102", "raw/RawDefinition"}, {"102", "raw/RawDefinition"}, {"104", "raw/Other"}},
		Search:      GroupViewPermissionSearch{ActionURL: GroupViewPermissionPath + "?siteid=1000&classid=0&toid=102", Method: http.MethodPost, HiddenFields: []NativeHiddenField{{"action", "search"}, {"siteid", "1000"}, {"classid", "0"}, {"csrf", "FIXTURE-NOT-A-CREDENTIAL"}}},
		LinkTOP:     &HomepageContent{Template: `<div class="actual-top">{{index .Values "text"}}</div>`, Values: map[string]string{"text": "actual-linkTOP"}},
		LinkURL:     &HomepageContent{Template: `<a href="{{index .Values "url"}}">{{index .Values "text"}}</a>`, Values: map[string]string{"url": GroupViewPermissionPath + "?siteid=1000&page=2", "text": "actual-linkURL"}},
		Rows:        []GroupViewPermissionRow{{IndexText: "7", ClassID: "11", URL: "/wapindex.html?siteid=1000&classid=11", Name: ordered("actual-column-one")}, {IndexText: "-2", ClassID: "12", URL: "/wapindex.html?siteid=1000&classid=12", Name: ordered("actual-column-two")}},
		UpURL:       "/bbs/togroupinfo.html?siteid=1000", HomeURL: "/wapindex.html?siteid=1000&classid=0",
	}
	if version == "1" {
		list.Search.Method = http.MethodGet
		list.Search.HiddenFields = []NativeHiddenField{{"action", "class"}, {"siteid", "1000"}, {"classid", "0"}}
		list.VersionSwitchConfirmed = true
	}
	return GroupViewPermissionView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "fixture-native-site", Lang: "0"}, SourceVersion: version, Outcome: GroupViewPermissionReady, OriginalDisplayConfirmed: true, List: list}
}

func groupViewPermissionHTML(t *testing.T, v GroupViewPermissionView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderGroupViewPermissionPage(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func groupViewPermissionBody(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, `<main id="main"`)
	end := strings.Index(body, "</main>")
	if start < 0 || end < start {
		t.Fatal("native complete body is missing")
	}
	return body[start : end+len("</main>")]
}

func groupViewPermissionOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	at := 0
	for _, part := range parts {
		next := strings.Index(body[at:], part)
		if next < 0 {
			t.Fatalf("original order missing %q", part)
		}
		at += next + len(part)
	}
}

func TestGroupViewPermissionModernWholeOriginalBody(t *testing.T) {
	v := groupViewPermissionFixture("2")
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	groupViewPermissionOrder(t, body, `class="subtitle"`, "actual-class-title", `class="content"`, `<form name="f" aciont="`, `method="post"`, `name="toid"`, "102_RawCurrent", "102_RawDefinition", "104_Other", "0_\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)", `name="action" value="search"`, `name="siteid"`, `name="classid"`, `name="csrf"`, `type="submit" name="g" class="btn"`, "actual-showImg-current", "actual-linkTOP", `class="line1">7.`, "actual-column-one", `class="line2">-2.`, "actual-column-two", "actual-linkURL", `class="btBox"><div class="bt2">`, "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875")
	for _, forbidden := range []string{`type="checkbox"`, `type="radio"`, `name="sid"`, ".aspx", "LegacyFlow", "\u4fdd\u5b58\u6743\u9650"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("permission list gained a non-source control %q", forbidden)
		}
	}
	if strings.Count(body, "<form ") != 1 || strings.Contains(body, `<form name="f" action=`) {
		t.Fatal("original single form or aciont typo was normalized")
	}
}

func TestGroupViewPermissionModernKeepsRawDuplicateOptions(t *testing.T) {
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, groupViewPermissionFixture("2")))
	if strings.Count(body, `<option value="102">`) != 3 || strings.Count(body, "102_RawDefinition") != 2 || strings.Count(body, "<option ") != 5 || strings.Contains(body, "selected") {
		t.Fatal("current first option, raw duplicate definitions or source option selection changed")
	}
	if strings.Contains(body, "102_actual-showImg-current") || strings.Contains(body, "raw/current/") {
		t.Fatal("raw last slash option labels were replaced by showImg or full path")
	}
}

func TestGroupViewPermissionTEXTWholeOriginalGETAndParagraph(t *testing.T) {
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, groupViewPermissionFixture("1")))
	groupViewPermissionOrder(t, body, `method="get"`, `accept-charset="utf-8"`, `name="action" value="class"`, `name="siteid"`, `name="classid"`, `<p align="left">`, `name="toid"`, `<option value="102" selected>102_RawDefinition`, "104_Other", `type="submit"`, "-----------<br/>", "actual-showImg-current", "-----------<br/>", "actual-linkTOP", `7.<a href=`, "actual-column-one</a><br/>", `-2.<a href=`, "actual-column-two</a><br/>", "actual-linkURL", "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875", "</p>")
	if strings.Count(body, `<option value="102"`) != 2 || strings.Count(body, " selected") != 1 || strings.Contains(body, "102_RawCurrent") || strings.Contains(body, `method="post"`) || strings.Contains(body, `name="csrf"`) || strings.Contains(body, `class="line1"`) || strings.Contains(body, "actual-class-title") {
		t.Fatal("TEXT gained modern first option/subtitle/POST/div rows or private query token")
	}
	if strings.Contains(body, "<go") || strings.Contains(body, "<postfield") || strings.Contains(body, "<wml") {
		t.Fatal("native TEXT still uses WML runtime controls")
	}
}

func TestGroupViewPermissionTEXTSearchAndRealPaginationFormsStayIndependent(t *testing.T) {
	v := groupViewPermissionFixture("1")
	v.List.LinkURL = &HomepageContent{Template: `<form id="actual-pagination-form" name="go" method="get" action="/bbs/togroupview.html?siteid=1000"><input type="text" name="page" value="2"><input type="submit" name="go" value="actual-page-go"></form>`}
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	groupViewPermissionOrder(t, body, `id="group-view-permission-text-search"`, `</form>`, `<p align="left">`, `name="toid" form="group-view-permission-text-search"`, "actual-column-two", `id="actual-pagination-form"`, "actual-page-go", "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875", "</p>")
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	forms, selector, pageControl := 0, false, false
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "form" {
				forms++
				for parent := n.Parent; parent != nil; parent = parent.Parent {
					if parent.Type == html.ElementNode && parent.Data == "form" {
						t.Fatal("real pagination nested inside identity search")
					}
				}
			}
			if n.Data == "select" && nodeAttr(n, "name") == "toid" {
				selector = nodeAttr(n, "form") == "group-view-permission-text-search"
			}
			if n.Data == "input" && nodeAttr(n, "name") == "page" {
				for parent := n.Parent; parent != nil; parent = parent.Parent {
					if parent.Data == "form" {
						pageControl = nodeAttr(parent, "id") == "actual-pagination-form"
						break
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	if forms != 2 || !selector || !pageControl {
		t.Fatal("search association or actual pagination form/owner was lost")
	}
}

func TestGroupViewPermissionNullDefinitionsDifferFromEmpty(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := groupViewPermissionFixture(version)
		v.List.Definitions = []GroupViewPermissionDefinition{}
		if strings.Contains(groupViewPermissionHTML(t, v), "\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b") {
			t.Fatal("nonnull empty definitions became source null")
		}
		v.List.Definitions = nil
		v.List.DefinitionsNull = true
		body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
		if !strings.Contains(body, "<option value=\"\">\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b</option>") || !strings.Contains(body, "0_\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)") {
			t.Fatal("source null option or unconditional all-identities option was lost")
		}
	}
}

func TestGroupViewPermissionNullRowsDifferFromEmpty(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := groupViewPermissionFixture(version)
		v.List.Rows = []GroupViewPermissionRow{}
		if strings.Contains(groupViewPermissionHTML(t, v), "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal("nonnull empty columns became source null")
		}
		v.List.Rows = nil
		v.List.RowsNull = true
		if !strings.Contains(groupViewPermissionHTML(t, v), "\u6682\u65e0\u8bb0\u5f55\uff01") {
			t.Fatal("real null column message lost")
		}
	}
}

func TestGroupViewPermissionRejectsContradictoryNullFlags(t *testing.T) {
	for _, mutate := range []func(*GroupViewPermissionView){func(v *GroupViewPermissionView) { v.List.DefinitionsNull = true }, func(v *GroupViewPermissionView) { v.List.RowsNull = true }, func(v *GroupViewPermissionView) { v.List.Definitions = nil }, func(v *GroupViewPermissionView) { v.List.Rows = nil }} {
		v := groupViewPermissionFixture("2")
		mutate(&v)
		if err := ValidateGroupViewPermissionView(v); err == nil {
			t.Fatal("ambiguous null/nonnull source state accepted")
		}
	}
}

func TestGroupViewPermissionCurrentZeroDoesNotCallShowImg(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := groupViewPermissionFixture(version)
		v.List.CurrentToID = "0"
		v.List.CurrentIdentity = nil
		body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
		if !strings.Contains(body, "\u5f53\u524d\u60a8\u6240\u9009\u7684\u8eab\u4efd\u4e3a:\u6240\u6709\u8eab\u4efd") || strings.Contains(body, "actual-showImg-current") {
			t.Fatal("source toid=0 branch was formatted or changed")
		}
	}
}

func TestGroupViewPermissionOrderedFormattingAndRawEscaping(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.List.CurrentToIDNameRaw = "raw/last<&>"
	v.List.CurrentIdentity = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "before<&>"}, {Image: &MyFileDisplayImage{URL: "/fixture/identity.gif", Alt: ""}}, {Text: "after<&>"}}}
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	groupViewPermissionOrder(t, body, "102_last&lt;&amp;&gt;", "before&lt;&amp;&gt;", `<img src="/fixture/identity.gif" alt="">`, "after&lt;&amp;&gt;")
	if strings.Contains(body, "102_before") || strings.Contains(body, "before<&>") {
		t.Fatal("safe formatter output escaped incorrectly or replaced raw option data")
	}
	v.List.CurrentIdentity = nil
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("unresolved current showImg silently omitted")
	}
}

func TestGroupViewPermissionRowNumbersRemainProducerResults(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.List.Rows[0].IndexText = "9223372036854775807"
	v.List.Rows[1].IndexText = "-9223372036854775808"
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	if !strings.Contains(body, `class="line1">9223372036854775807.`) || !strings.Contains(body, `class="line2">-9223372036854775808.`) {
		t.Fatal("frontend recomputed or normalized source index + kk")
	}
}

func TestGroupViewPermissionOriginalLanguageTitles(t *testing.T) {
	for _, item := range []struct{ lang, title, search string }{{"0", "\u5141\u8bb8\u8bbf\u95ee\u680f\u76ee", "\u641c\u7d22"}, {"1", "\u6587\u7ae0\u5167\u5bb9\u5ba1\u6838", "\u641c\u7d22"}, {"en", "Check Content of the bbs", "Search"}} {
		v := groupViewPermissionFixture("2")
		v.Lang = item.lang
		body := groupViewPermissionHTML(t, v)
		if !strings.Contains(body, item.title) || !strings.Contains(body, `name="g" class="btn" value="`+item.search+`"`) {
			t.Fatal("source GetLang alternatives changed")
		}
	}
}

func TestGroupViewPermissionActualTEXTVersionSwitchOrEmpty(t *testing.T) {
	v := groupViewPermissionFixture("1")
	v.List.VersionSwitch = &HomepageContent{Template: `<a href="{{index .Values "url"}}">actual-GetVS</a>`, Values: map[string]string{"url": GroupViewPermissionPath + "?siteid=1000&ver=2"}}
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	groupViewPermissionOrder(t, body, "\u8fd4\u56de\u9996\u9875", "actual-GetVS", "</p>")
	v.List.VersionSwitch = nil
	if strings.Contains(groupViewPermissionHTML(t, v), "actual-GetVS") {
		t.Fatal("empty real GetVS produced a synthetic switch")
	}
	v.List.VersionSwitchConfirmed = false
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("missing GetVS projection was treated as real empty")
	}
	v = groupViewPermissionFixture("2")
	v.List.VersionSwitchConfirmed = true
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("modern branch acquired source TEXT GetVS")
	}
}

func TestGroupViewPermissionDefaultERRORFollowsWholeBody(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.Error = &HomepageContent{Template: `<div class="actual-error">{{index .Values "message"}}</div>`, Values: map[string]string{"message": "actual-ERROR<&>"}}
	body := groupViewPermissionHTML(t, v)
	groupViewPermissionOrder(t, body, "actual-linkTOP", "actual-linkURL", "\u8fd4\u56de\u9996\u9875", "actual-ERROR&lt;&amp;&gt;", "</main>", `data-native-slot="footer"`)
}

func TestGroupViewPermissionCustomEndSkipsOuterERROR(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.Error = &HomepageContent{Template: `<a href="/legacy.aspx">must-not-be-evaluated</a>`}
	v.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div class="actual-custom-view">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
	body := groupViewPermissionHTML(t, v)
	if !strings.Contains(body, "actual-custom-view") || !strings.Contains(body, "actual-column-one") || strings.Contains(body, "must-not-be-evaluated") || strings.Contains(body, "legacy.aspx") {
		t.Fatal("custom source Response.End lost body or evaluated outer ERROR")
	}
	v = groupViewPermissionFixture("1")
	v.CustomLayout = &NativePageLayout{Template: "unused"}
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("TEXT gained nonexistent ShowWEB_view branch")
	}
}

func TestGroupViewPermissionCustomEndKeepsTwoReturnsButNoShowDown(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.Error = &HomepageContent{Template: `<span>actual-tail-ERROR</span>`}
	v.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
	body := groupViewPermissionHTML(t, v)
	main := groupViewPermissionBody(t, body)
	groupViewPermissionOrder(t, main, `class="btBox"><div class="bt2">`, `href="/bbs/togroupinfo.html?siteid=1000"`, "\u8fd4\u56de\u4e0a\u7ea7", `href="/wapindex.html?siteid=1000&amp;classid=0"`, "\u8fd4\u56de\u9996\u9875")
	tail := body[strings.Index(body, "</main>")+len("</main>"):]
	if !strings.Contains(tail, `data-original-response-end="true"`) || strings.Contains(tail, "<a ") || strings.Contains(body, "actual-tail-ERROR") {
		t.Fatal("custom End lost pre-End returns or appended default footer/home/ERROR")
	}
}

func TestGroupViewPermissionDenialUsesOnlyActualPublicMessage(t *testing.T) {
	v := GroupViewPermissionView{PageContext: groupViewPermissionFixture("2").PageContext, SourceVersion: "2", Outcome: GroupViewPermissionDenied, OriginalDisplayConfirmed: true, Message: "actual-public-denial<&>"}
	body := groupViewPermissionBody(t, groupViewPermissionHTML(t, v))
	if !strings.Contains(body, "actual-public-denial&lt;&amp;&gt;") || strings.Contains(body, "<form") || strings.Contains(body, "actual-showImg") {
		t.Fatal("denial swallowed or private list/form leaked")
	}
	for _, mutate := range []func(*GroupViewPermissionView){func(x *GroupViewPermissionView) { x.List = groupViewPermissionFixture("2").List }, func(x *GroupViewPermissionView) { x.Error = &HomepageContent{Template: "wrong-tail"} }, func(x *GroupViewPermissionView) { x.CustomLayout = &NativePageLayout{Template: "wrong-custom"} }, func(x *GroupViewPermissionView) { x.Message = "" }} {
		copy := v
		mutate(&copy)
		if err := ValidateGroupViewPermissionView(copy); err == nil {
			t.Fatal("denial accepted private body or fabricated fallback")
		}
	}
}

func TestGroupViewPermissionRejectsForeignLegacyAndPrivateURLs(t *testing.T) {
	for _, bad := range []string{"https://example.invalid/bbs/togroupview.html?siteid=1000", "//example.invalid/bbs/togroupview.html", "/bbs/togroupview.aspx?siteid=1000", GroupViewPermissionPath + "?siteid=2000", GroupViewPermissionPath + "?siteid=1000&SID=private", GroupViewPermissionPath + "?siteid=1000&csrf=private", GroupViewPermissionPath + "?siteid=1000&token=private", GroupViewPermissionPath + "#fragment"} {
		v := groupViewPermissionFixture("2")
		v.List.Search.ActionURL = bad
		if err := ValidateGroupViewPermissionView(v); err == nil {
			t.Fatalf("unsafe target accepted: %q", bad)
		}
	}
}

func TestGroupViewPermissionOriginalHiddenOrderAndCSRFBoundary(t *testing.T) {
	for _, mutate := range []func(*GroupViewPermissionView){func(v *GroupViewPermissionView) {
		v.List.Search.HiddenFields[0], v.List.Search.HiddenFields[1] = v.List.Search.HiddenFields[1], v.List.Search.HiddenFields[0]
	}, func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[0].Value = "mod" }, func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[3].Value = "" }, func(v *GroupViewPermissionView) { v.List.Search.HiddenFields[3].Name = "sid" }, func(v *GroupViewPermissionView) {
		v.List.Search.HiddenFields = append(v.List.Search.HiddenFields, NativeHiddenField{"toid", "102"})
	}, func(v *GroupViewPermissionView) { v.List.Search.Method = http.MethodGet }} {
		v := groupViewPermissionFixture("2")
		mutate(&v)
		if err := ValidateGroupViewPermissionView(v); err == nil {
			t.Fatal("modern original field/POST/native csrf boundary changed")
		}
	}
	v := groupViewPermissionFixture("1")
	v.List.Search.HiddenFields = append(v.List.Search.HiddenFields, NativeHiddenField{"csrf", "GET-private"})
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("TEXT GET exposed a CSRF credential")
	}
}

func TestGroupViewPermissionRejectsUnconfirmedOrIncompleteDisplay(t *testing.T) {
	for _, mutate := range []func(*GroupViewPermissionView){func(v *GroupViewPermissionView) { v.SourceVersion = "" }, func(v *GroupViewPermissionView) { v.OriginalDisplayConfirmed = false }, func(v *GroupViewPermissionView) { v.Outcome = "OK" }, func(v *GroupViewPermissionView) { v.List = nil }, func(v *GroupViewPermissionView) { v.List.Subtitle = nil }, func(v *GroupViewPermissionView) { v.List.Rows[0].Name = nil }, func(v *GroupViewPermissionView) { v.Message = "not-a-ready-source-slot" }} {
		v := groupViewPermissionFixture("2")
		mutate(&v)
		if err := ValidateGroupViewPermissionView(v); err == nil {
			t.Fatal("incomplete backend display silently synthesized")
		}
	}
}

func TestGroupViewPermissionExactColumnAndReturnRoles(t *testing.T) {
	for _, mutate := range []func(*GroupViewPermissionView){func(v *GroupViewPermissionView) { v.List.Rows[0].URL = "/wapindex.html?siteid=1000&classid=12" }, func(v *GroupViewPermissionView) { v.List.Rows[0].URL += "&toid=102" }, func(v *GroupViewPermissionView) { v.List.UpURL = "/bbs/smalltypelist.html?siteid=1000" }, func(v *GroupViewPermissionView) { v.List.HomeURL = "/wapindex.html?siteid=1000&classid=11" }, func(v *GroupViewPermissionView) { v.List.HomeURL = "" }} {
		v := groupViewPermissionFixture("2")
		mutate(&v)
		if err := ValidateGroupViewPermissionView(v); err == nil {
			t.Fatal("original row/up/home role was guessed, expanded or omitted")
		}
	}
}

func TestGroupViewPermissionNoPendingPaginationOrUnsafeFormatter(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.List.LinkURL = &HomepageContent{Template: `<span aria-disabled="true">fake-page</span>`}
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("pending fake navigation accepted")
	}
	v = groupViewPermissionFixture("2")
	v.List.LinkTOP = &HomepageContent{Template: `<a href="https://example.invalid/">foreign-page</a>`}
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("external permission pagination accepted")
	}
	v = groupViewPermissionFixture("2")
	v.List.CurrentIdentity = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Image: &MyFileDisplayImage{URL: "/fixture/identity.gif?sid=private"}}}}
	if err := ValidateGroupViewPermissionView(v); err == nil {
		t.Fatal("private formatter image query accepted")
	}
}

func TestGroupViewPermissionRenderingDoesNotMutateProducerData(t *testing.T) {
	v := groupViewPermissionFixture("2")
	before := groupViewPermissionFixture("2")
	_ = groupViewPermissionHTML(t, v)
	_ = groupViewPermissionHTML(t, v)
	if !reflect.DeepEqual(v, before) {
		t.Fatal("render mutated provider-owned source fields")
	}
}

func TestGroupViewPermissionCancelledAndNilRenderContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, x := range []context.Context{nil, ctx} {
		if body, err := RenderGroupViewPermissionHTML(x, groupViewPermissionFixture("2")); err == nil || body != nil {
			t.Fatal("invalid render context emitted a page")
		}
	}
}

func TestGroupViewPermissionInvalidDisplayEmitsNoPartialBody(t *testing.T) {
	v := groupViewPermissionFixture("2")
	v.List.Rows[1].URL = "/legacy.aspx"
	var out bytes.Buffer
	if err := RenderGroupViewPermissionPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("invalid later row leaked a partial original page")
	}
}
