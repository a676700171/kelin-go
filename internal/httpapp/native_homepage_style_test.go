package httpapp

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeHomepageSelectedStyleDisplayResources(t *testing.T) {
	source := "<link rel=\"stylesheet\" href=\"/Template/default/default.css\"><script src=\"/Template/default/js/TouchSlide.1.1.js\"></script><style>.listcd.show{height:auto}</style><link rel=\"stylesheet\" href=\"/css/orange.css\"><link rel=\"stylesheet\" href=\"/Template/starry_sky/static/css/starry-sky.css\"><script src=\"/css/lazyload.global.js\" defer></script>"
	plan, err := nativeHomepageStyleDefinition(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Stylesheets) != 3 || plan.Stylesheets[0] != "/Template/default/default.css" || plan.Stylesheets[1] != "/css/orange.css" || len(plan.InlineCSS) != 1 || len(plan.OmittedScripts) != 2 {
		t.Fatalf("selected style resources lost/reordered: %+v", plan)
	}
	page := nativeHomepageTestPage()
	page.context.Stylesheets = plan.Stylesheets
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	view := frontend.HomepageView{PageContext: page.context, Title: "Actual", Outcome: frontend.HomepageReady, Content: content}
	var out strings.Builder
	if err := frontend.RenderHomepage(&out, view); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Index(html, "/css/orange.css") > strings.Index(html, frontend.StylesheetPath) || strings.Contains(html, "TouchSlide") || strings.Contains(html, "lazyload.global.js") {
		t.Fatal("database scripts executed or shared CSS lost final precedence")
	}
}

func TestNativeHomepageSelectedStyleRejectsUnmigratedDefinitions(t *testing.T) {
	for _, source := range []string{"<script>alert(1)</script>", "<base href=\"https://example.test/\">", "<link rel=\"stylesheet\" href=\"https://example.test/skin.css\">", "<style>@import url(https://example.test/x.css)</style>", "<link rel=\"stylesheet\" href=\"/x.aspx\">"} {
		if _, err := nativeHomepageStyleDefinition(source); !errors.Is(err, ErrNativeHomepagePending) {
			t.Fatalf("unmigrated style accepted: %q %v", source, err)
		}
	}
}
