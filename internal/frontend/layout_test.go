package frontend

import (
	"bytes"
	"html/template"
	"net/url"
	"strings"
	"testing"
)

func TestNativeSharedLayoutComponents(t *testing.T) {
	components := template.Must(template.ParseFS(files, "templates/layout.html"))
	for _, language := range []string{"0", "1", "2", "unknown"} {
		t.Run(language, func(t *testing.T) {
			page := fixtureLoginView().PageContext
			page.Lang, page.SiteName = language, `<script>site</script>`
			page.SID = `original&sid=other"`
			page.Stylesheets = []string{"/Template/skin/site.css?v=1"}
			layout, err := newPageLayout(page, `<script>title</script>`)
			if err != nil {
				t.Fatal(err)
			}
			for _, component := range []string{"native-head", "native-header", "native-footer"} {
				var body bytes.Buffer
				if err := components.ExecuteTemplate(&body, component, layout); err != nil {
					t.Fatal(err)
				}
				html := body.String()
				if strings.Contains(html, "<script>") || strings.Contains(html, ".aspx") || strings.Contains(html, "http-equiv=") {
					t.Fatal("shared layout emitted unescaped data, old routes or page-specific redirect")
				}
				switch component {
				case "native-head":
					if !strings.Contains(html, "&lt;script&gt;title&lt;/script&gt;") || strings.Count(html, `<link rel="stylesheet"`) != 3 {
						t.Fatal("dynamic title or stylesheet membership lost")
					}
					if strings.Index(html, page.Stylesheets[0]) > strings.Index(html, StylesheetPath) || strings.Index(html, StylesheetPath) > strings.Index(html, CompactStylesheet) {
						t.Fatal("shared stylesheet precedence changed")
					}
				case "native-header":
					if strings.Count(html, `class="kl-native-search"`) != 1 || strings.Count(html, "<svg ") != 1 || !strings.Contains(html, `aria-label="`+layout.Labels.Search+`"`) {
						t.Fatal("shared accessible search icon missing or duplicated")
					}
				case "native-footer":
					if !strings.Contains(html, `class="kl-native-footer"`) || !strings.Contains(html, "&lt;script&gt;site&lt;/script&gt;") {
						t.Fatal("shared dynamic footer lost")
					}
				}
			}
			for _, target := range []string{layout.HomeURL, layout.RegisterURL, layout.SearchURL} {
				parsed, err := url.Parse(target)
				if err != nil || parsed.Query().Get("sid") != page.SID || len(parsed.Query()["sid"]) != 1 || parsed.Query().Get("siteid") != page.SiteID {
					t.Fatal("shared navigation changed the original site or SID")
				}
			}
		})
	}
}

func TestNativeSharedLayoutRejectsIncompleteContext(t *testing.T) {
	for _, page := range []PageContext{
		{},
		{SiteID: "1000", Stylesheets: []string{"https://external.test/site.css"}},
		{SiteID: "1000", Stylesheets: []string{"/site.aspx"}},
	} {
		if _, err := newPageLayout(page, "Title"); err == nil {
			t.Fatal("invalid shared context accepted")
		}
	}
}

func TestNativeReferenceLoginCSSIsScoped(t *testing.T) {
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, marker := range []string{
		".kl-native--main-login .kl-native-header",
		".kl-native--main-login .kl-native-footer { display: none; }",
		".kl-native--main-login .lz-box #logname",
		".kl-native--main-login .lz-box #logpass",
		"url('/img/name.png')", "url('/img/pass.png')",
		"#main.kl-native-login-page--general #login-form .content input[type=password]",
	} {
		if !strings.Contains(css, marker) {
			t.Fatalf("reference login CSS lost its scoped structure: %s", marker)
		}
	}
}

func TestNativeInlineStylesDefaultAndCustomHead(t *testing.T) {
	css := ".listcd,.listrmb,.listmore{height:0;overflow:hidden;opacity:0}.listcd.show,.listrmb.show,.listmore.show{height:auto;opacity:1}"
	for _, custom := range []bool{false, true} {
		view := fixtureLoginView()
		view.Presentation = LoginGeneral
		view.InlineCSS = []string{css, css}
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureCustomLayout}
		}
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err != nil {
			t.Fatal(err)
		}
		text := body.String()
		for _, index := range []string{"0", "1"} {
			if strings.Count(text, `<style data-native-style="`+index+`">`+css+`</style>`) != 1 {
				t.Fatal("selected inline style lost, escaped or duplicated")
			}
		}
		if strings.Index(text, `data-native-style="0"`) > strings.Index(text, "</head>") ||
			strings.Index(text, `kl-native-login-page--general`) < strings.Index(text, "</head>") {
			t.Fatal("selected CSS or stable login body marker misplaced")
		}
	}
}

func TestNativeInlineStylesOwnedAndAtomic(t *testing.T) {
	view := fixtureLoginView()
	view.InlineCSS = []string{".title{color:orange}"}
	copy := ClonePageContext(view.PageContext)
	layout, err := newPageLayout(view.PageContext, "Login")
	if err != nil {
		t.Fatal(err)
	}
	view.InlineCSS[0] = "</style><script>unsafe</script>"
	if copy.InlineCSS[0] != ".title{color:orange}" || string(layout.InlineCSS[0]) != ".title{color:orange}" {
		t.Fatal("inline CSS retains caller-owned storage")
	}
	for _, css := range []string{"</style><script>unsafe</script>", strings.Repeat("x", maxLayoutSource+1)} {
		view.InlineCSS = []string{".title{color:orange}", css}
		var body bytes.Buffer
		if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("invalid trailing CSS emitted a partial page")
		}
	}
}

func TestNativeSharedLayoutOwnsStylesheetSlice(t *testing.T) {
	page := fixtureLoginView().PageContext
	page.Stylesheets = []string{"/Template/skin/site.css"}
	layout, err := newPageLayout(page, "Title")
	if err != nil {
		t.Fatal(err)
	}
	page.Stylesheets[0] = "/changed.aspx"
	if layout.Stylesheets[0] != "/Template/skin/site.css" {
		t.Fatal("shared layout retained mutable service stylesheet slice")
	}
}

func TestNativeLoginUsesSingleSharedLayout(t *testing.T) {
	view := fixtureLoginView()
	layout, err := newPageLayout(view.PageContext, "Independent page title")
	if err != nil {
		t.Fatal(err)
	}
	layout.RegisterURL = view.RegistrationURL
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	for _, component := range []string{"native-header", "native-footer"} {
		var fragment bytes.Buffer
		componentTemplate, err := loginTemplate.Clone()
		if err != nil {
			t.Fatal(err)
		}
		if err := componentTemplate.ExecuteTemplate(&fragment, component, layout); err != nil {
			t.Fatal(err)
		}
		if strings.Count(body.String(), fragment.String()) != 1 {
			t.Fatalf("login does not use exactly one shared %s", component)
		}
	}
	for _, marker := range []string{`<title>`, `name="viewport"`, StylesheetPath, CompactStylesheet, `data-kelin-unified="1"`} {
		if strings.Count(body.String(), marker) != 1 {
			t.Fatalf("missing or repeated document marker: %s", marker)
		}
	}
}
