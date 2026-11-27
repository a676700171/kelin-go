package httpapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeMemberLayoutStore struct {
	model       *auth.WAPWebTemplateModel
	err         error
	calls       int
	ctx         context.Context
	site, class int64
}

func (s *nativeMemberLayoutStore) GetWAPWebTemplate(ctx context.Context, site, class int64) (*auth.WAPWebTemplateModel, error) {
	s.calls++
	s.ctx, s.site, s.class = ctx, site, class
	return s.model, s.err
}

func nativeMemberLayoutModel() *auth.WAPWebTemplateModel {
	return &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0,
		HTML3View:   legacy.TextFromString(`<div class="layout3">[view]</div>`),
		Config3View: legacy.TextFromString(`<!doctype html><html><head><title>[title]</title><style>.layout3{margin:0}</style></head><body class="old3">`),
		HTML4View:   legacy.TextFromString(`<div class="layout4">[view]</div></body></html>`),
		Config4View: legacy.TextFromString(`<html><head><title>[title] - [sitename]</title></head><body class="old4">`),
		HTML3List:   legacy.TextFromString(`<% WRONG LIST %>`), HTML4List: legacy.TextFromString(`[unknown-list]`),
		Config3List: legacy.TextFromString(`WRONG CONFIG`), Config4List: legacy.TextFromString(`WRONG CONFIG`)}
}

func TestNativeMemberLayoutReadExactSelection(t *testing.T) {
	for _, ver := range []string{"3", "4"} {
		t.Run(ver, func(t *testing.T) {
			store := &nativeMemberLayoutStore{model: nativeMemberLayoutModel()}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			source := NativeMemberLayoutSource{OpenWeb: "1", Templates: store}
			layout, err := source.Read(ctx, 1000, 0, ver, NativeMemberLayoutView)
			if err != nil || layout == nil || store.calls != 1 || store.ctx != ctx || store.site != 1000 || store.class != 0 {
				t.Fatalf("actual typed source selection failed: %v", err)
			}
			if !strings.Contains(layout.Template, `class="layout`+ver+`"`) || strings.Contains(layout.Template, "WRONG") || strings.Contains(layout.Template, "[view]") || strings.Contains(layout.Template, ".Page.MainSite") {
				t.Fatal("wrong list/view/version or untyped page condition selected")
			}
			for _, slot := range []string{`{{template "native-page-meta" .}}`, `{{template "native-page-styles" .}}`, `{{template "native-header" .Layout}}`, `{{template "native-page-body" .Page}}`, `{{template "native-footer" .Layout}}`} {
				if strings.Count(layout.Template, slot) != 1 {
					t.Fatal("missing or duplicate native slot")
				}
			}
		})
	}
}

func TestNativeMemberLayoutReadInactiveDoesNotQuery(t *testing.T) {
	for name, input := range map[string]struct {
		open, ver string
		outcome   NativeMemberLayoutOutcome
	}{
		"closed": {"0", "3", NativeMemberLayoutView}, "empty_setting": {"", "3", NativeMemberLayoutView},
		"not_truthy": {"true", "3", NativeMemberLayoutView}, "version1": {"1", "1", NativeMemberLayoutView},
		"version2": {"1", "2", NativeMemberLayoutView}, "version_space": {"1", "3 ", NativeMemberLayoutView},
		"latest_list_empty": {"1", "3", NativeMemberLayoutListTip}, "main_OK_no_view": {"1", "3", NativeMemberLayoutNoView},
	} {
		t.Run(name, func(t *testing.T) {
			store := &nativeMemberLayoutStore{err: errors.New("query must not execute")}
			layout, err := (NativeMemberLayoutSource{OpenWeb: input.open, Templates: store}).Read(nil, 0, -1, input.ver, input.outcome)
			if err != nil || layout != nil || store.calls != 0 {
				t.Fatalf("disabled branch queried or fabricated layout: %v", err)
			}
		})
	}
}

func TestNativeMemberLayoutReadAbsenceAndErrors(t *testing.T) {
	for name, configure := range map[string]func(*nativeMemberLayoutStore){
		"missing_row":        func(s *nativeMemberLayoutStore) { s.model = nil },
		"empty_html":         func(s *nativeMemberLayoutStore) { s.model.HTML3View = legacy.Text{}; s.model.Config3View = nil },
		"exact_editor_empty": func(s *nativeMemberLayoutStore) { s.model.HTML3View = legacy.TextFromString("<P>&nbsp;</P>") },
	} {
		t.Run(name, func(t *testing.T) {
			store := &nativeMemberLayoutStore{model: nativeMemberLayoutModel()}
			configure(store)
			layout, err := (NativeMemberLayoutSource{OpenWeb: "1", Templates: store}).Read(context.Background(), 1000, 0, "3", NativeMemberLayoutView)
			if err != nil || layout != nil || store.calls != 1 {
				t.Fatalf("real absence did not select nil: %v", err)
			}
		})
	}
	for name, configure := range map[string]func(*nativeMemberLayoutStore){
		"query_error":             func(s *nativeMemberLayoutStore) { s.err = errors.New("actual storage error") },
		"scope_mismatch":          func(s *nativeMemberLayoutStore) { s.model.SiteID = 1001 },
		"null_html":               func(s *nativeMemberLayoutStore) { s.model.HTML3View = nil },
		"null_config":             func(s *nativeMemberLayoutStore) { s.model.Config3View = nil },
		"space_not_empty":         func(s *nativeMemberLayoutStore) { s.model.HTML3View = legacy.TextFromString(" ") },
		"sentinel_case_sensitive": func(s *nativeMemberLayoutStore) { s.model.HTML3View = legacy.TextFromString("<p>&nbsp;</p>") },
		"legacy_UBB":              func(s *nativeMemberLayoutStore) { s.model.HTML3View = legacy.TextFromString("[code]1[/code][view]") },
	} {
		t.Run(name, func(t *testing.T) {
			store := &nativeMemberLayoutStore{model: nativeMemberLayoutModel()}
			configure(store)
			layout, err := (NativeMemberLayoutSource{OpenWeb: "1", Templates: store}).Read(context.Background(), 1000, 0, "3", NativeMemberLayoutView)
			if err == nil || layout != nil {
				t.Fatal("failed/unsupported stored layout silently defaulted or rendered")
			}
			if name == "query_error" && !errors.Is(err, store.err) {
				t.Fatal("storage error lost")
			}
		})
	}
	if _, err := (NativeMemberLayoutSource{OpenWeb: "1"}).Read(context.Background(), 1000, 0, "3", NativeMemberLayoutView); !errors.Is(err, ErrNativeMemberLayoutDependency) {
		t.Fatal("missing actual storage accepted")
	}
	store := &nativeMemberLayoutStore{model: nativeMemberLayoutModel()}
	for _, outcome := range []NativeMemberLayoutOutcome{"", "DENIED", "FORM", "OK"} {
		if _, err := (NativeMemberLayoutSource{OpenWeb: "1", Templates: store}).Read(context.Background(), 1000, 0, "3", outcome); !errors.Is(err, ErrNativeMemberLayoutContext) {
			t.Fatal("unmapped page outcome accepted")
		}
	}
	if store.calls != 0 {
		t.Fatal("unknown outcome reached DB")
	}
}

func TestNativeMemberLayoutMigrationNativeFrontendComposition(t *testing.T) {
	config := `<html><head><title>[title]</title><meta charset="utf-8"><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="/owned.css"><style>.owned-shell{padding:4px}</style></head><body class="owned-body">`
	body := `<div class="owned-shell"><h2>[sitename]</h2><a href="/myfile.aspx?siteid=[siteid]&amp;classid=[classid]&amp;sid=[sid]">profile</a>[view]</div>`
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "owned-sid", SiteName: `Owned <name>`, Lang: "0"}
	for _, presentation := range []frontend.LoginPresentation{frontend.LoginGeneral, frontend.LoginMainSite} {
		t.Run(string(presentation), func(t *testing.T) {
			store := &nativeMemberLayoutStore{model: nativeMemberLayoutModel()}
			store.model.Config3View, store.model.HTML3View = legacy.TextFromString(config), legacy.TextFromString(body)
			outcome := NativeMemberLayoutView
			if presentation == frontend.LoginMainSite {
				outcome = NativeMemberLayoutMainLoginView
			}
			layout, err := (NativeMemberLayoutSource{OpenWeb: "1", Templates: store}).Read(context.Background(), 1000, 0, "3", outcome)
			if err != nil {
				t.Fatal(err)
			}
			page.Stylesheets = []string{"/selected-web.css"}
			page.InlineCSS = []string{".owned-shell{padding:0}"}
			view := frontend.LoginView{PageContext: page, Outcome: frontend.LoginForm, Presentation: presentation, RegistrationURL: "/wapreg.html", CustomLayout: layout}
			if err := frontend.ValidateLoginView(view); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := frontend.RenderLogin(&output, view); err != nil {
				t.Fatal(err)
			}
			text := output.String()
			if !strings.Contains(text, `class="owned-shell"`) || !strings.Contains(text, `name="logpass"`) || !strings.Contains(text, `Owned &lt;name&gt;`) || strings.Contains(text, ".aspx") || strings.Contains(text, "[sid]") {
				t.Fatal("migrated static shell lost actual escaped native form/context")
			}
			shellStyle := strings.Index(text, ".owned-shell{padding:4px}")
			webStylesheet := strings.Index(text, "/selected-web.css")
			webInlineStyle := strings.Index(text, ".owned-shell{padding:0}")
			charset := strings.Index(text, `<meta charset="utf-8">`)
			if charset < 0 || shellStyle <= charset || webStylesheet <= shellStyle || webInlineStyle <= webStylesheet {
				t.Fatalf("selected WEB CSS no longer follows the stored template head: %s", text)
			}
			if strings.Contains(text, "kl-native--main-login") != (presentation == frontend.LoginMainSite) {
				t.Fatal("page-specific native styling changed")
			}
		})
	}
	layout, err := MigrateNativeMemberLayout(config, body)
	if err != nil {
		t.Fatal(err)
	}
	myfile := frontend.MyFileView{PageContext: page, Outcome: frontend.MyFileDenied, Message: "DENIED ONLY", CustomLayout: layout}
	if err := frontend.ValidateMyFileView(myfile); err != nil {
		t.Fatal("generic shell accessed a login-only field: ", err)
	}
	logout := frontend.LogoutView{PageContext: page, Outcome: frontend.LogoutForm, CustomLayout: layout,
		HiddenFields: []frontend.NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "sid", Value: "owned-sid"}, {Name: "isGO", Value: "OK"}}}
	if err := frontend.ValidateLogoutView(logout); err != nil {
		t.Fatal("generic shell lost typed logout confirmation: ", err)
	}
}

func TestNativeMemberLayoutMigrationRejectsUntranslatedBranches(t *testing.T) {
	for name, source := range map[string]string{
		"no_slot": `<div>own layout without body</div>`, "duplicate_slot": `[view][view]`, "Go_source": `{{.Page.Password}}[view]`,
		"CSharp": `<%= User.Name %>[view]`, "UBB": `[b]text[/b][view]`, "dynamic_code": `[code]1[/code][view]`, "counter": `[vs][view]`, "navigation": `[nv][view]`,
		"missing_class_context": `[classname][view]`, "fullwidth_UBB": "\uff3bview\uff3d[view]",
		"slot_attribute": `<div title="[view]">x</div>`, "slot_comment": `<!--[view]-->`, "slot_script": `<script src="/owned.js">[view]</script>`,
		"slot_style": `<style>[view]</style>`, "slot_textarea": `<textarea>[view]</textarea>`, "slot_template": `<template>[view]</template>`, "slot_noscript": `<noscript>[view]</noscript>`,
		"inline_script": `<script>window.x=1</script>[view]`, "event_handler": `<div onclick="doSomething()">[view]</div>`, "server_script": `<script src="/owned.js" runat="server"></script>[view]`,
		"unknown_legacy_link": `<a href="/unmigrated.aspx">x</a>[view]`, "ASPX_image": `<img src="/image.aspx">[view]`, "absolute_old_link": `<a href="https://example.test/myfile.aspx">x</a>[view]`,
		"external_navigation": `<a href="https://example.test/x.html">x</a>[view]`, "non_native_form": `<form action="/endpoint">[view]</form>`,
		"duplicate_documents": `<html><head></head><body>[view]</body></html><html><head></head><body></body></html>`,
		"WML":                 `<wml><card>[view]</card></wml>`, "base": `<base href="/"><div>[view]</div>`,
		"redirect":     `<html><head><meta http-equiv="refresh" content="0;url=/wapindex.html"></head><body>[view]</body></html>`,
		"custom_title": `<html><head><title>STATIC OTHER TITLE</title></head><body>[view]</body></html>`,
		"oversized":    strings.Repeat("x", nativeLayoutMaxSource) + "[view]",
	} {
		t.Run(name, func(t *testing.T) {
			layout, err := MigrateNativeMemberLayout("", source)
			if layout != nil || !errors.Is(err, ErrNativeMemberLayoutUnsupported) {
				t.Fatalf("unsupported old source rendered or silently defaulted: %v", err)
			}
		})
	}
}

func TestNativeMemberLayoutMigrationHiddenShellStillUsesFrontendPreflight(t *testing.T) {
	layout, err := MigrateNativeMemberLayout("", `<div hidden>[view]</div>`)
	if err != nil {
		t.Fatal(err)
	}
	view := frontend.LoginView{PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "owned", Lang: "0"}, Outcome: frontend.LoginForm, Presentation: frontend.LoginGeneral, RegistrationURL: "/wapreg.html", CustomLayout: layout}
	if err := frontend.ValidateLoginView(view); err == nil {
		t.Fatal("caller frontend preflight omitted hidden native content guard")
	}
}
