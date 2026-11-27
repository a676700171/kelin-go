package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func fixtureNativeFooter() *NativeFooterPresentation {
	return &NativeFooterPresentation{
		PartnerTitle: "Partners <title>",
		PartnerTools: []NativePublicDisplayLink{{Label: "Tools", URL: "/wapindex.html?siteid=1000&classid=12"}},
		Partners: []NativePublicDisplayLink{
			{Label: "External <partner>", URL: "https://partner.test/hk.asp?hk=15", External: true, Target: "_black"},
			{Label: "Pending partner", PendingReason: "Not migrated"},
		},
		Links: []NativePublicDisplayLink{{Label: "About", URL: "/wapindex.html?siteid=1000&classid=13"}},
		Copyright: []NativeFooterPart{
			{Text: "Copyright <year> "},
			{Link: &NativePublicDisplayLink{Label: "Selected site", URL: "/wapindex.html?siteid=1000"}},
			{Text: " Registration <text>"},
		},
	}
}

func TestNativeFooterOriginalStructureAndSafeExternalCustomSlot(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := fixtureLoginView()
		view.Presentation = LoginGeneral
		view.Footer = fixtureNativeFooter()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureCustomLayout}
		}
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		text := body.String()
		for _, marker := range []string{`class="tabBox"`, `class="hang"`, `xk_quandibg`, `class="xk_quandi"`, `<h1>`,
			`External &lt;partner&gt;`, `target="_black"`, `Partners &lt;title&gt;`, `Registration &lt;text&gt;`} {
			if !strings.Contains(text, marker) {
				t.Fatalf("native footer lost %s", marker)
			}
		}
		if strings.Count(text, `data-native-slot="footer"`) != 1 || strings.Contains(text, "<footet>") {
			t.Fatal("native footer duplicated a protected slot or copied invalid source tags")
		}
		if strings.Index(text, `External &lt;partner&gt;`) > strings.Index(text, `xk_quandibg`) {
			t.Fatal("partner group moved below the original footer")
		}
	}
}

func TestNativeFooterPublicValuesAreOwned(t *testing.T) {
	page := fixtureLoginView().PageContext
	page.Footer = fixtureNativeFooter()
	page.Breadcrumbs = []NativeBreadcrumbItem{{Label: "Home", URL: "/wapindex.html?siteid=1000"}}
	copy := ClonePageContext(page)
	layout, err := newPageLayout(page, "Title")
	if err != nil {
		t.Fatal(err)
	}
	page.Footer.Partners[0].Label = "changed"
	page.Footer.Copyright[1].Link.Label = "changed"
	page.Breadcrumbs[0].Label = "changed"
	for _, footer := range []*NativeFooterPresentation{copy.Footer, layout.Footer} {
		if footer.Partners[0].Label == "changed" || footer.Copyright[1].Link.Label == "changed" {
			t.Fatal("footer retained producer slices or link pointers")
		}
	}
	if copy.Breadcrumbs[0].Label == "changed" || layout.Breadcrumbs[0].Label == "changed" {
		t.Fatal("breadcrumbs retained producer storage")
	}
}

func TestNativeFooterUnsafeLateValueStopsWholeDocument(t *testing.T) {
	for _, target := range []NativePublicDisplayLink{
		{Label: "Legacy", URL: "/wapindex.aspx"},
		{Label: "Foreign", URL: "/wapindex.html?siteid=2000"},
		{Label: "Private", URL: "/wapindex.html?siteid=1000&sid="},
		{Label: "Nested", URL: "/waplogin.html?siteid=1000&backurl=%2Fmyfile.html%3Fsid%3Dprivate"},
		{Label: "Script", URL: "javascript:alert(1)", External: true},
		{Label: "External private", URL: "https://partner.test/?SID=private", External: true},
		{Label: "Encoded private", URL: "https://partner.test/?%73id=private", External: true},
		{Label: "CSRF token", URL: "https://partner.test/?csrftoken=private", External: true},
		{Label: "Encoded CSRF token", URL: "https://partner.test/?%43SRFToken=private", External: true},
		{Label: "Password alias", URL: "https://partner.test/?PASSWD=private", External: true},
		{Label: "Encoded password alias", URL: "https://partner.test/?pass%77d=private", External: true},
		{Label: "Session alias", URL: "https://partner.test/?SessionID=private", External: true},
		{Label: "Encoded session alias", URL: "https://partner.test/?session%69d=private", External: true},
		{Label: "Mixed", URL: "/wapindex.html", PendingReason: "pending"},
		{Label: "Target", URL: "/wapindex.html", Target: "\" onclick=alert(1)"},
	} {
		view := fixtureLoginView()
		view.Footer = fixtureNativeFooter()
		view.Footer.Links = append(view.Footer.Links, target)
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("unsafe footer rendered a partial document")
		}
	}
}

func TestNativeFooterExternalWhitelistCannotEscapeProtectedSlot(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginGeneral
	view.Footer = fixtureNativeFooter()
	outside := `<a href="https://partner.test/hk.asp?hk=15">outside approved footer</a>`
	view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureCustomLayout, "</body>", outside+"</body>", 1)}
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("footer external URL whitelist accepted an arbitrary custom-shell link")
	}
}

func TestNativeBreadcrumbsKeepContextAndTerminalCurrentItem(t *testing.T) {
	for _, items := range [][]NativeBreadcrumbItem{
		{{Label: "Home", URL: "/wapindex.html?siteid=1000"}, {Label: "Current"}},
		{{Label: "Home", URL: "/wapindex.html?siteid=1000"}},
	} {
		if err := ValidateNativeBreadcrumbs(items, "1000"); err != nil {
			t.Fatal(err)
		}
	}
	for _, items := range [][]NativeBreadcrumbItem{
		{{Label: ""}},
		{{Label: "Current"}, {Label: "Home", URL: "/wapindex.html?siteid=1000"}},
		{{Label: "Foreign", URL: "/wapindex.html?siteid=2000"}},
		{{Label: "Private", URL: "/wapindex.html?sid=private"}},
	} {
		if err := ValidateNativeBreadcrumbs(items, "1000"); err == nil {
			t.Fatal("invalid breadcrumb context accepted")
		}
	}
}

func TestNativeFooterPartnerGroupCannotBeTamperedInCustomDocument(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginGeneral
	view.Footer = fixtureNativeFooter()
	var baseline bytes.Buffer
	if err := RenderLogin(&baseline, view); err != nil {
		t.Fatal(err)
	}
	layout, err := newPageLayout(view.PageContext, "Title")
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(baseline.String(), `External &lt;partner&gt;`, "altered partner", 1)
	if err := validateLayoutDocument([]byte(changed), baseline.Bytes(), nativeLayoutData{Layout: layout}); err == nil {
		t.Fatal("custom document altered a partner inside the protected footer slot")
	}
}

func TestNativeMainLoginHidesCompleteTypedFooterWithoutDroppingItsSlot(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginMainSite
	view.Footer = fixtureNativeFooter()
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `kl-native--main-login`) || !strings.Contains(body.String(), `class="kl-native-footer-slot" data-native-slot="footer"`) {
		t.Fatal("main login lost its complete hideable footer slot")
	}
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil || !strings.Contains(string(css), `.kl-native--main-login .kl-native-footer-slot { display: none; }`) {
		t.Fatal("main login hides only the copyright footer, leaving partners visible")
	}
}
