package frontend

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func adminSettingsMobileCustomShell() *NativePageLayout {
	return &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native"><div id="original-mobile-shell">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`}
}

func TestAdminSettingsMobileNormalMenuKeepsOriginalShellAndRejectsMarkup(t *testing.T) {
	view := AdminSettingsMobileView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "fixture-sid", SiteName: "actual site", Lang: "0"}, SourceVersion: "3", CustomLayout: adminSettingsMobileCustomShell(), Body: `<div class="subtitle">original mobile menu</div><div class="content"><a class="node" data-settings-key="layout_one" href="/admin/wapindexeditwap.html?classid=0&amp;sid=fixture-sid&amp;siteid=1000">original 07</a><br></div>`}
	var out bytes.Buffer
	if err := RenderAdminSettingsMobile(&out, context.Background(), view); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, `id="original-mobile-shell"`) || !strings.Contains(text, `data-settings-key="layout_one" href="`) || strings.Contains(text, "&lt;div") || strings.Count(text, `data-native-slot="header"`) != 1 || strings.Count(text, `data-native-slot="footer"`) != 1 {
		t.Fatal("mobile original body/header/footer/custom shell changed")
	}
	for _, body := range []string{`<script>alert(1)</script>`, `<a href="/admin/old.aspx">old</a>`, `<a href="https://example.invalid/">external</a>`, `<span onclick="alert(1)">event</span>`} {
		view.Body = body
		out.Reset()
		if err := RenderAdminSettingsMobile(&out, context.Background(), view); err == nil || out.Len() != 0 {
			t.Fatal("invalid mobile markup partially rendered", body)
		}
	}
	view.Body = `<div>original body</div>`
	view.CustomLayout = &NativePageLayout{Template: "invalid actual selected shell"}
	out.Reset()
	if err := RenderAdminSettingsMobile(&out, context.Background(), view); err == nil || out.Len() != 0 {
		t.Fatal("invalid actual custom shell silently fell back")
	}
}

func TestAdminSettingsMobilePasswordPOSTAndDeniedKeepOriginalForms(t *testing.T) {
	for _, version := range []string{"1", "3"} {
		t.Run(version, func(t *testing.T) {
			page := PageContext{SiteID: "1000", ClassID: "0", SID: "fixture-sid", SiteName: "actual site", Lang: "0"}
			gate := AdminLayoutClassGateView{PageContext: page, SourceVersion: version, Confirmed: true, State: AdminLayoutClassPasswordRequired, Message: &HomepageContent{Template: `{{.Values.tip}}`, Values: map[string]string{"tip": "original prompt"}}, Home: AdminLayoutClassLink{URL: "/wapindex.html?siteid=1000"}, CustomLayout: adminSettingsMobileCustomShell(), Password: &MemberPasswordPrompt{FormActionURL: AdminSettingsMobilePath, ClientIP: "127.0.0.1", ShowDisableHint: true, HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "sid", Value: "fixture-sid"}}}}
			var out bytes.Buffer
			if err := RenderAdminSettingsMobile(&out, context.Background(), AdminSettingsMobileView{Gate: &gate}); err != nil {
				t.Fatal(err)
			}
			text := out.String()
			if !strings.Contains(text, `action="`+AdminSettingsMobilePath+`" method="post"`) || !strings.Contains(text, `type="password" name="needpassword"`) || strings.Contains(text, `data-settings-key="layout_one"`) || !strings.Contains(text, `id="original-mobile-shell"`) {
				t.Fatal("mobile password gate changed real POST or leaked ordinary menu")
			}
			gate.State, gate.Password, gate.CustomLayout = AdminLayoutClassAccessDenied, nil, nil
			gate.Return = AdminLayoutClassLink{URL: AdminSettingsMobilePath + "?classid=0&siteid=1000"}
			out.Reset()
			if err := RenderAdminSettingsMobile(&out, context.Background(), AdminSettingsMobileView{Gate: &gate}); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), `name="needpassword"`) || strings.Contains(out.String(), `id="original-mobile-shell"`) || !strings.Contains(out.String(), "original prompt") {
				t.Fatal("mobile denied list tip reused private form/layout")
			}
			gate.CustomLayout = adminSettingsMobileCustomShell()
			out.Reset()
			if err := RenderAdminSettingsMobile(&out, context.Background(), AdminSettingsMobileView{Gate: &gate}); err == nil || out.Len() != 0 {
				t.Fatal("mobile denied retained private custom view")
			}
		})
	}
}
