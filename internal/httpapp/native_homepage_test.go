package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeHomepageTestPage() nativeMemberResolvedPage {
	return nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "-3-0-0-0-0", Lang: "0", SiteName: "Actual site"},
		envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000, UserID: 1000}}}
}

func TestNativeHomepageActualTreeAndStoredContent(t *testing.T) {
	page := nativeHomepageTestPage()
	class := auth.ClassInfo{UserID: 1000, Name: "Actual site", SiteImg: "NetImages/no.gif", SiteList: 1,
		Introduce: `[div=intro]Actual [sitename] <b>&lt;member&gt;</b>[/div]`, DownTip: `<p>Actual footer</p>`}
	first, hidden, last := auth.NewWAPClassModel(), auth.NewWAPClassModel(), auth.NewWAPClassModel()
	first.ClassID, first.Name, first.TypePath = 8, legacy.TextFromString("Actual column"), legacy.TextFromString("null/index.aspx")
	hidden.ClassID, hidden.Name, hidden.RowRemark, hidden.IsHidden = 9, legacy.TextFromString("Hidden column"), legacy.TextFromString("<p>Hidden row remark</p>"), 1
	last.ClassID, last.Name, last.TypePath = 10, legacy.TextFromString("Forum module"), legacy.TextFromString("bbs/index.aspx")
	service := NativeHomepageService{HTTPStart: "/"}
	content, err := service.content(page, class, []*auth.WAPClassModel{first, hidden, last})
	if err != nil {
		t.Fatal(err)
	}
	view := frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: class.Name, Content: content}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, text := range []string{"Actual column", "Hidden row remark", "Forum module", "Actual footer", "&lt;member&gt;", "/waplogin.html"} {
		if !strings.Contains(body, text) {
			t.Errorf("missing actual display %q", text)
		}
	}
	if strings.Contains(body, "Hidden column") || strings.Contains(body, ".aspx") {
		t.Fatal("hidden title or old route leaked")
	}
	if len(content.Lists["children"]) != 2 || content.Lists["children"][1].URL != "" || content.Lists["children"][1].PendingReason == "" {
		t.Fatal("unmigrated module was activated or lost")
	}
}

func TestNativeHomepageStoredContentMigration(t *testing.T) {
	page := nativeHomepageTestPage()
	for _, source := range []string{`[count]`, `<script>alert(1)</script>`, `<div onclick="evil()">x</div>`, `{{.Context}}`, `<% code %>`} {
		_, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: source}, nil)
		if !errors.Is(err, ErrNativeHomepagePending) {
			t.Errorf("source %q: %v", source, err)
		}
	}
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{UserID: 1000, Name: "Actual",
		Introduce: `<a href="myfile.aspx?siteid=1000">Profile</a><a href="admin/unknown.aspx">Admin</a>`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: content}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "/myfile.html?siteid=1000") || strings.Contains(out.String(), ".aspx") || !strings.Contains(out.String(), "Admin") {
		t.Fatal("stored navigation migration lost labels or used a legacy route")
	}
}

func TestNativeHomepagePendingFragmentClassesPreserveInactiveTargets(t *testing.T) {
	page := nativeHomepageTestPage()
	reason := "\u539f\u751f HTML \u529f\u80fd\u5c1a\u672a\u63a5\u5165"
	for _, test := range []struct {
		name, source, pendingTag, pendingBody string
		disabled                              int
	}{
		{
			name:       "unknown-anchor",
			source:     `<a class="discard-anchor" href="admin/unknown.aspx" title="old target">Unknown</a>`,
			pendingTag: "span", pendingBody: "Unknown <small>(" + reason + ")</small>",
		},
		{
			name:        "unknown-form",
			source:      `<form class="discard-form" action="/admin/unknown.html" method="post"><label>Choice</label><input name="q" value="same"><select name="s"><option value="one">One</option></select><textarea name="note">Note</textarea><button type="submit">Send</button></form>`,
			pendingTag:  "div",
			pendingBody: `<label>Choice</label><input name="q" value="same" disabled="disabled"><select name="s" disabled="disabled"><option value="one">One</option></select><textarea name="note" disabled="disabled">Note</textarea><button type="submit" disabled="disabled">Send</button> <small>(` + reason + `)</small>`,
			disabled:    4,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `<section class="keep-wrapper"><a class="keep-link" href="/myfile.html?siteid=1000">Profile</a>` + test.source + `<input name="outside" value="enabled"></section>`
			definition := nativeHomepageDefinition{
				content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}},
				page:    page, class: auth.ClassInfo{UserID: 1000, Name: "Actual"}, resource: "/",
			}
			fragment, err := definition.fragment(source)
			if err != nil {
				t.Fatal(err)
			}
			pendingOpen := `<` + test.pendingTag + ` class="native-module-pending">`
			if strings.Count(fragment, pendingOpen) != 1 || strings.Count(fragment, " href=") != 1 || strings.Contains(fragment, "<form") || strings.Contains(fragment, " action=") || strings.Contains(fragment, ".aspx") || strings.Count(fragment, ` disabled="disabled"`) != test.disabled || definition.disabledForm != 0 {
				t.Fatalf("pending fragment changed activation/disabled scope: %s", fragment)
			}
			definition.content.Template = fragment
			var rendered bytes.Buffer
			if err := frontend.RenderHomepage(&rendered, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: definition.content}); err != nil {
				t.Fatal(err)
			}
			body := rendered.String()
			for _, exact := range []string{
				`<section class="keep-wrapper">`,
				`<a class="keep-link" href="/myfile.html?siteid=1000">Profile</a>`,
				nativeHomepageTestFragmentMarkup(t, pendingOpen+test.pendingBody+`</`+test.pendingTag+`>`),
				nativeHomepageTestFragmentMarkup(t, `<input name="outside" value="enabled">`),
			} {
				if !strings.Contains(body, exact) {
					t.Errorf("rendered fragment lost exact unchanged/pending markup %q", exact)
				}
			}
			for _, unwanted := range []string{"admin/unknown", "discard-anchor", "discard-form", "old target", "<form", " action="} {
				if strings.Contains(body, unwanted) {
					t.Errorf("rendered pending target retained discarded activation/attribute %q", unwanted)
				}
			}
		})
	}
}

func nativeHomepageTestFragmentMarkup(t *testing.T, source string) string {
	t.Helper()
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		t.Fatal(err)
	}
	var normalized strings.Builder
	for _, node := range nodes {
		if err := html.Render(&normalized, node); err != nil {
			t.Fatal(err)
		}
	}
	return normalized.String()
}

func TestNativeHomepageModuleTarget(t *testing.T) {
	page := nativeHomepageTestPage().context
	internal, external, err := nativeHomepageModuleTarget("https://example.test/view?site=[siteid]&class=[classid]", page)
	if err != nil || internal != "" || !strings.Contains(external, "site=1000") {
		t.Fatalf("outbound target: %q %q %v", internal, external, err)
	}
	for _, path := range []string{"bbs/index.aspx", "bbs/index.html", "https://example.test/a.aspx", "https://user:pass@example.test/"} {
		if _, _, err := nativeHomepageModuleTarget(path, page); !errors.Is(err, ErrNativeHomepagePending) {
			t.Errorf("unbound target %q was activated: %v", path, err)
		}
	}
}

func TestNativeHomepageUnboundDependencies(t *testing.T) {
	result, err := (NativeHomepageService{}).LoadHomepagePage(context.Background(), httptest.NewRequest("GET", "http://localhost/wapindex.html", nil))
	if err == nil || result.Status != 0 || result.View.Content != nil {
		t.Fatal("missing actual dependencies produced a page")
	}
}
