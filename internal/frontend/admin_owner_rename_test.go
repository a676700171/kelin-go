package frontend

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func ownerRenameViewFixture() AdminOwnerRenameView {
	return AdminOwnerRenameView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "Test", Lang: "0"},
		Outcome: AdminOwnerRenameFormReady, Form: &AdminOwnerRenameForm{Par0: "actual-owner", CSRF: "native-csrf"},
		ReturnURL: "/admin/siteinfo.html?siteid=1000"}
}

func ownerRenameRenderFixture(t *testing.T, view AdminOwnerRenameView) string {
	t.Helper()
	var output bytes.Buffer
	if err := RenderAdminOwnerRename(&output, view); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func ownerRenameElements(t *testing.T, body string, tag, attribute string) []*html.Node {
	t.Helper()
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == tag {
			for _, attr := range node.Attr {
				if attr.Key == attribute {
					found = append(found, node)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	return found
}

func ownerRenameControls(form *html.Node) []*html.Node {
	var controls []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "input" {
			controls = append(controls, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(form)
	return controls
}

func TestAdminOwnerRenameOriginalHTMLOrderAndCookieOnlyControls(t *testing.T) {
	view := ownerRenameViewFixture()
	body := ownerRenameRenderFixture(t, view)
	forms := ownerRenameElements(t, body, "form", "data-owner-rename-form")
	if len(forms) != 1 || nodeAttr(forms[0], "name") != "f" || nodeAttr(forms[0], "method") != "post" || nodeAttr(forms[0], "action") != AdminOwnerRenamePath {
		t.Fatal("original form context was changed")
	}
	controls := ownerRenameControls(forms[0])
	wantNames := []string{"par0", "action", "siteid", "csrf", "g"}
	if len(controls) != len(wantNames) {
		t.Fatal("extra or missing controls")
	}
	for i, control := range controls {
		if nodeAttr(control, "name") != wantNames[i] {
			t.Fatalf("control %d does not preserve original order", i)
		}
	}
	if nodeAttr(controls[0], "value") != "actual-owner" || nodeAttr(controls[1], "value") != "gomod" ||
		nodeAttr(controls[2], "value") != "1000" || nodeAttr(controls[3], "value") != view.Form.CSRF ||
		nodeAttr(controls[4], "type") != "submit" || nodeAttr(controls[4], "value") != "保 存" {
		t.Fatal("owner/action/site/native token/submit projection changed")
	}
	last := -1
	for _, marker := range []string{`class="subtitle"`, `class="content"`, `data-owner-rename-explanation`, `class="btBox"`, `class="bt1"`, `data-owner-rename-return`} {
		next := strings.Index(body, marker)
		if next <= last {
			t.Fatalf("original element order changed at %s", marker)
		}
		last = next
	}
	if _, err := ownerRenameCookieOnlyDOM(body); err != nil {
		t.Fatal(err)
	}
}

func TestAdminOwnerRenamePar0DoesNotGainRegistrationRules(t *testing.T) {
	for _, value := range []string{"", "  ", "中文名", "a", "a b", "&\"><script>alert(1)</script>"} {
		view := ownerRenameViewFixture()
		view.Form.Par0 = value
		body := ownerRenameRenderFixture(t, view)
		forms := ownerRenameElements(t, body, "form", "data-owner-rename-form")
		input := ownerRenameControls(forms[0])[0]
		if nodeAttr(input, "value") != value {
			t.Fatal("username was trimmed or filtered by presentation")
		}
		for _, attr := range input.Attr {
			if attr.Key == "required" || attr.Key == "pattern" || attr.Key == "min" || attr.Key == "minlength" || attr.Key == "maxlength" || strings.HasPrefix(attr.Key, "on") {
				t.Fatalf("unexpected username rule: %s", attr.Key)
			}
		}
		if strings.Contains(body, "<script>alert(1)</script>") {
			t.Fatal("unescaped username became executable markup")
		}
	}
}

func TestAdminOwnerRenameOKKeepsOriginalSameResponseTipAndForm(t *testing.T) {
	view := ownerRenameViewFixture()
	view.Outcome = AdminOwnerRenameUpdated
	view.Form.Par0 = ""
	view.Receipt = &AdminOwnerRenameReceipt{Attempted: true, Complete: true, ConfirmedCommands: 2}
	body := ownerRenameRenderFixture(t, view)
	if !strings.Contains(body, `<div class="tip" data-owner-rename-success="OK"><b>更新成功！</b></div>`) ||
		strings.Index(body, "data-owner-rename-success") >= strings.Index(body, "data-owner-rename-form") ||
		len(ownerRenameElements(t, body, "form", "data-owner-rename-form")) != 1 || strings.Contains(body, "http-equiv=\"refresh\"") {
		t.Fatal("OK was converted into an invented receipt/redirect page")
	}
	for _, receipt := range []*AdminOwnerRenameReceipt{nil, {Complete: false, ConfirmedCommands: 2}, {Complete: true, ConfirmedCommands: 1}} {
		view.Receipt = receipt
		if err := ValidateAdminOwnerRenameView(view); err == nil {
			t.Fatal("unconfirmed write became OK")
		}
	}
}

func TestAdminOwnerRenameTypedGateAndScopeNeverExposeRenameForm(t *testing.T) {
	for _, outcome := range []AdminOwnerRenameOutcome{AdminOwnerRenameScopeDenied, AdminOwnerRenameDenied, AdminOwnerRenamePending, AdminOwnerRenameReviewRequired} {
		view := ownerRenameViewFixture()
		view.Outcome, view.Message = outcome, "provider-approved scope or partial-write tip"
		view.Form.Par0, view.Form.CSRF = "private-target", "private-token"
		view.PasswordPrompt = &AdminOwnerRenamePasswordPrompt{CSRF: "private-gate"}
		view.Receipt = &AdminOwnerRenameReceipt{Attempted: true, ConfirmedCommands: 1}
		body := ownerRenameRenderFixture(t, view)
		for _, forbidden := range []string{"private-target", "private-token", "private-gate", "data-owner-rename-form", "data-owner-rename-password", "data-owner-rename-success"} {
			if strings.Contains(body, forbidden) {
				t.Fatal("scope/denied/uncertain branch exposed private form")
			}
		}
		if !strings.Contains(body, view.Message) {
			t.Fatal("actual provider tip was lost")
		}
	}
	for _, outcome := range []AdminOwnerRenameOutcome{AdminOwnerRenamePasswordRequired, AdminOwnerRenamePasswordRejected} {
		view := ownerRenameViewFixture()
		view.Outcome = outcome
		view.Form.Par0 = "private-target"
		view.PasswordPrompt = &AdminOwnerRenamePasswordPrompt{CSRF: "gate-native-token", ClientIP: "127.0.0.1", ShowDisableHint: true}
		body := ownerRenameRenderFixture(t, view)
		forms := ownerRenameElements(t, body, "form", "data-owner-rename-password")
		if len(forms) != 1 || strings.Contains(body, "private-target") || strings.Contains(body, "data-owner-rename-form") || strings.Contains(body, `value="gomod"`) {
			t.Fatal("password gate fabricated or submitted the owner rename form")
		}
		controls := ownerRenameControls(forms[0])
		if len(controls) != 4 || nodeAttr(controls[2], "name") != "needpassword" || nodeAttr(controls[2], "type") != "password" || nodeAttr(controls[2], "value") != "" {
			t.Fatal("gate credential must be blank and only submitted to actual gate service")
		}
		view.PasswordPrompt = nil
		if err := ValidateAdminOwnerRenameView(view); err == nil {
			t.Fatal("gate without provider prompt was invented")
		}
	}
}

func TestAdminOwnerRenameReturnIsProviderCapabilityAndNoLegacyOrPrivateContext(t *testing.T) {
	view := ownerRenameViewFixture()
	view.ReturnURL = "/admin/site-setup.html?siteid=1000&classid=0"
	if err := ValidateAdminOwnerRenameView(view); err != nil {
		t.Fatal("renderer guessed a particular settings path", err)
	}
	for _, raw := range []string{"", "/admin/basesitemodifywml.aspx?siteid=1000", "/admin/setup.html?siteid=2000",
		"https://site.example.invalid/admin/setup.html?siteid=1000", "/admin/setup.html?siteid=1000&sid=", "/admin/setup.html?siteid=1000&siteid=1000",
		"/admin/setup.html?siteid=1000&backurl=%2fadmin%2fsetup.aspx", "/?siteid=1000"} {
		view.ReturnURL = raw
		if err := ValidateAdminOwnerRenameView(view); err == nil {
			t.Fatalf("unregistered/private/unsafe return accepted: %s", raw)
		}
	}
	view = ownerRenameViewFixture()
	view.SID = "credential-that-must-not-render"
	if err := ValidateAdminOwnerRenameView(view); err == nil {
		t.Fatal("SID credential admitted to page context")
	}
}

func TestAdminOwnerRenameOriginalLanguageAndErrorPresentation(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		view := ownerRenameViewFixture()
		view.Lang, view.Message = lang, "caught-error-not-an-original-HTML-slot"
		body := ownerRenameRenderFixture(t, view)
		if !strings.Contains(body, "我的用户名(只能英文)：") || !strings.Contains(body, "只能修改正超级管理员的用户名") || strings.Contains(body, view.Message) {
			t.Fatal("latest HTML label/explanation/ERROR omission changed")
		}
		if lang == "2" && (!strings.Contains(body, "domain setup") || !strings.Contains(body, `name="g" value="Save"`)) {
			t.Fatal("original English labels changed")
		}
	}
}

func TestAdminOwnerRenameUsesSharedCustomLayoutWithoutMutatingProvider(t *testing.T) {
	view := ownerRenameViewFixture()
	view.Stylesheets = []string{"/css/real-owner.css"}
	view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native"><div class="site-original-wrapper">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`}
	body := ownerRenameRenderFixture(t, view)
	if !strings.Contains(body, "site-original-wrapper") || !strings.Contains(body, AdminOwnerRenameStylesheetPath) ||
		!strings.Contains(body, StylesheetPath) || !strings.Contains(body, "/Template/unified/kelin-compact.css") {
		t.Fatal("shared real styles/custom layout were not retained")
	}
	if len(view.Stylesheets) != 1 || view.Form.Par0 != "actual-owner" || view.Form.CSRF != "native-csrf" {
		t.Fatal("renderer mutated provider buffers")
	}
	view.CustomLayout.Template = "<html><body>static replacement without protected slots</body></html>"
	if err := ValidateAdminOwnerRenameView(view); err == nil {
		t.Fatal("unqualified custom static replacement accepted")
	}
}

type ownerRenameCookieQueryObservation struct {
	ClassIDQueries        int
	PublicClassIDControls int
}

// Inspect actual navigation keys and control names, not substrings of classid.
func ownerRenameCookieOnlyDOM(body string) (ownerRenameCookieQueryObservation, error) {
	var observed ownerRenameCookieQueryObservation
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return observed, err
	}
	hasAttribute := func(node *html.Node, name string) bool {
		for _, attr := range node.Attr {
			if attr.Key == name {
				return true
			}
		}
		return false
	}
	formsByID := make(map[string]*html.Node)
	var collectForms func(*html.Node)
	collectForms = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "form" && nodeAttr(node, "id") != "" {
			formsByID[nodeAttr(node, "id")] = node
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collectForms(child)
		}
	}
	collectForms(document)
	controlForm := func(node *html.Node) *html.Node {
		// An explicit HTML5 association takes precedence over ancestor forms.
		if hasAttribute(node, "form") {
			return formsByID[nodeAttr(node, "form")]
		}
		for parent := node.Parent; parent != nil; parent = parent.Parent {
			if parent.Type == html.ElementNode && parent.Data == "form" {
				return parent
			}
		}
		return nil
	}
	isSharedSearchControl := func(node, form *html.Node) bool {
		if form == nil || nodeAttr(form, "id") != "kl-header-search-form" || !hasAttribute(form, "data-header-search-form") {
			return false
		}
		insideForm := false
		for parent := node.Parent; parent != nil; parent = parent.Parent {
			if parent == form {
				insideForm = true
			}
			if insideForm && parent.Type == html.ElementNode && parent.Data == "header" &&
				nodeAttr(parent, "data-native-slot") == "header" && nodeClass(parent, "kl-native-header") {
				return true
			}
		}
		return false
	}
	var walk func(*html.Node) error
	walk = func(node *html.Node) error {
		if node.Type == html.ElementNode {
			for _, attr := range node.Attr {
				switch attr.Key {
				case "href", "action", "formaction":
					target, err := url.Parse(attr.Val)
					if err != nil {
						return fmt.Errorf("invalid rendered %s URL", attr.Key)
					}
					query, err := url.ParseQuery(target.RawQuery)
					if err != nil {
						return fmt.Errorf("invalid rendered %s query", attr.Key)
					}
					if layoutURLHasLegacyTarget(attr.Val) {
						return fmt.Errorf("legacy target in rendered %s", attr.Key)
					}
					for name, values := range query {
						if strings.EqualFold(name, "sid") {
							return fmt.Errorf("SID query key in rendered %s", attr.Key)
						}
						if name == "classid" {
							observed.ClassIDQueries += len(values)
						}
					}
				case "name":
					switch node.Data {
					case "input", "select", "textarea", "button":
						switch strings.ToLower(attr.Val) {
						case "sid", "userid", "managerlvl", "__viewstate":
							return fmt.Errorf("private or legacy control name: %s", strings.ToLower(attr.Val))
						case "classid":
							form := controlForm(node)
							if form != nil && hasAttribute(form, "data-owner-rename-form") {
								return fmt.Errorf("classid control leaked into owner rename form")
							}
							if !isSharedSearchControl(node, form) {
								return fmt.Errorf("classid control is outside the actual shared header search")
							}
							observed.PublicClassIDControls++
						}
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	err = walk(document)
	return observed, err
}

func TestAdminOwnerRenameCookieOnlyDOMAllowsActualClassIDNavigationAndSharedSearch(t *testing.T) {
	for _, selectedHeader := range []bool{false, true} {
		view := ownerRenameViewFixture()
		view.ReturnURL = "/admin/site-setup.html?siteid=1000&classid=0"
		if selectedHeader {
			view.Header = &NativeHeaderPresentation{
				LogoURL: "/fixture/owner-logo.png", LogoAlt: "Owner fixture logo",
				Search: &NativeHeaderSearch{SubmitURL: SearchPath},
			}
		}
		body := ownerRenameRenderFixture(t, view)
		observed, err := ownerRenameCookieOnlyDOM(body)
		if err != nil {
			t.Fatal(err)
		}
		if observed.ClassIDQueries == 0 || !strings.Contains(body, "classid=") {
			t.Fatal("actual renderer no longer supplies the lawful classid navigation regression")
		}
		returns := ownerRenameElements(t, body, "a", "data-owner-rename-return")
		if len(returns) != 1 || nodeAttr(returns[0], "href") != view.ReturnURL {
			t.Fatal("actual provider return query was not preserved")
		}
		wantPublicControls := 0
		if selectedHeader {
			wantPublicControls = 1
		}
		if observed.PublicClassIDControls != wantPublicControls {
			t.Fatal("actual shared search classid control was omitted or treated as owner context")
		}
		searchForms := ownerRenameElements(t, body, "form", "data-header-search-form")
		if len(searchForms) != wantPublicControls {
			t.Fatal("classid observation did not originate in the actual shared search form")
		}
		if selectedHeader {
			classIDControls := 0
			for _, control := range ownerRenameControls(searchForms[0]) {
				if nodeAttr(control, "name") == "classid" {
					classIDControls++
					if nodeAttr(control, "type") != "hidden" || nodeAttr(control, "value") != view.ClassID {
						t.Fatal("actual shared search classid projection changed")
					}
				}
			}
			if classIDControls != 1 {
				t.Fatal("actual shared search classid control is missing or duplicated")
			}
		}
	}
}

func TestAdminOwnerRenameCookieOnlyDOMRejectsSIDAndLegacyMutationsOfActualRender(t *testing.T) {
	body := ownerRenameRenderFixture(t, ownerRenameViewFixture())
	if _, err := ownerRenameCookieOnlyDOM(body); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name, tag, attribute, value string
	}{
		{"empty-sid-href", "a", "href", "/admin/setup.html?siteid=1000&sid="},
		{"actual-sid-href", "a", "href", "/admin/setup.html?siteid=1000&sid=ORIGINAL-SID-TEST-VALUE"},
		{"case-sid-href", "a", "href", "/admin/setup.html?siteid=1000&SID=ORIGINAL-SID-TEST-VALUE"},
		{"encoded-sid-href", "a", "href", "/admin/setup.html?siteid=1000&%73%69%64="},
		{"sid-action", "form", "action", AdminOwnerRenamePath + "?siteid=1000&sid="},
		{"legacy-href", "a", "href", "/admin/basesitemodifywml.aspx?siteid=1000"},
		{"legacy-action", "form", "action", "/admin/basesitemodifywml.aspx?siteid=1000"},
		{"nested-legacy-href", "a", "href", "/admin/setup.html?siteid=1000&backurl=%2Fadmin%2Fsetup.aspx"},
		{"sid-control", "input", "name", "SID"},
		{"owner-classid-control", "input", "name", "classid"},
		{"userid-control", "input", "name", "userid"},
		{"managerlvl-control", "input", "name", "managerlvl"},
		{"viewstate-control", "input", "name", "__VIEWSTATE"},
	} {
		t.Run(item.name, func(t *testing.T) {
			nodes := ownerRenameElements(t, body, item.tag, item.attribute)
			if len(nodes) == 0 {
				t.Fatal("actual renderer mutation target is missing")
			}
			target := nodes[0]
			for i := range target.Attr {
				if target.Attr[i].Key == item.attribute {
					target.Attr[i].Val = item.value
				}
			}
			document := target
			for document.Parent != nil {
				document = document.Parent
			}
			var changed bytes.Buffer
			if err := html.Render(&changed, document); err != nil {
				t.Fatal(err)
			}
			if _, err := ownerRenameCookieOnlyDOM(changed.String()); err == nil {
				t.Fatal("actual rendered DOM mutation bypassed the private/legacy key assertion")
			}
		})
	}
	t.Run("external-associated-owner-classid", func(t *testing.T) {
		forms := ownerRenameElements(t, body, "form", "data-owner-rename-form")
		if len(forms) != 1 {
			t.Fatal("actual owner form association target is missing")
		}
		form := forms[0]
		form.Attr = append(form.Attr, html.Attribute{Key: "id", Val: "owner-association-fixture"})
		form.Parent.AppendChild(&html.Node{Type: html.ElementNode, Data: "input", Attr: []html.Attribute{
			{Key: "name", Val: "classid"}, {Key: "form", Val: "owner-association-fixture"}, {Key: "value", Val: "0"},
		}})
		document := form
		for document.Parent != nil {
			document = document.Parent
		}
		var changed bytes.Buffer
		if err := html.Render(&changed, document); err != nil {
			t.Fatal(err)
		}
		if _, err := ownerRenameCookieOnlyDOM(changed.String()); err == nil {
			t.Fatal("external HTML5-associated owner classid control bypassed the assertion")
		}
	})
}

func TestAdminOwnerRenameActualSIDAndLegacyInputsRejectBeforeBody(t *testing.T) {
	for _, item := range []struct {
		name, sid, returnURL string
	}{
		{"page-sid", "ORIGINAL-SID-TEST-VALUE", ""},
		{"empty-return-sid", "", "/admin/setup.html?siteid=1000&sid="},
		{"actual-return-sid", "", "/admin/setup.html?siteid=1000&sid=ORIGINAL-SID-TEST-VALUE"},
		{"case-return-sid", "", "/admin/setup.html?siteid=1000&SID=ORIGINAL-SID-TEST-VALUE"},
		{"encoded-return-sid", "", "/admin/setup.html?siteid=1000&%73%69%64="},
		{"legacy-return", "", "/admin/basesitemodifywml.aspx?siteid=1000"},
		{"nested-legacy-return", "", "/admin/setup.html?siteid=1000&backurl=%2Fadmin%2Fsetup.aspx"},
	} {
		t.Run(item.name, func(t *testing.T) {
			view := ownerRenameViewFixture()
			view.SID = item.sid
			if item.returnURL != "" {
				view.ReturnURL = item.returnURL
			}
			var output bytes.Buffer
			if err := RenderAdminOwnerRename(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("actual SID/legacy renderer input was accepted or leaked a partial body")
			}
		})
	}
}
