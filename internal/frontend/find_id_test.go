package frontend

import (
	"bytes"
	"html/template"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// SOURCE_NOT_RUN: display fixtures do not query accounts or establish identity.
func findIDTemplateFixture() FindIDView {
	return FindIDView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "QA native site", Lang: "2"},
		Outcome:     FindIDForm,
		Form: &FindIDManualForm{
			ActionURL: FindIDPath, Email: "qa@example.test",
			HiddenFields: []NativeHiddenField{{"siteid", "1000"}, {"sid", ""}, {"action", "query"}, {"csrf", "QA independent CSRF"}},
		},
		ReturnLinks: []BookListLink{
			{Key: "login", Label: "QA return login", URL: "/waplogin.html?siteid=1000"},
			{Key: "home", Label: "QA return home", URL: "/wapindex.html?siteid=1000"},
			{Key: "recovery", Label: "QA return recovery", PendingReason: "QA actual recovery capability pending"},
		},
	}
}

func renderFindIDTemplateFixture(t *testing.T, view FindIDView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderFindID(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func findIDAssertAtomic(t *testing.T, view FindIDView) {
	t.Helper()
	var body bytes.Buffer
	if err := RenderFindID(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("invalid find ID view emitted a partial page")
	}
}

func TestFindIDRendererOutcomesDoNotInventAdmissionOrReceipts(t *testing.T) {
	for _, outcome := range []FindIDOutcome{FindIDForm, FindIDRequired, FindIDNotFound, FindIDQueryConfirmed} {
		for _, admitted := range []bool{false, true} {
			view := findIDTemplateFixture()
			view.Outcome, view.Message = outcome, "QA actual service outcome"
			if !admitted {
				view.Form = nil
			}
			if outcome == FindIDQueryConfirmed {
				view.Receipt = &FindIDQueryReceipt{ResultText: "QA public IDs 102 / 205 / 102", QueryConfirmed: true}
			}
			output := renderFindIDTemplateFixture(t, view)
			if strings.Contains(output, `data-find-id-slot="form"`) != admitted || strings.Contains(output, `data-find-id-slot="receipt"`) != (outcome == FindIDQueryConfirmed) {
				t.Fatal("outcome fabricated or removed real admission/result")
			}
			if view.Receipt != nil && strings.Count(output, view.Receipt.ResultText) != 1 {
				t.Fatal("query result was duplicated, reordered or deduplicated")
			}
		}
	}
	for name, mutate := range map[string]func(*FindIDView){
		"nil receipt":         func(v *FindIDView) { v.Receipt = nil },
		"not confirmed":       func(v *FindIDView) { v.Receipt.QueryConfirmed = false },
		"empty public result": func(v *FindIDView) { v.Receipt.ResultText = " \t" },
		"invalid result text": func(v *FindIDView) { v.Receipt.ResultText = "bad\x00result" },
		"unknown outcome":     func(v *FindIDView) { v.Outcome = "GUESS" },
		"unconfirmed outcome": func(v *FindIDView) { v.Outcome = FindIDNotFound },
		"missing explanation": func(v *FindIDView) { v.Message = "" },
	} {
		t.Run(name, func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Outcome, view.Message = FindIDQueryConfirmed, "QA actual receipt"
			view.Receipt = &FindIDQueryReceipt{ResultText: "QA public result", QueryConfirmed: true}
			mutate(&view)
			findIDAssertAtomic(t, view)
		})
	}
}

func TestFindIDRendererHiddenBindingIsExactAndAtomic(t *testing.T) {
	for name, mutate := range map[string]func(*FindIDView){
		"wrong action URL": func(v *FindIDView) { v.Form.ActionURL = "/id.aspx" },
		"action query URL": func(v *FindIDView) { v.Form.ActionURL += "?siteid=1000" },
		"wrong site":       func(v *FindIDView) { v.Form.HiddenFields[0].Value = "2000" },
		"wrong SID":        func(v *FindIDView) { v.Form.HiddenFields[1].Value = "PRIVATE" },
		"wrong action":     func(v *FindIDView) { v.Form.HiddenFields[2].Value = "reset" },
		"blank CSRF":       func(v *FindIDView) { v.Form.HiddenFields[3].Value = " " },
		"missing CSRF":     func(v *FindIDView) { v.Form.HiddenFields = v.Form.HiddenFields[:3] },
		"missing site":     func(v *FindIDView) { v.Form.HiddenFields = v.Form.HiddenFields[1:] },
		"empty site":       func(v *FindIDView) { v.SiteID = "" },
		"invalid UTF8":     func(v *FindIDView) { v.SiteName = "bad\xffname" },
		"invalid input":    func(v *FindIDView) { v.Form.Email = "bad\x00email" },
		"duplicate CSRF": func(v *FindIDView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"csrf", "other"})
		},
	} {
		t.Run(name, func(t *testing.T) { view := findIDTemplateFixture(); mutate(&view); findIDAssertAtomic(t, view) })
	}
	for _, field := range []string{"classid", "CSRF", "password", "codechecks", "checkcode", "token"} {
		t.Run("unexpected-"+field, func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{field, "PRIVATE"})
			findIDAssertAtomic(t, view)
		})
	}
	view := findIDTemplateFixture()
	view.Form.Email = ""
	renderFindIDTemplateFixture(t, view)
}

func TestFindIDRendererCompleteReturnsAreBoundToPurposeAndSite(t *testing.T) {
	for _, target := range []string{"/wapgetpw.html?siteid=1000", "/wapgetp.html?siteid=1000&classid=0"} {
		view := findIDTemplateFixture()
		view.ReturnLinks[2].URL, view.ReturnLinks[2].PendingReason = target, ""
		renderFindIDTemplateFixture(t, view)
	}
	for _, target := range []string{"/book_list.html?siteid=1000", "/id.html?siteid=1000", "/id.aspx?siteid=1000", "/wapgetpw.html?siteid=2000", "/wapgetpw.html?siteid=1000&sid=PRIVATE", "/wapgetpw.html?siteid=1000&email=PRIVATE", "/wapgetpw.html?siteid=1000&siteid=1000", "/wapgetpw.html?siteid=1000#retry", "https://outside.test/wapgetpw.html?siteid=1000"} {
		view := findIDTemplateFixture()
		view.ReturnLinks[2].URL, view.ReturnLinks[2].PendingReason = target, ""
		findIDAssertAtomic(t, view)
	}
	for name, mutate := range map[string]func(*FindIDView){
		"missing recovery": func(v *FindIDView) { v.ReturnLinks = v.ReturnLinks[:2] },
		"wrong purpose":    func(v *FindIDView) { v.ReturnLinks[0].URL = "/wapindex.html?siteid=1000" },
		"duplicate key":    func(v *FindIDView) { v.ReturnLinks[2].Key = "home" },
		"unknown key":      func(v *FindIDView) { v.ReturnLinks[2].Key = "forum" },
		"unexplained nil":  func(v *FindIDView) { v.ReturnLinks[2].PendingReason = "" },
		"invalid pending":  func(v *FindIDView) { v.ReturnLinks[2].PendingReason = "bad\x00reason" },
		"no active return": func(v *FindIDView) {
			for i := range v.ReturnLinks {
				v.ReturnLinks[i].URL, v.ReturnLinks[i].PendingReason = "", "QA unavailable"
			}
		},
	} {
		t.Run(name, func(t *testing.T) { view := findIDTemplateFixture(); mutate(&view); findIDAssertAtomic(t, view) })
	}
}

func TestFindIDRendererSafeOutcomesStripPrivateRetryWithoutInventingRegistration(t *testing.T) {
	for _, outcome := range []FindIDOutcome{FindIDDenied, FindIDPending, FindIDReviewRequired} {
		for _, member := range []bool{false, true} {
			view := findIDTemplateFixture()
			view.Outcome, view.Message, view.SID = outcome, "QA safe actual outcome", "PRIVATE-SID"
			view.Form.ActionURL, view.Form.Email = "PRIVATE-ACTION", "PRIVATE-EMAIL"
			view.Receipt = &FindIDQueryReceipt{ResultText: "PRIVATE-RESULT", QueryConfirmed: true}
			view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID CUSTOM"}
			if member {
				view.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&sid=PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=PRIVATE-SID", RegistrationURL: "/wapreg.html?siteid=1000"}
			}
			output := renderFindIDTemplateFixture(t, view)
			for _, forbidden := range []string{"PRIVATE", "<form", `data-find-id-slot="receipt"`} {
				if strings.Contains(output, forbidden) {
					t.Fatal("safe outcome leaked private content or retry capability")
				}
			}
			if !strings.Contains(output, view.Message) || !strings.Contains(output, "QA return recovery") || !strings.Contains(output, "QA return login") || !strings.Contains(output, "QA return home") || strings.Contains(output, `/myfile.html?`) != member {
				t.Fatal("safe outcome lost real chrome or complete safe returns")
			}
			if (!member || outcome == FindIDReviewRequired) && strings.Contains(output, `<a data-account-link="register"`) {
				t.Fatal("safe fallback invented registration or review exposed a retry")
			}
			if view.Form.Email != "PRIVATE-EMAIL" || view.CustomLayout.Template != "PRIVATE INVALID CUSTOM" {
				t.Fatal("safe renderer mutated service state")
			}
		}
	}
	standalone := findIDTemplateFixture()
	output := renderFindIDTemplateFixture(t, standalone)
	if strings.Contains(output, `data-account-link="register"`) || strings.Contains(output, `data-native-slot="header"`) || strings.Contains(output, `data-native-slot="footer"`) || standalone.Navigation != nil {
		t.Fatal("default independent FindID invented account chrome or registration")
	}
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "safe-chrome", true: "custom-chrome"}[custom], func(t *testing.T) {
			view := findIDTemplateFixture()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
			} else {
				view.Outcome, view.Message = FindIDPending, "QA safe actual fallback outcome"
			}
			output := renderFindIDTemplateFixture(t, view)
			if strings.Contains(output, `<a data-account-link="register"`) || !strings.Contains(output, `<span data-account-link="register"`) || !strings.Contains(output, "no registration capability was supplied") || view.Navigation != nil {
				t.Fatal("nil navigation invented registration or lost explicit pending reason")
			}
			for _, marker := range []string{`data-native-slot="header"`, `data-native-slot="body"`, `data-native-slot="footer"`} {
				if !strings.Contains(output, marker) {
					t.Fatal("safe/custom FindID lost complete protected chrome", marker)
				}
			}
			view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: "/waplogin.html?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}
			if !strings.Contains(renderFindIDTemplateFixture(t, view), `<a data-account-link="register"`) {
				t.Fatal("renderer removed a service-supplied registration capability")
			}
		})
	}
}

func TestFindIDRendererPublicChromeKeepsOnlyHiddenSIDAndClonesState(t *testing.T) {
	view := findIDTemplateFixture()
	view.SID, view.Form.HiddenFields[1].Value = "QA-PRIVATE-SID", "QA-PRIVATE-SID"
	view.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&SID=QA-PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=QA-PRIVATE-SID", RegistrationURL: "/wapreg.html?siteid=1000"}
	output := renderFindIDTemplateFixture(t, view)
	hidden := 0
	z := html.NewTokenizer(strings.NewReader(output))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		name, value := "", ""
		for _, attr := range token.Attr {
			if attr.Key == "name" {
				name = attr.Val
			}
			if attr.Key == "value" {
				value = attr.Val
			}
			if attr.Key == "href" || attr.Key == "action" || attr.Key == "src" {
				u, err := url.Parse(attr.Val)
				if err != nil || strings.Contains(attr.Val, view.SID) || u.Query().Get("sid") != "" || u.Query().Get("SID") != "" {
					t.Fatal("public chrome exposed SID")
				}
			}
		}
		if name == "sid" && value == view.SID {
			hidden++
		}
	}
	if hidden != 1 || view.Form.HiddenFields[1].Value != view.SID || !strings.Contains(view.Navigation.MyFileURL, "SID=QA-PRIVATE-SID") {
		t.Fatal("form SID binding or source navigation was changed")
	}
	view.Stylesheets = []string{"/Template/site.css"}
	view.Receipt = &FindIDQueryReceipt{ResultText: "QA original receipt"}
	view.CustomLayout = &NativePageLayout{Template: "QA original custom"}
	copy := cloneFindIDView(view)
	copy.Form.HiddenFields[0].Value, copy.Form.Email, copy.ReturnLinks[0].Label = "changed", "changed", "changed"
	copy.Stylesheets[0], copy.Navigation.MyFileURL, copy.Receipt.ResultText, copy.CustomLayout.Template = "changed", "changed", "changed", "changed"
	if view.Form.HiddenFields[0].Value != "1000" || view.Form.Email != "qa@example.test" || view.ReturnLinks[0].Label != "QA return login" || view.Stylesheets[0] != "/Template/site.css" || !strings.Contains(view.Navigation.MyFileURL, "QA-PRIVATE-SID") || view.Receipt.ResultText != "QA original receipt" || view.CustomLayout.Template != "QA original custom" {
		t.Fatal("find ID clone aliases producer state")
	}
}

func TestFindIDRendererEscapesCompleteDefaultCustomAtomicallyAndPreservesLabels(t *testing.T) {
	view := findIDTemplateFixture()
	view.Form.Email, view.Message = `email<&>"<script>input</script>`, `<script>message</script>`
	for _, custom := range []bool{false, true} {
		if custom {
			view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-find-id-custom="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
		}
		output := renderFindIDTemplateFixture(t, view)
		markers := []string{`data-native-slot="body"`, FindIDStylesheetPath, template.HTMLEscapeString(view.Message), template.HTMLEscapeString(view.Form.Email)}
		if custom {
			markers = append(markers, `data-native-slot="header"`, `data-native-slot="footer"`, `class="kl-native-search"`, "QA return recovery")
		}
		for _, marker := range markers {
			if !strings.Contains(output, marker) {
				t.Fatal("complete find ID document lost source content", marker)
			}
		}
		if !custom && (strings.Contains(output, `data-native-slot="header"`) || strings.Contains(output, `data-native-slot="footer"`) || strings.Contains(output, `data-find-id-slot="return"`)) {
			t.Fatal("default FindID gained a public shell or extra return navigation")
		}
		if strings.Contains(output, view.Message) || strings.Contains(output, `type="password"`) || strings.Contains(output, `name="codechecks"`) {
			t.Fatal("renderer executed data or invented credential controls")
		}
	}
	view.CustomLayout.Template = `<html><body>{{template "native-page-body" .Page}}</body></html>`
	findIDAssertAtomic(t, view)
	view.CustomLayout.Template = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}<p>{{.Page.Form.Password}}</p></body></html>`
	findIDAssertAtomic(t, view)
	for _, lang := range []string{"0", "1", "2"} {
		labels := findIDLabelsFor(lang)
		for _, key := range []string{"Title", "Email", "EmailPlaceholder", "Submit", "Result", "Return"} {
			if strings.TrimSpace(labels[key]) == "" {
				t.Fatal("find ID label is missing", lang, key)
			}
		}
		if strings.Contains(strings.ToLower(labels["Submit"]), "next") {
			t.Fatal("query ID action was replaced with recovery Next")
		}
	}
}
