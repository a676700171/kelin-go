package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func nativeHeaderTestSources() (string, string) {
	return `<header class="aside-left header" id="header"><div class="logo"><a href="/"><img src="/UploadFiles/77/logo.jpeg" alt="logo"></a></div><div onclick="stored()"><script>stored()</script>[nologins]<a href="/waplogin.aspx?siteid=77">account</a>[/nologins]</div></header>`,
		`<div class="partners"><a href="https://partner.test/">not menu</a></div><footet><a href="/wapindex-77-2.html">not menu</a></footet><aside id="aside">[logins]<div class="xk_usercd"><a href="/myfile.aspx?siteid=77&amp;sid=PRIVATE">private</a></div>[/logins]<div class="nv"><ul><li><a href="/wapindex.aspx?siteid=77">Home</a></li><li><a href="/wapindex-77-8.html">Column</a></li><li><a href="/utility/IP/">IP</a></li><li><a href="#">Help</a></li></ul></div></aside>`
}

func TestNativeMemberHeaderCapturedProjection(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "native_member_header_capture_20261116.json"))
	if err != nil {
		t.Fatal(err)
	}
	var capture struct{ Top, Down string }
	if err := json.Unmarshal(data, &capture); err != nil {
		t.Fatal(err)
	}
	header, err := nativeMemberHeaderPresentation(capture.Top, capture.Down, "1000")
	if err != nil {
		t.Fatal(err)
	}
	if header.LogoURL != "/UploadFiles/1000/2025/09/24/1000_2324490.jpeg" || header.LogoAlt != "logo" {
		t.Fatal("captured logo was replaced", header)
	}
	want := []string{"\u7f51\u7ad9\u9996\u9875", "\u6211\u7684\u5bb6\u65cf", "\u5728\u7ebf\u6e38\u620f", "\u6211\u7684\u7ea6\u4f1a", "IP\u67e5\u8be2", "\u4eca\u65e5\u7b7e\u5230", "\u6211\u7684\u76f8\u518c", "\u5bb6\u5ead\u6c7d\u8f66", "\u8bba\u575b\u4e2d\u5fc3", "\u5ba2\u670d\u4e2d\u5fc3"}
	var labels []string
	for _, item := range header.Menu {
		labels = append(labels, item.Label)
		parsed, err := url.Parse(item.URL)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(item.URL, ".aspx") || parsed.Query().Has("sid") {
			t.Fatal("stored route or SID escaped into public menu", item)
		}
	}
	if !reflect.DeepEqual(labels, want) || header.Menu[1].URL != "/wapindex.html?classid=881&siteid=1000" || header.Menu[4].URL != "" || header.Menu[4].PendingReason == "" || header.Menu[9].PendingReason == "" {
		t.Fatal("captured menu lost order, canonical target or pending labels", header.Menu)
	}
	if err := frontend.ValidateNativeHeaderPresentation(header); err != nil {
		t.Fatal(err)
	}
	if header.Search == nil || header.Search.SubmitURL != frontend.SearchPath || header.Search.ClassID != "0" ||
		header.GuestAccountLabels == nil || header.GuestAccountLabels.Login != "\u767b \u5f55" || header.GuestAccountLabels.Registration != "\u6ce8 \u518c" || len(header.ThirdParty) != 2 {
		t.Fatal("captured search/account fields were left disconnected", header)
	}
}

func TestNativeMemberHeaderProjectionIsTypedAndSiteScoped(t *testing.T) {
	top, down := nativeHeaderTestSources()
	header, err := nativeMemberHeaderPresentation(top, down, "77")
	if err != nil || header == nil || header.LogoURL != "/UploadFiles/77/logo.jpeg" || len(header.Menu) != 4 {
		t.Fatal(header, err)
	}
	if header.Menu[0].URL != "/wapindex.html?classid=0&siteid=77" || header.Menu[1].URL != "/wapindex.html?classid=8&siteid=77" {
		t.Fatal("source targets were hardcoded to another site", header.Menu)
	}
	data, err := json.Marshal(header)
	if err != nil || strings.Contains(string(data), "PRIVATE") || strings.Contains(string(data), "stored") || strings.Contains(string(data), "not menu") {
		t.Fatal("nonprojected source entered typed output", string(data), err)
	}
	top2 := strings.ReplaceAll(top, "/UploadFiles/77/logo.jpeg", "/Assets/other.png")
	down2 := strings.ReplaceAll(down, "77", "88")
	other, err := nativeMemberHeaderPresentation(top2, down2, "88")
	if err != nil || other.LogoURL != "/Assets/other.png" || other.Menu[1].URL != "/wapindex.html?classid=8&siteid=88" {
		t.Fatal("second site inherited first source", other, err)
	}
	other.Menu[0].Label = "changed"
	if header.Menu[0].Label != "Home" {
		t.Fatal("separate presentations alias menu state")
	}
}

func TestNativeMemberHeaderPreservesDuplicateOriginalEntries(t *testing.T) {
	top, down := nativeHeaderTestSources()
	entry := `<li><a href="/wapindex.aspx?siteid=77">Home</a></li>`
	down = strings.Replace(down, entry, entry+entry, 1)
	header, err := nativeMemberHeaderPresentation(top, down, "77")
	if err != nil || len(header.Menu) != 5 || header.Menu[0] != header.Menu[1] {
		t.Fatal("legitimate repeat menu entry was deduplicated", header, err)
	}
}

func TestNativeMemberHeaderEmptyAndMissingSources(t *testing.T) {
	top, down := nativeHeaderTestSources()
	header, err := nativeMemberHeaderPresentation(" \r\n", "", "77")
	if err != nil || header != nil {
		t.Fatal("empty configured chrome invented a header", header, err)
	}
	for _, inputs := range [][2]string{{"", down}, {top, ""}, {top + top, down}, {strings.Replace(top, `class="logo"`, `class="other"`, 1), down}, {top, down + down}, {strings.Replace(top, ` alt="logo"`, "", 1), down}} {
		if header, err := nativeMemberHeaderPresentation(inputs[0], inputs[1], "77"); !errors.Is(err, ErrNativeMemberPagePending) || header != nil {
			t.Fatal("missing or ambiguous source returned a partial/header fallback", header, err)
		}
	}
	for _, site := range []string{"", "0", "not-a-number", "-1", "77&sid=private"} {
		if header, err := nativeMemberHeaderPresentation(top, down, site); err == nil || header != nil {
			t.Fatal("invalid selected site accepted", site, header, err)
		}
	}
}

func TestNativeMemberHeaderRejectsInvalidProjectedValues(t *testing.T) {
	top, down := nativeHeaderTestSources()
	for _, logo := range []string{"https://outside.test/logo.png", "//outside.test/logo.png", "/a/../logo.png", "/logo.aspx", "/logo.png?sid=x", "javascript:stored()", "/logo.png#x", "/[sid].png", "/logo.png\r\nHeader:x"} {
		bad := strings.Replace(top, "/UploadFiles/77/logo.jpeg", logo, 1)
		if header, err := nativeMemberHeaderPresentation(bad, down, "77"); err == nil || header != nil {
			t.Fatal("invalid projected logo accepted", logo, header, err)
		}
	}
	for _, target := range []string{"/wapindex.aspx?siteid=88", "/wapindex-88-8.html", "/wapindex.aspx?siteid=77&amp;SID=", "/unknown.aspx?password=p", "/unknown.html?backurl=%2Fwapindex.html%3Fsid%3Dprivate", "javascript:stored()", "//outside.test/x.html", "https://outside.test/x.html", "/a/../wapindex.html", "/wapindex.html?siteid=77&amp;SiteID=77", "/wapindex.html?classid=0&amp;ClassID=1", "/[sid].html"} {
		bad := strings.Replace(down, "/wapindex.aspx?siteid=77", target, 1)
		if header, err := nativeMemberHeaderPresentation(top, bad, "77"); err == nil || header != nil {
			t.Fatal("private/foreign/invalid public target accepted", target, header, err)
		}
	}
	for _, source := range []string{strings.Repeat("x", nativeLayoutMaxSource+1), string([]byte{0xff}), "{{.Private}}", "<% stored %>"} {
		if header, err := nativeMemberHeaderPresentation(source, down, "77"); err == nil || header != nil {
			t.Fatal("invalid source accepted", header, err)
		}
	}
}

func TestNativeMemberHeaderIgnoresStoredBehaviorAndEscapesText(t *testing.T) {
	top, down := nativeHeaderTestSources()
	top = strings.Replace(top, `alt="logo"`, `alt="&lt;b&gt;logo&lt;/b&gt;" onerror="stored()"`, 1)
	down = strings.Replace(down, ">Home</a>", ` onclick="stored()">&lt;b&gt;Home&lt;/b&gt;<script>stored()</script></a>`, 1)
	header, err := nativeMemberHeaderPresentation(top, down, "77")
	if err != nil || header.LogoAlt != "<b>logo</b>" || header.Menu[0].Label != "<b>Home</b>" {
		t.Fatal("typed text was executed/stripped or nonprojected behavior blocked source", header, err)
	}
}

func nativeHeaderInteractionTestSources() (string, string) {
	top, down := nativeHeaderTestSources()
	search := `<div class="search-box"><form id="search-form" method="get" action="/bbs/book_search.aspx?siteid=77&amp;classid=876"><input type="hidden" name="siteid" value="77"><input type="hidden" name="classid" value="0"><input type="hidden" name="action" value="search"><input type="hidden" name="type" value="title"><input type="text" name="key"></form></div>`
	guest := `<div class="xk_sver"><li><a href="/waplogin.aspx?siteid=77&amp;classid=0"><img src="/Template/default/img/dl.png"><br> Original Login </a></li><y><a href="/wapindex.aspx?siteid=77&amp;classid=912"><img src="/Template/default/img/zc.png"><br> Original Registration </a></y></div>`
	third := `<div class="xk_sverqq"><li><a href="#"><img src="/Template/default/img/qq.png"> Original QQ </a></li><y><a href="#"><img src="/Template/default/img/wx.png"> Original Weixin </a></y></div>`
	top = strings.Replace(top, "</header>", search+"</header>", 1)
	down = strings.Replace(down, `<div class="nv">`, guest+third+`<div class="nv">`, 1)
	return top, down
}

func nativeHeaderFullCaptureSources(t *testing.T) (string, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "native_member_chrome_wml_20261116.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "A3776950C2AEB6E520E95389E429AA69E8C4A9A5B216BC7A635EF865321D0369" {
		t.Fatal("full original chrome source fixture changed")
	}
	blocks := make(map[int64]string, 2)
	for _, line := range bytes.Split(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			ID      int64  `json:"id"`
			Owner   int64  `json:"userid"`
			Content string `json:"book_content2"`
		}
		if err := json.Unmarshal(line, &row); err != nil || row.Owner != 1000 || row.ID != 267 && row.ID != 313 || blocks[row.ID] != "" {
			t.Fatal("original full source framing/ownership changed", row, err)
		}
		blocks[row.ID] = row.Content
	}
	if len(blocks) != 2 || !strings.Contains(blocks[313], "<footet>") || !strings.Contains(blocks[313], "[/logins]") {
		t.Fatal("header interaction replay is not the complete captured source")
	}
	return blocks[267], blocks[313]
}

func TestNativeMemberHeaderFullSourceSearchGuestAndThirdParty(t *testing.T) {
	top, down := nativeHeaderFullCaptureSources(t)
	header, err := nativeMemberHeaderPresentation(top, down, "1000")
	if err != nil || header == nil {
		t.Fatal(header, err)
	}
	if header.Search == nil || header.Search.SubmitURL != frontend.SearchPath || header.Search.ClassID != "0" {
		t.Fatal("Book_Search was remapped to Book_List, action876 or the current class", header.Search)
	}
	if header.GuestAccountLabels == nil || header.GuestAccountLabels.Login != "\u767b \u5f55" || header.GuestAccountLabels.Registration != "\u6ce8 \u518c" {
		t.Fatal("original guest account labels were replaced", header.GuestAccountLabels)
	}
	want := []frontend.NativeHeaderThirdParty{{Provider: "qq", Label: "\u4f7f\u7528QQ\u53f7\u767b\u5f55"}, {Provider: "weixin", Label: "\u4f7f\u7528\u5fae\u4fe1\u767b\u5f55"}}
	if len(header.ThirdParty) != len(want) {
		t.Fatal("original third party group was dropped", header.ThirdParty)
	}
	for i, item := range header.ThirdParty {
		if item.Provider != want[i].Provider || item.Label != want[i].Label || item.URL != "" || item.PendingReason == "" {
			t.Fatal("original # entry was renamed, removed or falsely enabled", i, item)
		}
	}
	if target, err := url.Parse(header.Search.SubmitURL); err != nil || target.RawQuery != "" || target.Path != frontend.SearchPath {
		t.Fatal("raw source query leaked into canonical GET form", target, err)
	}
}

func TestNativeMemberHeaderSearchKeepsHiddenClassNotActionClass(t *testing.T) {
	top, down := nativeHeaderInteractionTestSources()
	for _, class := range []string{"0", "8", "0008"} {
		source := strings.Replace(top, `name="classid" value="0"`, `name="classid" value="`+class+`"`, 1)
		header, err := nativeMemberHeaderPresentation(source, down, "77")
		want := "8"
		if class == "0" {
			want = "0"
		}
		if err != nil || header == nil || header.Search == nil || header.Search.SubmitURL != frontend.SearchPath || header.Search.ClassID != want {
			t.Fatal("hidden source selector was replaced with action876", class, header, err)
		}
	}
	// Shared selected-source tenant constants are display input, not a new
	// outgoing tenant. Search carries no site value; PageContext supplies it.
	top = strings.ReplaceAll(top, "siteid=77", "siteid=1000")
	top = strings.ReplaceAll(top, `name="siteid" value="77"`, `name="siteid" value="1000"`)
	header, err := nativeMemberHeaderPresentation(top, down, "77")
	if err != nil || header.Search.SubmitURL != frontend.SearchPath || strings.Contains(header.Search.SubmitURL, "1000") {
		t.Fatal("shared source search tenant became page authority", header, err)
	}
}

func TestNativeMemberHeaderLeadingZeroSiteKeepsNumericScopeAndOriginalText(t *testing.T) {
	top, down := nativeHeaderInteractionTestSources()
	for _, selected := range []string{"077", "+77", " 77 "} {
		header, err := nativeMemberHeaderPresentation(top, down, selected)
		if err != nil || header == nil || header.Search == nil || header.Search.ClassID != "0" {
			t.Fatal("parser added a canonical-text site admission rule", selected, header, err)
		}
		for i, class := range []string{"0", "8"} {
			query, err := url.Parse(header.Menu[i].URL)
			if err != nil || query.Query().Get("siteid") != selected || query.Query().Get("classid") != class || query.Query().Has("sid") {
				t.Fatal("numeric scope did not preserve selected site text", selected, header.Menu[i], err)
			}
		}
	}
	top, down = nativeHeaderFullCaptureSources(t)
	if header, err := nativeMemberHeaderPresentation(top, down, "01000"); err != nil || header == nil || header.Menu[1].URL != "/wapindex.html?classid=881&siteid=01000" {
		t.Fatal("full captured canonical1000 source rejected equivalent selected01000", header, err)
	}
}

func TestNativeMemberHeaderInteractionRejectsInvalidSourceFields(t *testing.T) {
	top, down := nativeHeaderInteractionTestSources()
	for _, source := range []string{
		strings.Replace(top, `method="get"`, `method="post"`, 1),
		strings.Replace(top, `method="get"`, `method="get" method="post"`, 1),
		strings.Replace(top, `/bbs/book_search.aspx?siteid=77&amp;classid=876`, `/bbs/book_list.aspx?siteid=77`, 1),
		strings.Replace(top, `/bbs/book_search.aspx?siteid=77&amp;classid=876`, `/bbs/book_search.aspx?siteid=77&amp;SID=`, 1),
		strings.Replace(top, `/bbs/book_search.aspx?siteid=77&amp;classid=876`, `/bbs/book_search.aspx?siteid=77&amp;classid=0&amp;ClassID=876`, 1),
		strings.Replace(top, `name="classid" value="0"`, `name="classid" value="-1"`, 1),
		strings.Replace(top, `name="classid" value="0"`, `name="classid" value="invalid"`, 1),
		strings.Replace(top, `name="type" value="title"`, `name="type" value="pub"`, 1),
		strings.Replace(top, `name="key"`, `name="sid"`, 1),
		strings.Replace(top, `name="key"`, `disabled name="key"`, 1),
		strings.Replace(top, `name="key"`, `name="key" name="key"`, 1),
		strings.Replace(top, `name="type"`, `name="action"`, 1),
		strings.Replace(top, `id="search-form"`, `id="not-the-form"`, 1),
	} {
		if header, err := nativeMemberHeaderPresentation(source, down, "77"); err == nil || header != nil {
			t.Fatal("invalid/changed source GET form returned a partial header", header, err)
		}
	}
	for _, source := range []string{
		strings.Replace(down, "/Template/default/img/dl.png", "/Template/default/img/qq.png", 1),
		strings.Replace(down, "/Template/default/img/zc.png", "/Template/default/img/dl.png", 1),
		strings.Replace(down, "Original Login", "[nickname]", 1),
		strings.Replace(down, `/waplogin.aspx?siteid=77&amp;classid=0`, `/waplogin.aspx?siteid=77&amp;sessionid=private`, 1),
		strings.Replace(down, "/Template/default/img/wx.png", "/Template/default/img/qq.png", 1),
		strings.Replace(down, "/Template/default/img/wx.png", "/unknown-provider.png", 1),
	} {
		if header, err := nativeMemberHeaderPresentation(top, source, "77"); err == nil || header != nil {
			t.Fatal("ambiguous/private/unsupported account fields were guessed", header, err)
		}
	}
}

func TestNativeMemberHeaderThirdPartyOnlyUsesBoundNativeCapability(t *testing.T) {
	top, down := nativeHeaderInteractionTestSources()
	wx := `<a href="#"><img src="/Template/default/img/wx.png">`
	source := strings.Replace(down, wx, `<a href="/waplogi.aspx?siteid=77&amp;action=weixin"><img src="/Template/default/img/wx.png">`, 1)
	header, err := nativeMemberHeaderPresentation(top, source, "077")
	if err != nil || header == nil || len(header.ThirdParty) != 2 || header.ThirdParty[0].URL != "" || header.ThirdParty[0].PendingReason == "" ||
		header.ThirdParty[1].URL != "/waplogi.html?action=weixin&siteid=077" || header.ThirdParty[1].PendingReason != "" {
		t.Fatal("native weixin capability or original QQ pending was guessed", header, err)
	}
	qq := `<a href="#"><img src="/Template/default/img/qq.png">`
	source = strings.Replace(down, qq, `<a href="/oauth/qq/qqlogin.html?siteid=77"><img src="/Template/default/img/qq.png">`, 1)
	header, err = nativeMemberHeaderPresentation(top, source, "77")
	if err != nil || header.ThirdParty[0].URL != "" || header.ThirdParty[0].PendingReason == "" {
		t.Fatal("unregistered QQ OAuth route was falsely enabled", header, err)
	}
	for _, target := range []string{"/waplogi.aspx?siteid=77&amp;action=weixin&amp;SID=", "/unknown.html?passwd=p", "/unknown.html?return=%2Fwaplogi.html%3Ftoken%3Dp", "javascript:stored()", "https://oauth.test/login.html"} {
		source := strings.Replace(down, wx, `<a href="`+target+`"><img src="/Template/default/img/wx.png">`, 1)
		if header, err := nativeMemberHeaderPresentation(top, source, "77"); err == nil || header != nil {
			t.Fatal("private/foreign third party target entered presentation", target, header, err)
		}
	}
}

func TestNativeMemberHeaderNewFieldsCloneWithoutSharingPointers(t *testing.T) {
	top, down := nativeHeaderFullCaptureSources(t)
	header, err := nativeMemberHeaderPresentation(top, down, "1000")
	if err != nil || header == nil {
		t.Fatal(header, err)
	}
	clone := frontend.CloneNativeHeaderPresentation(header)
	clone.Search.SubmitURL = frontend.BookListPath
	clone.Search.ClassID = "876"
	clone.GuestAccountLabels.Login = "changed"
	clone.ThirdParty[0].Label = "changed"
	clone.Menu[0].Label = "changed"
	if header.Search.SubmitURL != frontend.SearchPath || header.Search.ClassID != "0" || header.GuestAccountLabels.Login != "\u767b \u5f55" ||
		header.ThirdParty[0].Label != "\u4f7f\u7528QQ\u53f7\u767b\u5f55" || header.Menu[0].Label != "\u7f51\u7ad9\u9996\u9875" {
		t.Fatal("new source fields alias cloned page/context presentation", header)
	}
}
