package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func fixtureNativeHeader() *NativeHeaderPresentation {
	return &NativeHeaderPresentation{LogoURL: "/UploadFiles/1000/2025/09/24/site-logo.jpeg", LogoAlt: "Selected <site>", Menu: []NativeHeaderLink{
		{Label: "Home", URL: "/wapindex.html?siteid=1000"},
		{Label: "Original pending module", PendingReason: "Not migrated"},
	}}
}

func TestNativeReferenceHeaderUsesSelectedLogoAndAccessibleActions(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginGeneral
	view.Header = fixtureNativeHeader()
	view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: "/waplogin.html?siteid=1000", RegistrationPendingReason: "Not migrated"}
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	html := body.String()
	for _, marker := range []string{`kl-native-header--reference`, `src="` + view.Header.LogoURL + `"`, `alt="Selected &lt;site&gt;"`,
		`width="100" height="34"`, `/Template/default/img/user-btn.png`, `/Template/default/img/menu-btn.png`,
		`<summary aria-label=`, `class="kl-native-search"`, `Original pending module`, `title="Not migrated"`} {
		if !strings.Contains(html, marker) {
			t.Fatalf("reference header lost %s", marker)
		}
	}
	if strings.Contains(html, `class="kl-native-brand"`) || strings.Contains(html, "javascript:") || strings.Contains(html, ".aspx") {
		t.Fatal("reference header reintroduced text-brand redesign or legacy execution")
	}
	if strings.Count(html, `class="kl-native-search"`) != 1 {
		t.Fatal("reference search action missing or duplicated")
	}
}

func TestNativeReferenceHeaderOwnsLogoAndMenu(t *testing.T) {
	page := fixtureLoginView().PageContext
	page.Header = fixtureNativeHeader()
	cloned := ClonePageContext(page)
	layout, err := newPageLayout(page, "Title")
	if err != nil {
		t.Fatal(err)
	}
	page.Header.LogoURL = "/changed.png"
	page.Header.Menu[0].Label = "changed"
	for _, header := range []*NativeHeaderPresentation{cloned.Header, layout.Header} {
		if header.LogoURL == page.Header.LogoURL || header.Menu[0].Label == "changed" {
			t.Fatal("native header retained producer-owned storage")
		}
	}
}

func TestNativeReferenceHeaderRejectsUnsafeOrCrossSitePresentationAtomically(t *testing.T) {
	mutations := []func(*NativeHeaderPresentation){
		func(h *NativeHeaderPresentation) { h.LogoURL = "https://external.test/logo.png" },
		func(h *NativeHeaderPresentation) { h.LogoURL = "/a/../logo.png" },
		func(h *NativeHeaderPresentation) { h.LogoURL = "/logo.aspx" },
		func(h *NativeHeaderPresentation) { h.LogoURL = "/logo.png?sid=private" },
		func(h *NativeHeaderPresentation) { h.LogoAlt = "" },
		func(h *NativeHeaderPresentation) { h.Menu[1] = NativeHeaderLink{Label: "Missing"} },
		func(h *NativeHeaderPresentation) { h.Menu[1] = NativeHeaderLink{Label: "Legacy", URL: "/index.aspx"} },
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Private", URL: "/myfile.html?siteid=1000&sid=private"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Nested private", URL: "/waplogin.html?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000%26sid%3Dprivate"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Nested legacy", URL: "/waplogin.html?siteid=1000&BACKURL=%2Fmyfile.aspx"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Nested foreign", URL: "/waplogin.html?siteid=1000&return=%2Fmyfile.html%3Fsiteid%3D2000"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Empty SID", URL: "/wapindex.html?siteid=1000&sid="}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Foreign", URL: "/wapindex.html?siteid=2000"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Ambiguous", URL: "/wapindex.html?siteid=1000&SITEID=2000"}
		},
		func(h *NativeHeaderPresentation) {
			h.Menu[1] = NativeHeaderLink{Label: "Mixed", URL: "/wapindex.html", PendingReason: "pending"}
		},
	}
	for i, mutate := range mutations {
		view := fixtureLoginView()
		view.Header = fixtureNativeHeader()
		mutate(view.Header)
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
			t.Fatalf("unsafe header case %d emitted a partial page", i)
		}
	}
}

func TestNativeReferenceControlsKeepSelectedSkinAndVisibleHeaderSearch(t *testing.T) {
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, marker := range []string{`:where(.kl-native input:not(.txt)`, `:where(.kl-native textarea)`,
		`.kl-native-header--reference`, `.kl-native-header__panel`, `.kl-native-header--reference .kl-native-search`,
		`width: 30px`, `height: 44px`} {
		if !strings.Contains(css, marker) {
			t.Fatalf("reference presentation rule missing: %s", marker)
		}
	}
}
