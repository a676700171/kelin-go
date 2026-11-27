package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeFooterCapturedDown(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/native_member_chrome_wml_20261116.jsonl")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "A3776950C2AEB6E520E95389E429AA69E8C4A9A5B216BC7A635EF865321D0369" {
		t.Fatal("full captured source changed", err)
	}
	for _, line := range bytes.Split(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			ID      int64  `json:"id"`
			Site    int64  `json:"userid"`
			Content string `json:"book_content2"`
		}
		if err := json.Unmarshal(line, &row); err != nil || row.Site != 1000 {
			t.Fatal("captured footer identity/framing changed", err)
		}
		if row.ID == 313 {
			return row.Content
		}
	}
	t.Fatal("missing original block 313")
	return ""
}

func TestNativeMemberFooterCapturedPartnersToolsLinksAndOrderedCopyright(t *testing.T) {
	footer, err := nativeMemberFooterPresentation(nativeFooterCapturedDown(t), "1000", NativePublicDisplayModeURL)
	if err != nil || footer == nil {
		t.Fatal("original footer was not projected", err)
	}
	if footer.PartnerTitle != "\u5408\u4f5c\u4f19\u4f34" || footer.PartnerIcon != "\ue660" || len(footer.PartnerTools) != 2 || len(footer.Partners) != 10 || len(footer.Links) != 4 || len(footer.Copyright) != 3 {
		t.Fatal("original region structure changed", footer)
	}
	if footer.PartnerTools[0].Label != "\u7701\u6d41\u7248" || footer.PartnerTools[0].Target != "" || footer.PartnerTools[0].PendingReason != "" || footer.PartnerTools[1].Label != "\u7533\u8bf7\u53cb\u94fe" || footer.PartnerTools[1].URL != "" || footer.PartnerTools[1].PendingReason == "" {
		t.Fatal("display mode or unmigrated original tool changed", footer.PartnerTools)
	}
	u, _ := url.Parse(footer.PartnerTools[0].URL)
	q := u.Query()
	if u.Path != frontend.HomepagePath || q.Has("sid") || q.Get("display_ver") != "4" || q.Get("display_width") != "320" || q.Get("classid") != "0" {
		t.Fatal("original preference is not a public Go display URL", footer.PartnerTools[0])
	}
	wantLabels := []string{"BB", "\u7231\u641c", "\u6d41\u6d6a", "\u62db\u56fa", "\u62db\u56fa", "\u9ed1\u950b", "\u62db\u56fa", "\u62db\u56fa", "\u62db\u56fa", "\u62db\u56fa"}
	for i, link := range footer.Partners {
		if link.Label != wantLabels[i] || link.Target != "_black" || link.PendingReason != "" || link.External != (i == 0 || i == 1 || i == 2 || i == 5) {
			t.Fatal("original partner order/duplicates/target changed", i, link)
		}
	}
	for i, class := range []string{"906", "907", "911", "908"} {
		u, err := url.Parse(footer.Links[i].URL)
		if err != nil || u.Path != frontend.HomepagePath || u.Query().Get("classid") != class || u.Query().Has("sid") {
			t.Fatal("original footer Go navigation changed", i, footer.Links[i], err)
		}
	}
	if footer.Copyright[0].Text != "\u00a92016-2026 " || footer.Copyright[1].Link == nil || footer.Copyright[1].Link.Label != "reference.example.invalid" || footer.Copyright[2].Text != " \u7ca4ICP\u59072020127845\u53f7 " {
		t.Fatal("original text/link/text copyright order or boundary space changed", footer.Copyright)
	}
}

func TestNativeMemberFooterIgnoresStoredScriptsAndIdentityRegions(t *testing.T) {
	down := nativeFooterCapturedDown(t)
	footer, err := nativeMemberFooterPresentation(down, "1000", NativePublicDisplayModeURL)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(down, "<p>\u00a9", `<p><script>alert("private")</script><template><a href="/evil.aspx?sid=secret">secret</a></template>`+"\u00a9", 1)
	other, err := nativeMemberFooterPresentation(modified, "1000", NativePublicDisplayModeURL)
	if err != nil || !reflect.DeepEqual(footer, other) {
		t.Fatal("stored code or account regions leaked into public projection", err)
	}
}

func TestNativeMemberFooterRejectsAmbiguousPrivateOrCrossSiteSourceAtomically(t *testing.T) {
	down := nativeFooterCapturedDown(t)
	for name, source := range map[string]string{
		"duplicate-footer":             down + `<footet></footet>`,
		"duplicate-href":               strings.Replace(down, `href="https://bb.cd"`, `href="https://bb.cd" href="https://evil.test"`, 1),
		"private-external":             strings.Replace(down, `https://bb.cd`, `https://bb.cd?password=secret`, 1),
		"private-mode":                 strings.Replace(down, `sid=-4-0-0-0-320`, `sid=member-4-0-0-0-320`, 1),
		"cross-site":                   strings.Replace(down, `/wapindex-1000-906.html`, `/wapindex-1001-906.html`, 1),
		"missing-links":                strings.Replace(down, "<h1>", "<h2>", 1),
		"missing-footer-with-partners": strings.ReplaceAll(strings.ReplaceAll(down, "<footet>", "<div>"), "</footet>", "</div>"),
	} {
		t.Run(name, func(t *testing.T) {
			value, err := nativeMemberFooterPresentation(source, "1000", NativePublicDisplayModeURL)
			if err == nil || value != nil {
				t.Fatal("invalid source produced partial footer", value, err)
			}
		})
	}
}

func TestNativeMemberFooterMissingSourceRemainsAbsentAndUnboundDisplayFails(t *testing.T) {
	value, err := nativeMemberFooterPresentation(nativeChromeTestMenu("1000", "menu"), "1000", nil)
	if err != nil || value != nil {
		t.Fatal("absent source fabricated a footer", value, err)
	}
	value, err = nativeMemberFooterPresentation(nativeFooterCapturedDown(t), "1000", nil)
	if !errors.Is(err, ErrNativeMemberPagePending) || value != nil {
		t.Fatal("unbound display preference was hidden", value, err)
	}
}

func TestNativeMemberChromeBreadcrumbsReadSelectedParentsInOriginalOrder(t *testing.T) {
	s, _, wml, req := nativeChromeTestSource(t)
	wml.blocks[267] += "[nv]"
	req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 8, Name: "selected", TypePath: "bbs"}
	req.Page.ClassID = "9"
	classes := &nativeChromeTestClasses{rows: map[int64]*auth.ClassInfo{8: {UserID: 37, ClassID: 8, ParentID: 7, Name: "parent"}, 7: {UserID: 37, ClassID: 7, Name: "root"}}}
	s.Classes = classes
	plan, err := s.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || len(plan.Breadcrumbs) != 4 || !reflect.DeepEqual(classes.calls, []nativeChromeTestClassCall{{37, 8}, {37, 7}}) {
		t.Fatal("source navigation did not read selected parents", plan, classes.calls, err)
	}
	for i, label := range []string{"\u9996\u9875", "root", "parent", "selected"} {
		u, err := url.Parse(plan.Breadcrumbs[i].URL)
		if err != nil || plan.Breadcrumbs[i].Label != label || u.Path != frontend.HomepagePath || u.Query().Has("sid") || (i != 0 && u.Query().Get("path") != "bbs") {
			t.Fatal("original breadcrumb identity/order/path changed", i, plan.Breadcrumbs, err)
		}
	}
}

func TestNativeMemberChromeBreadcrumbsAbsentTokenRootAndFailedParent(t *testing.T) {
	s, _, wml, req := nativeChromeTestSource(t)
	plan, err := s.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.Breadcrumbs != nil {
		t.Fatal("missing nv token fabricated navigation", plan, err)
	}
	wml.blocks[267] += "[nv]"
	plan, err = s.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.Breadcrumbs != nil {
		t.Fatal("root class fabricated a class chain", plan, err)
	}
	req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 8, Name: "selected"}
	req.Page.ClassID = "9"
	failure := errors.New("parent read failed")
	s.Classes = &nativeChromeTestClasses{err: failure}
	plan, err = s.ReadNativeMemberChrome(context.Background(), req)
	if !errors.Is(err, failure) || !reflect.DeepEqual(plan, NativeMemberChromePlan{}) {
		t.Fatal("parent failure returned a partial page", plan, err)
	}
}

func TestNativeMemberPagesAndLoginViewDeepCloneFullPublicChrome(t *testing.T) {
	pages, _, _, session := nativePageTestSource(t)
	footer, err := nativeMemberFooterPresentation(nativeFooterCapturedDown(t), "1000", NativePublicDisplayModeURL)
	if err != nil {
		t.Fatal(err)
	}
	reader := &nativeChromeTestReader{plan: NativeMemberChromePlan{Header: nativeChromeTestTypedHeader("1000"), Footer: footer, Breadcrumbs: []frontend.NativeBreadcrumbItem{{Label: "original", URL: "/wapindex.html?siteid=1000"}}}}
	pages.Chrome = reader
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	login, err := pages.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil {
		t.Fatal(err)
	}
	r, values = nativePageRequest(t, frontend.MyFilePath, true, "")
	myfile, err := pages.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || login.Footer == nil || myfile.Context.Footer == nil {
		t.Fatal("full chrome not propagated", err)
	}
	service, fixture := nativeMemberLoginTestService(t)
	fixture.page.SiteText = legacy.TextFromString("1000")
	fixture.page.Footer, fixture.page.Breadcrumbs = login.Footer, login.Breadcrumbs
	request := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
	query := request.URL.Query()
	query.Set("siteid", "1000")
	request.URL.RawQuery = query.Encode()
	result, err := service.LoadLoginPage(context.Background(), request)
	if err != nil || result.View.Footer == nil || len(result.View.Breadcrumbs) != 1 {
		t.Fatal("rendered login lost full chrome", result, err)
	}
	footer.Copyright[1].Link.Label, reader.plan.Breadcrumbs[0].Label = "changed producer", "changed producer"
	if login.Footer.Copyright[1].Link.Label != "reference.example.invalid" || myfile.Context.Footer.Copyright[1].Link.Label != "reference.example.invalid" || login.Breadcrumbs[0].Label != "original" || myfile.Context.Breadcrumbs[0].Label != "original" {
		t.Fatal("producer aliases returned pages")
	}
	login.Footer.Partners[0].Label, login.Footer.Copyright[1].Link.Label, login.Breadcrumbs[0].Label = "changed page", "changed page", "changed page"
	if result.View.Footer.Partners[0].Label != "BB" || result.View.Footer.Copyright[1].Link.Label != "reference.example.invalid" || result.View.Breadcrumbs[0].Label != "original" {
		t.Fatal("login view aliases the source footer or breadcrumbs")
	}
}
