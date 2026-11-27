package frontend

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Fixtures are projection witnesses, not registered backend capabilities.
func identityDefinitionsTestHidden(action string, modify bool) []NativeHiddenField {
	fields := []NativeHiddenField{{Name: "action", Value: action}, {Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}}
	if modify {
		fields = append(fields, NativeHiddenField{Name: "id", Value: "7"})
	}
	return append(fields, NativeHiddenField{Name: "backurl", Value: "/admin/site-settings.html?siteid=1000&classid=0"}, NativeHiddenField{Name: "csrf", Value: "actual-backend-test-token"})
}

func identityDefinitionsTestView(page IdentityDefinitionsPage) IdentityDefinitionsView {
	view := IdentityDefinitionsView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "private-admitted-sid", SiteName: "Actual fixture site", Lang: "0"},
		Page:        page, Outcome: IdentityDefinitionsReady,
		SourceLink:  BookListLink{Key: "source", Label: "Return actual source", URL: "/admin/site-settings.html?siteid=1000&classid=0"},
		ReturnLinks: []BookListLink{{Key: "up", Label: "Return actual upper", URL: "/admin/site-settings.html?siteid=1000&classid=0"}, {Key: "home", Label: "Return actual home", URL: HomepagePath + "?siteid=1000&classid=0"}},
	}
	view.Form = &IdentityDefinitionsForm{
		ActionURL: IdentityDefinitionsPath, HiddenFields: identityDefinitionsTestHidden("goadd", false),
		SubjectName: `  literal " & <name>  `, Color: "not-six-hex", AddPercent: "not-numeric", AddPercentExp: "-7.25", OrderNum: "0",
		UploadPendingReason: "Actual upload continuation is not installed",
		ColorLink:           BookListLink{Key: "color", Label: "Original color codes", URL: IdentityDefinitionsColorPath + "?siteid=1000&backurl=" + url.QueryEscape(IdentityDefinitionsPath+"?siteid=1000&classid=0")},
	}
	view.List = &IdentityDefinitionsList{
		Rows: []IdentityDefinitionRow{{ID: "7", Name: "Actual definition", Color: "raw-color", AddPercent: "2.5", AddPercentExp: "raw-exp", Rank: "11",
			Modify:     BookListLink{Key: "modify", Label: "Original modify", URL: IdentityDefinitionsModifyPath + "?action=mod&siteid=1000&classid=0&id=7"},
			Delete:     BookListLink{Key: "delete", Label: "Original delete", URL: IdentityDefinitionsDeletePath + "?action=del&siteid=1000&classid=0&id=7"},
			Permission: BookListLink{Key: "permission", Label: "Original permission", PendingReason: "Actual permission page not installed"}}},
		InfoForm: &IdentityDefinitionsInfoForm{ActionURL: IdentityDefinitionsPath, HiddenFields: identityDefinitionsTestHidden("goaddinfo", false), Content: `Actual [ubb] </textarea><script>private()</script>`},
		Preview:  BookListLink{Key: "preview", Label: "Original preview", PendingReason: "Actual preview provider not installed"},
	}
	switch page {
	case IdentityDefinitionsModifyPage:
		view.Form.ActionURL, view.Form.HiddenFields, view.List = IdentityDefinitionsModifyPath, identityDefinitionsTestHidden("gomod", true), nil
		view.ReturnLinks[0].URL = IdentityDefinitionsPath + "?siteid=1000&classid=0"
	case IdentityDefinitionsDeletePage:
		view.Form, view.List, view.SourceLink = nil, nil, BookListLink{}
		view.Confirmation = &IdentityDefinitionsDeleteForm{ActionURL: IdentityDefinitionsDeletePath + "?id=nonnumeric&page=2&favtypeid=4", QueryID: "nonnumeric", Page: "2", FavTypeID: "4", HiddenFields: identityDefinitionsTestHidden("godel", false)}
		view.ReturnLinks = []BookListLink{{Key: "up", Label: "Return actual upper", URL: IdentityDefinitionsPath + "?siteid=1000&classid=0&page=2&favtypeid=4"}}
	case IdentityDefinitionsColorPage:
		view.Form, view.List, view.SourceLink = nil, nil, BookListLink{}
		view.ReturnLinks = []BookListLink{{Key: "up", Label: "Return actual upper", URL: IdentityDefinitionsPath + "?siteid=1000&classid=0"}}
	}
	return view
}

func identityDefinitionsTestDOM(t *testing.T, source string) *html.Node {
	t.Helper()
	node, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return node
}

func identityDefinitionsTestElements(root *html.Node, tag string) []*html.Node {
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			found = append(found, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func identityDefinitionsTestNames(root *html.Node) []string {
	var names []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n != root && n.Type == html.ElementNode && nodeAttr(n, "name") != "" {
			names = append(names, nodeAttr(n, "name"))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return names
}

func TestNativeIdentityDefinitionsListRetainsBothOriginalFormsAndCompositeRows(t *testing.T) {
	view := identityDefinitionsTestView(IdentityDefinitionsListPage)
	view.Form.Upload, view.Form.UploadPendingReason = &IdentityDefinitionsUpload{Hint: "Actual original upload policy"}, ""
	view.List.Rows = append([]IdentityDefinitionRow{{ID: "9", Image: &BookViewImage{URL: "/UploadFiles/1000/actual-icon.gif", Alt: "Actual icon"}, Color: "icon-color", AddPercent: "-9", AddPercentExp: "raw", Rank: "3",
		Modify:     BookListLink{Key: "modify", Label: "Original modify", PendingReason: "Not installed for this fixture"},
		Delete:     BookListLink{Key: "delete", Label: "Original delete", PendingReason: "Not installed for this fixture"},
		Permission: BookListLink{Key: "permission", Label: "Original permission", PendingReason: "Not installed for this fixture"}}}, view.List.Rows...)
	var out bytes.Buffer
	if err := RenderIdentityDefinitions(&out, view); err != nil {
		t.Fatal(err)
	}
	dom := identityDefinitionsTestDOM(t, out.String())
	forms := identityDefinitionsTestElements(dom, "form")
	if len(forms) != 2 || nodeAttr(forms[0], "name") != "f" || nodeAttr(forms[1], "name") != "f" || nodeAttr(forms[0], "enctype") != "multipart/form-data" || nodeAttr(forms[1], "enctype") != "" {
		t.Fatal("original add/card_info forms were merged or lost")
	}
	wantAdd := []string{"book_file", "subjectname", "color", "addpercent", "addpercent_exp", "ordernum", "action", "siteid", "classid", "backurl", "csrf", "g"}
	wantInfo := []string{"content", "action", "siteid", "classid", "backurl", "csrf", "g"}
	if !reflect.DeepEqual(identityDefinitionsTestNames(forms[0]), wantAdd) || !reflect.DeepEqual(identityDefinitionsTestNames(forms[1]), wantInfo) {
		t.Fatal("original add/card_info field order changed")
	}
	for _, form := range forms {
		if nodeAttr(form, "action") != IdentityDefinitionsPath || nodeAttr(form, "method") != "post" {
			t.Fatal("original form is not native dynamic POST")
		}
	}
	for _, input := range identityDefinitionsTestElements(forms[0], "input") {
		name := nodeAttr(input, "name")
		if name == "subjectname" && nodeAttr(input, "value") != view.Form.SubjectName {
			t.Fatal("source name was trimmed or escaped incorrectly")
		}
		if name == "color" && (nodeAttr(input, "value") != "not-six-hex" || nodeAttr(input, "pattern") != "" || nodeAttr(input, "maxlength") != "") {
			t.Fatal("invented color application validation")
		}
		if name == "addpercent" && (nodeAttr(input, "type") != "text" || nodeAttr(input, "value") != "not-numeric") {
			t.Fatal("invented percent application validation")
		}
	}
	area := identityDefinitionsTestElements(forms[1], "textarea")
	if len(area) != 1 || area[0].FirstChild == nil || area[0].FirstChild.Data != view.List.InfoForm.Content || len(identityDefinitionsTestElements(dom, "script")) != 0 {
		t.Fatal("card_info escaped out of textarea or was transformed into HTML")
	}
	if strings.Index(out.String(), `data-identity-row="0"`) > strings.Index(out.String(), `data-identity-row="9"`) || strings.Index(out.String(), `data-identity-row="9"`) > strings.Index(out.String(), `data-identity-row="7"`) {
		t.Fatal("ordinary 0 identity or actual row order changed")
	}
	for _, marker := range []string{"icon-color", "raw-exp", "Actual permission page not installed", "30"} {
		if !strings.Contains(out.String(), marker) {
			t.Fatal("original field/management projection lost", marker)
		}
	}
	if strings.Contains(out.String(), "private-admitted-sid") || strings.Contains(out.String(), `name="sid"`) || strings.Contains(out.String(), ".aspx") || strings.Contains(out.String(), "kl-native-card") {
		t.Fatal("identity definitions leaked SID/legacy URL or gained a new card layout")
	}
	for _, tag := range []string{"a", "link", "form"} {
		for _, node := range identityDefinitionsTestElements(dom, tag) {
			value := nodeAttr(node, "href")
			if tag == "form" {
				value = nodeAttr(node, "action")
			}
			if bookViewURLHasSID(value) {
				t.Fatal("cookie-only page still emitted an empty or nonempty SID query", value)
			}
		}
	}
}

func TestNativeIdentityDefinitionsFiveFieldsKeepSourceValuesWithoutBusinessValidation(t *testing.T) {
	for _, page := range []IdentityDefinitionsPage{IdentityDefinitionsListPage, IdentityDefinitionsModifyPage} {
		view := identityDefinitionsTestView(page)
		view.Form.SubjectName, view.Form.Color, view.Form.AddPercent, view.Form.AddPercentExp, view.Form.OrderNum = "  ", "# not hex _", "anything", "-1.25", "nonnumeric"
		before := *view.Form
		var out bytes.Buffer
		if err := RenderIdentityDefinitions(&out, view); err != nil {
			t.Fatal("frontend added original-business validation", page, err)
		}
		if !reflect.DeepEqual(*view.Form, before) || strings.Contains(out.String(), `name="book_file"`) || !strings.Contains(out.String(), "Actual upload continuation is not installed") {
			t.Fatal("producer values changed or upload capability fabricated")
		}
	}
}

func TestNativeIdentityDefinitionsModifyUsesOriginalOrderAndMODOKSuppressesForm(t *testing.T) {
	view := identityDefinitionsTestView(IdentityDefinitionsModifyPage)
	view.Form.Upload, view.Form.UploadPendingReason = &IdentityDefinitionsUpload{}, ""
	var out bytes.Buffer
	if err := RenderIdentityDefinitions(&out, view); err != nil {
		t.Fatal(err)
	}
	forms := identityDefinitionsTestElements(identityDefinitionsTestDOM(t, out.String()), "form")
	want := []string{"subjectname", "book_file", "color", "addpercent", "addpercent_exp", "ordernum", "action", "siteid", "classid", "id", "backurl", "csrf", "g"}
	if len(forms) != 1 || !reflect.DeepEqual(identityDefinitionsTestNames(forms[0]), want) {
		t.Fatal("original modify order changed")
	}
	view.INFO, view.Form = "MODOK", nil
	out.Reset()
	if err := RenderIdentityDefinitions(&out, view); err != nil || len(identityDefinitionsTestElements(identityDefinitionsTestDOM(t, out.String()), "form")) != 0 || !strings.Contains(out.String(), "\u4fee\u6539\u6210\u529f") {
		t.Fatal("real MODOK was not shown or redisplayed a mutating form", err)
	}
}

func TestNativeIdentityDefinitionsOriginalINFOStatesAreProducerSelected(t *testing.T) {
	for _, sample := range []struct {
		page          IdentityDefinitionsPage
		info, message string
	}{
		{IdentityDefinitionsListPage, "ADDOK", "\u6dfb\u52a0\u6210\u529f"}, {IdentityDefinitionsListPage, "NULL", "jpg,png,gif"},
		{IdentityDefinitionsModifyPage, "NULL", "gif,jpg,gif,png"}, {IdentityDefinitionsDeletePage, "OK", "\u5220\u9664\u6210\u529f"},
	} {
		view := identityDefinitionsTestView(sample.page)
		view.INFO = sample.info
		if sample.info == "OK" {
			view.Confirmation = nil
		}
		var out bytes.Buffer
		if err := RenderIdentityDefinitions(&out, view); err != nil || !strings.Contains(out.String(), sample.message) {
			t.Fatal("original INFO projection lost", sample, err)
		}
	}
	view := identityDefinitionsTestView(IdentityDefinitionsListPage)
	var out bytes.Buffer
	if err := RenderIdentityDefinitions(&out, view); err != nil || strings.Contains(out.String(), "\u6dfb\u52a0\u6210\u529f") {
		t.Fatal("frontend invented ADDOK from page rendering", err)
	}
}

func TestNativeIdentityDefinitionsDeleteKeepsQueryLookupButMutatesOnlyByPOST(t *testing.T) {
	for _, action := range []string{"godel", "godelall"} {
		view := identityDefinitionsTestView(IdentityDefinitionsDeletePage)
		view.Confirmation.HiddenFields[0].Value = action
		var out bytes.Buffer
		if err := RenderIdentityDefinitions(&out, view); err != nil {
			t.Fatal(err)
		}
		dom := identityDefinitionsTestDOM(t, out.String())
		forms := identityDefinitionsTestElements(dom, "form")
		if len(forms) != 1 || nodeAttr(forms[0], "method") != "post" || nodeAttr(forms[0], "action") != view.Confirmation.ActionURL {
			t.Fatal("delete confirmation lost original query lookup or gained GET mutation")
		}
		want := []string{"action", "siteid", "classid", "backurl", "csrf", "g"}
		if !reflect.DeepEqual(identityDefinitionsTestNames(forms[0]), want) {
			t.Fatal("delete lookup id moved into form instead of original query")
		}
		for _, a := range identityDefinitionsTestElements(dom, "a") {
			if strings.Contains(nodeAttr(a, "href"), "godel") {
				t.Fatal("GET delete mutation link was restored")
			}
		}
	}
}

func TestNativeIdentityDefinitionsPaletteIsExactOriginalLiteralNotRedesigned(t *testing.T) {
	const prefix = `{{define "identity-definitions-palette"}}`
	data, err := identityDefinitionsAssets.ReadFile("templates/identity_definitions_palette.html")
	if err != nil || !bytes.HasPrefix(data, []byte(prefix)) {
		t.Fatal("original static palette missing", err)
	}
	body := data[len(prefix):]
	end := bytes.Index(body, []byte("{{end}}"))
	if end < 0 {
		t.Fatal("palette template terminator missing")
	}
	if sum := fmt.Sprintf("%X", sha256.Sum256(body[:end])); sum != "F07EC84B9DCCBE4C35111D48B3965FFE33B1D79DC0428CA5EE9CE21E44FE690D" {
		t.Fatal("original 4482-byte palette literal changed", sum)
	}
	view := identityDefinitionsTestView(IdentityDefinitionsColorPage)
	var out bytes.Buffer
	if err := RenderIdentityDefinitions(&out, view); err != nil {
		t.Fatal(err)
	}
	dom := identityDefinitionsTestDOM(t, out.String())
	tables, cells := identityDefinitionsTestElements(dom, "table"), identityDefinitionsTestElements(dom, "td")
	if len(tables) != 5 || len(cells) != 40 || len(identityDefinitionsTestElements(dom, "form")) != 0 || nodeAttr(cells[0], "bgcolor") != "#000000" || nodeAttr(cells[39], "bgcolor") != "#ff00ff" {
		t.Fatal("original five-table forty-color palette changed")
	}
	for i, table := range tables {
		if nodeAttr(table, "cellpadding") != "8" || nodeAttr(table, "border") != "1" || i < 4 && nodeAttr(table, "align") != "center" || i == 4 && nodeAttr(table, "align") != "" {
			t.Fatal("original palette table attributes changed", i)
		}
	}
}

func TestNativeIdentityDefinitionsDeniedAndPasswordPagesStripPrivateFieldsWithoutMutation(t *testing.T) {
	for _, outcome := range []IdentityDefinitionsOutcome{IdentityDefinitionsDenied, IdentityDefinitionsPending, IdentityDefinitionsPasswordRequired, IdentityDefinitionsPasswordRejected} {
		view := identityDefinitionsTestView(IdentityDefinitionsListPage)
		view.Outcome, view.Message = outcome, "Actual admission result"
		view.Form.SubjectName = "private-definition"
		view.List.InfoForm.Content = "private-card-info"
		view.INFO, view.ErrorText, view.CustomLayout = "ADDOK", "private-error", &NativePageLayout{}
		if outcome == IdentityDefinitionsPasswordRequired || outcome == IdentityDefinitionsPasswordRejected {
			view.PasswordPrompt = &IdentityDefinitionsPasswordPrompt{ActionURL: IdentityDefinitionsPath, ClientIP: "127.0.0.1", HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}}}
		}
		var out bytes.Buffer
		if err := RenderIdentityDefinitions(&out, view); err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"private-definition", "private-card-info", "private-error", `data-identity-row`, "\u6dfb\u52a0\u6210\u529f"} {
			if strings.Contains(out.String(), private) {
				t.Fatal("denied/password page leaked private or success projection", outcome, private)
			}
		}
		if view.Form.SubjectName != "private-definition" || view.List.InfoForm.Content != "private-card-info" || view.INFO != "ADDOK" || view.CustomLayout == nil {
			t.Fatal("private stripping mutated original producer")
		}
		if view.PasswordPrompt != nil && (!strings.Contains(out.String(), `name="needpassword" value=""`) || strings.Contains(out.String(), `name="sid"`)) {
			t.Fatal("real password gate missing or reflected a SID")
		}
	}
}

func TestNativeIdentityDefinitionsInvalidProjectionFailsBeforeAnyHTML(t *testing.T) {
	for name, mutate := range map[string]func(*IdentityDefinitionsView){
		"unknown page":       func(v *IdentityDefinitionsView) { v.Page = "SELECTION_OF_TARGET_USER" },
		"unknown INFO":       func(v *IdentityDefinitionsView) { v.INFO = "OK" },
		"missing card_info":  func(v *IdentityDefinitionsView) { v.List.InfoForm = nil },
		"false empty branch": func(v *IdentityDefinitionsView) { v.List.NoDefinitions = true },
		"missing csrf":       func(v *IdentityDefinitionsView) { v.Form.HiddenFields[len(v.Form.HiddenFields)-1].Value = "" },
		"hidden SID": func(v *IdentityDefinitionsView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{Name: "sid", Value: "private"})
		},
		"shadow content": func(v *IdentityDefinitionsView) {
			v.List.InfoForm.HiddenFields = append(v.List.InfoForm.HiddenFields, NativeHiddenField{Name: "content", Value: "forged"})
		},
		"hidden order": func(v *IdentityDefinitionsView) {
			v.Form.HiddenFields[0], v.Form.HiddenFields[1] = v.Form.HiddenFields[1], v.Form.HiddenFields[0]
		},
		"upload ambiguity":      func(v *IdentityDefinitionsView) { v.Form.Upload = &IdentityDefinitionsUpload{} },
		"missing upload reason": func(v *IdentityDefinitionsView) { v.Form.UploadPendingReason = "" },
		"row target mismatch": func(v *IdentityDefinitionsView) {
			v.List.Rows[0].Modify.URL = IdentityDefinitionsModifyPath + "?siteid=1000&id=9"
		},
		"GET mutation": func(v *IdentityDefinitionsView) {
			v.List.Rows[0].Delete.URL = IdentityDefinitionsDeletePath + "?siteid=1000&id=7&action=godel"
		},
		"legacy URL": func(v *IdentityDefinitionsView) { v.Form.ColorLink.URL = "/bbs/smalltypelist_color.aspx?siteid=1000" },
		"nested SID": func(v *IdentityDefinitionsView) {
			v.Form.ColorLink.URL = IdentityDefinitionsColorPath + "?siteid=1000&backurl=" + url.QueryEscape(IdentityDefinitionsPath+"?siteid=1000&sid=private")
		},
		"permission pretends installed": func(v *IdentityDefinitionsView) {
			v.List.Rows[0].Permission.URL = "/bbs/togroupview.html?siteid=1000&toid=7"
		},
		"cross-site return": func(v *IdentityDefinitionsView) { v.ReturnLinks[0].URL = "/admin/site-settings.html?siteid=999" },
	} {
		t.Run(name, func(t *testing.T) {
			view := identityDefinitionsTestView(IdentityDefinitionsListPage)
			mutate(&view)
			var out bytes.Buffer
			if err := RenderIdentityDefinitions(&out, view); err == nil || out.Len() != 0 {
				t.Fatal("invalid DTO emitted partial HTML", err)
			}
		})
	}
}
