package httpapp

import (
	"bytes"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeHomepageTrustedScriptsMatchExplicitHeaderExpectation(t *testing.T) {
	tabs := `<script src="` + frontend.HomepageTabsScriptPath + `?v=` + frontend.HomepageTabsScriptVersion + `"></script>`
	header := `<script defer src="` + frontend.HeaderInteractionScriptPath + `?v=` + frontend.HeaderInteractionScriptVersion + `"></script>`
	content := "<main>Ready fixture</main>"
	tests := []struct {
		name         string
		body         string
		expectHeader bool
		valid        bool
	}{
		{name: "nil-header-tabs-only", body: tabs + content, valid: true},
		{name: "selected-header-both-exact-assets", body: header + content + tabs, expectHeader: true, valid: true},
		{name: "nil-header-unexpected-header", body: header + content + tabs},
		{name: "selected-header-missing-header", body: tabs + content, expectHeader: true},
		{name: "nil-header-missing-tabs", body: content},
		{name: "selected-header-missing-tabs", body: header + content, expectHeader: true},
		{name: "nil-header-duplicated-tabs", body: tabs + content + tabs},
		{name: "selected-header-duplicated-tabs", body: header + tabs + content + tabs, expectHeader: true},
		{name: "selected-header-duplicated-header", body: header + header + content + tabs, expectHeader: true},
		{name: "selected-header-wrong-version", body: strings.Replace(header, frontend.HeaderInteractionScriptVersion, "untrusted-version", 1) + content + tabs, expectHeader: true},
		{name: "nil-header-wrong-tabs-version", body: strings.Replace(tabs, frontend.HomepageTabsScriptVersion, "untrusted-version", 1) + content},
		{name: "selected-header-missing-defer", body: strings.Replace(header, "<script defer ", "<script ", 1) + content + tabs, expectHeader: true},
		{name: "selected-header-extra-attribute", body: strings.Replace(header, "<script defer ", `<script defer data-untrusted="1" `, 1) + content + tabs, expectHeader: true},
		{name: "selected-header-reordered-attributes", body: `<script src="` + frontend.HeaderInteractionScriptPath + `?v=` + frontend.HeaderInteractionScriptVersion + `" defer></script>` + content + tabs, expectHeader: true},
		{name: "selected-header-remote-path", body: strings.Replace(header, frontend.HeaderInteractionScriptPath, "https://outside.test"+frontend.HeaderInteractionScriptPath, 1) + content + tabs, expectHeader: true},
		{name: "selected-header-extra-query", body: strings.Replace(header, `"></script>`, `&untrusted=1"></script>`, 1) + content + tabs, expectHeader: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			remainder, err := nativeHomepageTrustedScriptRemainder(test.body, test.expectHeader)
			if test.valid {
				if err != nil || remainder != content {
					t.Fatalf("exact registered markers changed the content: remainder=%q err=%v", remainder, err)
				}
			} else if err == nil || remainder != "" {
				t.Fatalf("unexpected or changed marker was accepted: remainder=%q err=%v", remainder, err)
			}
		})
	}
}

func TestNativeHomepageTrustedScriptsRejectAllAdditionalScripts(t *testing.T) {
	tabs := `<script src="` + frontend.HomepageTabsScriptPath + `?v=` + frontend.HomepageTabsScriptVersion + `"></script>`
	header := `<script defer src="` + frontend.HeaderInteractionScriptPath + `?v=` + frontend.HeaderInteractionScriptVersion + `"></script>`
	scripts := []struct {
		name string
		body string
	}{
		{name: "inline", body: `<script>alert(1)</script>`},
		{name: "uppercase-inline", body: `<SCRIPT>alert(1)</SCRIPT>`},
		{name: "mixed-case-inline", body: `<ScRiPt>alert(1)</ScRiPt>`},
		{name: "arbitrary-same-origin", body: `<script src="/Template/unified/untrusted.js"></script>`},
		{name: "touchslide", body: `<script src="/Template/default/TouchSlide.js"></script>`},
		{name: "common", body: `<script src="/Template/default/common.js"></script>`},
		{name: "lazyload", body: `<script src="/Template/default/lazyload.global.js"></script>`},
		{name: "quand", body: `<script src="/Template/default/quand.js"></script>`},
		{name: "runat-server", body: `<script runat="server">Response.Write("untrusted")</script>`},
		{name: "remote", body: `<script src="https://outside.test/untrusted.js"></script>`},
		{name: "exact-header-path-inline", body: `<script defer src="` + frontend.HeaderInteractionScriptPath + `?v=` + frontend.HeaderInteractionScriptVersion + `">alert(1)</script>`},
		{name: "exact-tabs-path-inline", body: `<script src="` + frontend.HomepageTabsScriptPath + `?v=` + frontend.HomepageTabsScriptVersion + `">alert(1)</script>`},
	}
	for _, mode := range []struct {
		name         string
		expectHeader bool
	}{
		{name: "nil-header"},
		{name: "selected-header", expectHeader: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			for _, script := range scripts {
				t.Run(script.name, func(t *testing.T) {
					body := tabs + "<main>Ready fixture</main>" + script.body
					if mode.expectHeader {
						body = header + body
					}
					if remainder, err := nativeHomepageTrustedScriptRemainder(body, mode.expectHeader); err == nil || remainder != "" {
						t.Fatalf("additional script was accepted: remainder=%q err=%v", remainder, err)
					}
				})
			}
		})
	}
}

// A typed render seam, not proof of the production Header source or HTTP flow.
func TestNativeHomepageReadyRenderHasExactSelectedHeaderScripts(t *testing.T) {
	for _, mode := range []struct {
		name         string
		expectHeader bool
	}{
		{name: "nil-header"},
		{name: "selected-header", expectHeader: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			page := nativeHomepageTestPage().context
			if mode.expectHeader {
				page.Header = &frontend.NativeHeaderPresentation{
					LogoURL: frontend.LoginLogoPath, LogoAlt: "Selected fixture",
					Menu:   []frontend.NativeHeaderLink{{Label: "Home", URL: frontend.HomepagePath + "?siteid=" + page.SiteID}},
					Search: &frontend.NativeHeaderSearch{SubmitURL: frontend.SearchPath, ClassID: "0"},
				}
			}
			view := frontend.HomepageView{
				PageContext: page, Title: "Ready fixture", Outcome: frontend.HomepageReady,
				Content: &frontend.HomepageContent{Template: "<p>Ready fixture content</p>"},
			}
			var out bytes.Buffer
			if err := frontend.RenderHomepage(&out, view); err != nil {
				t.Fatal(err)
			}
			remainder := nativeHomepageWithoutTrustedScripts(t, out.String(), view.Header != nil)
			if !strings.Contains(remainder, "Ready fixture content") || strings.Contains(remainder, ".aspx") {
				t.Fatal("ready rendering lost content or kept legacy routes")
			}
			if strings.Contains(remainder, `data-header-interaction="1"`) != mode.expectHeader {
				t.Fatal("rendered Header did not match the explicitly supplied context")
			}
		})
	}
}
