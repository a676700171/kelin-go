package frontend

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func registrationTemplateDocument(t *testing.T, source string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func registrationOriginalHasClass(node *html.Node, class string) bool {
	actual, _ := registrationTemplateAttr(node, "class")
	return strings.Contains(" "+actual+" ", " "+class+" ")
}

func registrationOriginalPosition(t *testing.T, root, target *html.Node) int {
	t.Helper()
	for i, node := range registrationTemplateNodes(root, func(*html.Node) bool { return true }) {
		if node == target {
			return i
		}
	}
	t.Fatal("registration node disappeared from the original body")
	return -1
}

func registrationOriginalBefore(t *testing.T, root, first, last *html.Node) {
	t.Helper()
	if registrationOriginalPosition(t, root, first) >= registrationOriginalPosition(t, root, last) {
		t.Fatal("registration reordered original page content")
	}
}

// WapReg.aspx: HTML branch lines 258-421, with password/privacy exceptions
// inherited from the previously validated native registration contract.
func TestRegistrationOriginalManualBodyDefaultCustomAndSelectedShell(t *testing.T) {
	for _, mode := range []string{"0", "4", "5"} {
		for _, selected := range []bool{false, true} {
			for _, custom := range []bool{false, true} {
				name := "mode-" + mode
				if selected {
					name += "-selected"
				}
				if custom {
					name += "-custom"
				}
				t.Run(name, func(t *testing.T) {
					view := registrationTemplateFixture()
					view.Mode, view.Lang = mode, "0"
					view.Form.InvitationRequired = mode == "4"
					if mode == "5" {
						view.Form.EmailHint = "Provider requires actual mailbox activation"
					}
					view.Form.AgreementText = []string{"Provider agreement introduction", "Provider agreement paragraph one", "Provider agreement paragraph two", "Provider agreement paragraph three"}
					view.ReturnLinks = []BookListLink{
						{Key: "login", Label: "Provider return login", URL: "/waplogin.html?siteid=1000&classid=9"},
						{Key: "home", Label: "Provider return home", URL: "/wapindex.html?siteid=1000&classid=0"},
					}
					if selected {
						view.Header = &NativeHeaderPresentation{LogoURL: "/images/selected-logo.png", LogoAlt: "Selected provider logo", Menu: []NativeHeaderLink{{Label: "Selected provider menu", URL: "/wapindex.html?siteid=1000&classid=9"}}}
						view.Footer = &NativeFooterPresentation{Copyright: []NativeFooterPart{{Text: "Selected provider copyright"}}}
					}
					if custom {
						view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-registration-original-custom="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
					}
					source := renderRegistrationTemplateFixture(t, view)
					doc := registrationTemplateDocument(t, source)
					main := registrationTemplateByAttr(t, doc, "data-native-slot", "body")
					if !registrationOriginalHasClass(main, "kl-native-registration-page") || registrationOriginalHasClass(main, "mains") {
						t.Fatal("registration inferred an original outer-shell width from the header")
					}
					title := registrationTemplateByAttr(t, main, "id", "registration-title")
					if title.Data != "div" || !registrationOriginalHasClass(title, "subtitle") || registrationTemplateText(title) != "\u6ce8\u518c\u666e\u901a\u4f1a\u5458" {
						t.Fatal("registration lost original subtitle")
					}
					if redesigned := registrationTemplateNodes(main, func(n *html.Node) bool {
						return n.Type == html.ElementNode && (registrationOriginalHasClass(n, "kl-native-card") || n.Data == "h1" || n.Data == "h2" || n.Data == "h3")
					}); len(redesigned) != 0 {
						t.Fatal("registration invented a card or section headline absent from original source")
					}
					form := registrationTemplateByAttr(t, main, "data-registration-slot", "form")
					if form.Parent.Data != "div" || !registrationOriginalHasClass(form.Parent, "content") {
						t.Fatal("manual registration escaped original content block")
					}
					registrationOriginalBefore(t, main, title, form)
					for _, control := range registrationTemplateNodes(form, func(n *html.Node) bool {
						kind, _ := registrationTemplateAttr(n, "type")
						return n.Type == html.ElementNode && (n.Data == "select" || n.Data == "input" && kind != "hidden" && kind != "submit")
					}) {
						if !registrationOriginalHasClass(control, "txt") {
							t.Fatal("manual registration lost original txt control class")
						}
						id, _ := registrationTemplateAttr(control, "id")
						label := registrationTemplateByAttr(t, form, "for", id)
						if !strings.Contains(registrationTemplateText(label), "*:") {
							t.Fatal("manual registration lost original mandatory label text")
						}
						registrationOriginalBefore(t, form, label, control)
					}
					captcha := registrationTemplateByAttr(t, form, "data-registration-slot", "captcha")
					code := registrationTemplateByAttr(t, form, "name", "codecheck")
					if size, _ := registrationTemplateAttr(code, "size"); size != "4" {
						t.Fatal("captcha input changed original size attribute")
					}
					registrationOriginalBefore(t, form, captcha, code)
					if mode == "4" {
						invitation := registrationTemplateByAttr(t, form, "name", "regcode")
						if size, _ := registrationTemplateAttr(invitation, "size"); size != "8" {
							t.Fatal("invitation input changed original size attribute")
						}
						registrationOriginalBefore(t, form, invitation, captcha)
					}
					agreement := registrationTemplateByAttr(t, form, "data-registration-slot", "agreement")
					referral := registrationTemplateByAttr(t, form, "data-registration-slot", "referral")
					registrationOriginalBefore(t, form, code, referral)
					registrationOriginalBefore(t, form, referral, agreement)
					paragraphs := registrationTemplateNodes(agreement, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "p" })
					if len(paragraphs) != len(view.Form.AgreementText) {
						t.Fatal("agreement paragraphs disappeared or were duplicated")
					}
					for i, paragraph := range paragraphs {
						if registrationTemplateText(paragraph) != view.Form.AgreementText[i] {
							t.Fatal("agreement paragraph order or complete text changed")
						}
					}
					submit := registrationTemplateByAttr(t, form, "name", "g")
					if !registrationOriginalHasClass(submit, "btn") {
						t.Fatal("registration submit lost original btn class")
					}
					registrationOriginalBefore(t, form, agreement, submit)
					for _, hidden := range registrationTemplateNodes(form, func(n *html.Node) bool {
						kind, _ := registrationTemplateAttr(n, "type")
						return n.Type == html.ElementNode && n.Data == "input" && kind == "hidden"
					}) {
						registrationOriginalBefore(t, form, agreement, hidden)
						registrationOriginalBefore(t, form, hidden, submit)
					}
					remark := registrationTemplateByAttr(t, main, "data-registration-slot", "remark")
					returns := registrationTemplateByAttr(t, main, "data-registration-slot", "return")
					if !registrationOriginalHasClass(remark, "tip") || !registrationOriginalHasClass(returns, "btBox") {
						t.Fatal("registration lost original remark/return containers")
					}
					returnNav := registrationTemplateByAttr(t, returns, "class", "bt2")
					returnNodes := registrationTemplateNodes(returnNav, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
					if len(returnNodes) != 2 {
						t.Fatal("original two-link return menu was lost")
					}
					for i, link := range view.ReturnLinks {
						href, _ := registrationTemplateAttr(returnNodes[i], "href")
						if href != link.URL || registrationTemplateText(returnNodes[i]) != link.Label {
							t.Fatal("registration rewrote supplied original return navigation")
						}
					}
					registrationOriginalBefore(t, main, form, remark)
					registrationOriginalBefore(t, main, remark, returns)
					for _, slot := range []string{"header", "body", "footer"} {
						registrationTemplateByAttr(t, doc, "data-native-slot", slot)
					}
					if strings.Contains(source, `data-registration-original-custom="1"`) != custom ||
						strings.Contains(source, "Selected provider logo") != selected ||
						strings.Contains(source, "Selected provider menu") != selected ||
						strings.Contains(source, "Selected provider copyright") != selected {
						t.Fatal("registration changed selected Top/Down or custom shell presentation")
					}
				})
			}
		}
	}
}

// WapReg.aspx: SMS notes precede btBox/bt2, then names and real RegTime.
func TestRegistrationOriginalSMSParagraphActionsAndRecentTimes(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "custom"}[custom], func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.SMS = "3", registrationTemplateSMSFixture(view)
			view.SMS.MaskedRecentNames = nil
			view.SMS.RecentAccounts = []RegistrationRecentAccount{{MaskedName: "first*****", RegisteredAtDisplay: "11-15 08:09"}, {MaskedName: "next****", RegisteredAtDisplay: "02-29 23:59"}}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
			}
			doc := registrationTemplateDocument(t, renderRegistrationTemplateFixture(t, view))
			main := registrationTemplateByAttr(t, doc, "data-native-slot", "body")
			form := registrationTemplateByAttr(t, main, "data-registration-slot", "form")
			sms := registrationTemplateByAttr(t, main, "data-registration-slot", "sms")
			if form.Parent != sms.Parent || !registrationOriginalHasClass(sms.Parent, "content") {
				t.Fatal("combined registration modes lost original shared content container")
			}
			registrationOriginalBefore(t, main, form, sms)
			refresh := registrationTemplateByAttr(t, sms, "data-registration-link", view.SMS.Refresh.Key)
			if !registrationOriginalHasClass(refresh.Parent, "bt2") || !registrationOriginalHasClass(refresh.Parent.Parent, "btBox") {
				t.Fatal("SMS refresh/error menu lost original btBox/bt2")
			}
			for _, note := range view.SMS.Notes {
				nodes := registrationTemplateNodes(sms, func(n *html.Node) bool {
					return n.Type == html.ElementNode && n.Data == "p" && registrationTemplateText(n) == note
				})
				if len(nodes) != 1 {
					t.Fatal("SMS provider note was omitted or duplicated")
				}
				registrationOriginalBefore(t, sms, nodes[0], refresh)
			}
			recent := registrationTemplateByAttr(t, sms, "data-registration-slot", "recent")
			registrationOriginalBefore(t, sms, refresh, recent)
			names := registrationTemplateNodes(recent, func(n *html.Node) bool {
				actual, _ := registrationTemplateAttr(n, "data-registration-recent")
				return actual == "name"
			})
			times := registrationTemplateNodes(recent, func(n *html.Node) bool {
				actual, _ := registrationTemplateAttr(n, "data-registration-recent")
				return actual == "time"
			})
			if len(names) != len(view.SMS.RecentAccounts) || len(times) != len(names) {
				t.Fatal("registration invented or omitted recent-account rows")
			}
			for i, account := range view.SMS.RecentAccounts {
				if registrationTemplateText(names[i]) != account.MaskedName || registrationTemplateText(times[i]) != account.RegisteredAtDisplay ||
					names[i].Parent != times[i].Parent || !registrationOriginalHasClass(times[i], "right") {
					t.Fatal("registration changed supplied masked names, original order or right-aligned RegTime")
				}
				registrationOriginalBefore(t, recent, names[i], times[i])
			}
			registrationOriginalBefore(t, main, sms, registrationTemplateByAttr(t, main, "data-registration-slot", "remark"))
		})
	}
}

func TestRegistrationOriginalOutcomeTipAndReceiptParagraphs(t *testing.T) {
	for _, outcome := range []RegistrationOutcome{RegistrationCaptchaError, RegistrationClosed, RegistrationCreated} {
		t.Run(string(outcome), func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Outcome, view.Message = outcome, "Actual provider outcome"
			if outcome == RegistrationCreated {
				view.Form = nil
				view.Receipt = &RegistrationReceipt{Username: "Actual user", UserID: "42", Email: "real@example.test", MailMessage: "Actual mail result", Continue: &BookListLink{Key: "continue", Label: "Actual continuation", URL: "/myfile.html?siteid=1000&classid=9"}}
			}
			doc := registrationTemplateDocument(t, renderRegistrationTemplateFixture(t, view))
			main := registrationTemplateByAttr(t, doc, "data-native-slot", "body")
			title := registrationTemplateByAttr(t, main, "id", "registration-title")
			message := registrationTemplateByAttr(t, main, "data-registration-slot", "message")
			if !registrationOriginalHasClass(message, "tip") {
				t.Fatal("registration outcome lost original tip")
			}
			registrationOriginalBefore(t, main, title, message)
			if outcome == RegistrationCaptchaError {
				registrationOriginalBefore(t, main, message, registrationTemplateByAttr(t, main, "data-registration-slot", "form"))
			}
			if outcome == RegistrationCreated {
				receipt := registrationTemplateByAttr(t, message, "data-registration-slot", "receipt")
				if tables := registrationTemplateNodes(receipt, func(n *html.Node) bool { return n.Type == html.ElementNode && (n.Data == "dl" || n.Data == "table") }); len(tables) != 0 {
					t.Fatal("registration receipt was redesigned as a table/card instead of original paragraphs")
				}
			}
			if outcome != RegistrationCaptchaError && registrationTemplateSlotCount(doc, "form") != 0 {
				t.Fatal("closed or complete registration offered a new registration write")
			}
		})
	}
}

func TestRegistrationOriginalCSSKeepsUnclaimedShellAndCompactControls(t *testing.T) {
	value, err := registrationAssets.ReadFile("assets/registration.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(value)
	for _, required := range []string{"main.kl-native-registration-page", "max-width: none;", "padding: 0;", "min-height: 32px;", "height: 32px;", "width: 100%;", ".kl-registration .bt2", "width: 50%;", "overflow-wrap: anywhere;", "white-space: pre-wrap;", "height: auto;", ":where(.kl-registration .subtitle)"} {
		if !strings.Contains(css, required) {
			t.Fatalf("original registration geometry contract missing %q", required)
		}
	}
	for _, invented := range []string{"540px", "720px", "960px", ".mains", ".kl-native-card", "display: grid", "overflow-x: hidden", "white-space: nowrap", ".kl-native-header", ".lz-form"} {
		if strings.Contains(css, invented) {
			t.Fatalf("registration leaked an unproven shell/redesign/clipping rule %q", invented)
		}
	}
}

func registrationTemplateAttr(node *html.Node, key string) (string, bool) {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val, true
		}
	}
	return "", false
}

func registrationTemplateNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if match(node) {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func registrationTemplateByAttr(t *testing.T, root *html.Node, key, value string) *html.Node {
	t.Helper()
	nodes := registrationTemplateNodes(root, func(node *html.Node) bool {
		actual, ok := registrationTemplateAttr(node, key)
		return node.Type == html.ElementNode && ok && actual == value
	})
	if len(nodes) != 1 {
		t.Fatalf("expected one %s=%q node, found %d", key, value, len(nodes))
	}
	return nodes[0]
}

func registrationTemplateText(root *html.Node) string {
	var text strings.Builder
	for _, node := range registrationTemplateNodes(root, func(node *html.Node) bool { return node.Type == html.TextNode }) {
		text.WriteString(node.Data)
	}
	return text.String()
}

func registrationTemplateSlotCount(root *html.Node, slot string) int {
	return len(registrationTemplateNodes(root, func(node *html.Node) bool {
		value, ok := registrationTemplateAttr(node, "data-registration-slot")
		return node.Type == html.ElementNode && ok && value == slot
	}))
}

func registrationTemplateSMSFixture(view RegistrationView) *RegistrationSMSDisplay {
	return &RegistrationSMSDisplay{
		Message: "Provider instructions <sms> & complete message",
		Channels: []RegistrationSMSChannel{
			{Label: "Provider A", Number: "+8613800000101", Message: "reg A & <first>"},
			{Label: "Provider B", Number: "1069000102", Message: "reg B + second"},
		},
		StatusImage:       &BookViewImage{URL: "/images/registration-status.png", Alt: "Provider status <image>"},
		Refresh:           BookListLink{Key: "sms-refresh", Label: "Refresh provider state", URL: RegistrationPath + "?siteid=" + url.QueryEscape(view.SiteID)},
		Errors:            BookListLink{Key: "sms-errors", Label: "Provider errors", PendingReason: "Error capability not supplied"},
		MaskedRecentNames: []string{"u***1", "u***2 <masked>"},
		Notes:             []string{"Full provider note one", "Full provider note two & remaining content"},
	}
}

func TestRegistrationTemplateManualContract(t *testing.T) {
	for _, tc := range []struct{ mode, sex, selected string }{
		{"0", "", "0"}, {"0", "0", "0"}, {"0", "1", "1"}, {"4", "0", "0"}, {"5", "1", "1"},
	} {
		t.Run("mode-"+tc.mode+"-sex-"+tc.sex, func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.Form.Sex = tc.mode, tc.sex
			view.Form.InvitationRequired = tc.mode == "4"
			if tc.mode == "5" {
				view.Form.EmailHint = "The provider requires mailbox activation."
			}
			doc := registrationTemplateDocument(t, renderRegistrationTemplateFixture(t, view))
			main := registrationTemplateByAttr(t, doc, "data-native-slot", "body")
			outcome, _ := registrationTemplateAttr(main, "data-registration-outcome")
			mode, _ := registrationTemplateAttr(main, "data-registration-mode")
			if outcome != string(view.Outcome) || mode != view.Mode {
				t.Fatal("registration QA markers changed the supplied outcome or mode")
			}
			form := registrationTemplateByAttr(t, doc, "data-registration-slot", "form")
			if method, _ := registrationTemplateAttr(form, "method"); method != "post" {
				t.Fatal("registration changed its POST contract")
			}
			if action, _ := registrationTemplateAttr(form, "action"); action != RegistrationPath {
				t.Fatalf("registration action is not its bare native path: %q", action)
			}
			var visible []string
			var hidden []NativeHiddenField
			controls := registrationTemplateNodes(form, func(node *html.Node) bool {
				return node.Type == html.ElementNode && (node.Data == "input" || node.Data == "select" || node.Data == "button" || node.Data == "textarea")
			})
			for _, control := range controls {
				name, _ := registrationTemplateAttr(control, "name")
				kind, _ := registrationTemplateAttr(control, "type")
				if kind == "hidden" {
					value, _ := registrationTemplateAttr(control, "value")
					hidden = append(hidden, NativeHiddenField{Name: name, Value: value})
				} else {
					visible = append(visible, name)
				}
			}
			want := []string{"tousername", "tonickname", "topassword", "toemail", "tosex"}
			if tc.mode == "4" {
				want = append(want, "regcode")
			}
			want = append(want, "codecheck", "g")
			if !reflect.DeepEqual(visible, want) || !reflect.DeepEqual(hidden, view.Form.HiddenFields) {
				t.Fatalf("visible/hidden fields reordered or invented: visible=%v hidden=%v", visible, hidden)
			}
			password := registrationTemplateByAttr(t, form, "name", "topassword")
			kind, _ := registrationTemplateAttr(password, "type")
			value, present := registrationTemplateAttr(password, "value")
			if kind != "password" || !present || value != "" {
				t.Fatal("password must be an explicit empty password control")
			}
			selected := registrationTemplateNodes(registrationTemplateByAttr(t, form, "name", "tosex"), func(node *html.Node) bool {
				_, ok := registrationTemplateAttr(node, "selected")
				return node.Type == html.ElementNode && node.Data == "option" && ok
			})
			if len(selected) != 1 {
				t.Fatalf("sex selected count=%d", len(selected))
			}
			if value, _ := registrationTemplateAttr(selected[0], "value"); value != tc.selected {
				t.Fatalf("sex selection changed: %q", value)
			}
			for _, control := range controls {
				for _, attr := range []string{"required", "maxlength", "pattern"} {
					if _, added := registrationTemplateAttr(control, attr); added {
						t.Fatalf("template invented validation rule %s", attr)
					}
				}
			}
		})
	}
}

func TestRegistrationTemplateCompleteEscapedTextAndCaptcha(t *testing.T) {
	for _, image := range []bool{false, true} {
		t.Run(map[bool]string{false: "text-captcha", true: "image-captcha"}[image], func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Form.Username = `user"><script>username</script>`
			view.Form.Nickname = `nickname <b>complete</b>`
			view.Form.Email = `mail<&>@example.test`
			view.Form.VerificationCode = `code<&>reply`
			view.Form.EmailHint = `email hint <em>complete</em>`
			view.Form.Referral = `referrer <script>not-executed</script>`
			for i := range view.Form.HiddenFields {
				if view.Form.HiddenFields[i].Name == "tj" {
					view.Form.HiddenFields[i].Value = view.Form.Referral
				}
			}
			view.Form.Agreement.Label = `Agreement <b>link</b>`
			view.Form.AgreementText = []string{`first <script>agreement</script>`, "last paragraph & complete\nsecond line"}
			view.Remark = `full remark <img src=x onerror=alert(1)>`
			view.Form.CaptchaText = `captcha <script>plain display</script>`
			view.Form.CaptchaImage = nil
			if image {
				view.Form.CaptchaText = ""
				view.Form.CaptchaImage = &BookViewImage{URL: "/images/registration-captcha.png", Alt: `captcha <alt>`}
			}
			source := renderRegistrationTemplateFixture(t, view)
			doc := registrationTemplateDocument(t, source)
			for name, want := range map[string]string{"tousername": view.Form.Username, "tonickname": view.Form.Nickname, "toemail": view.Form.Email, "codecheck": view.Form.VerificationCode} {
				if value, _ := registrationTemplateAttr(registrationTemplateByAttr(t, doc, "name", name), "value"); value != want {
					t.Errorf("escaped control %s lost complete value: %q", name, value)
				}
			}
			for slot, values := range map[string][]string{
				"email-hint": {view.Form.EmailHint}, "referral": {view.Form.Referral},
				"agreement": append([]string{view.Form.Agreement.Label}, view.Form.AgreementText...), "remark": {view.Remark},
			} {
				text := registrationTemplateText(registrationTemplateByAttr(t, doc, "data-registration-slot", slot))
				for _, value := range values {
					if !strings.Contains(text, value) {
						t.Errorf("slot %s lost complete text %q", slot, value)
					}
				}
			}
			captcha := registrationTemplateByAttr(t, doc, "data-registration-slot", "captcha")
			images := registrationTemplateNodes(captcha, func(node *html.Node) bool { return node.Type == html.ElementNode && node.Data == "img" })
			if image {
				if len(images) != 1 {
					t.Fatal("real captcha image omitted or duplicated")
				}
				if src, _ := registrationTemplateAttr(images[0], "src"); src != view.Form.CaptchaImage.URL {
					t.Fatal("captcha image URL changed")
				}
				if alt, _ := registrationTemplateAttr(images[0], "alt"); alt != view.Form.CaptchaImage.Alt {
					t.Fatal("captcha alternative text changed")
				}
				for _, attr := range []string{"width", "height", "style"} {
					if _, forced := registrationTemplateAttr(images[0], attr); forced {
						t.Fatal("captcha image forced into an input-sized box")
					}
				}
			} else if len(images) != 0 || !strings.Contains(registrationTemplateText(captcha), view.Form.CaptchaText) {
				t.Fatal("captcha text omitted or fabricated image added")
			}
			if strings.Contains(source, "<script>") || strings.Contains(source, "<em>complete</em>") || strings.Contains(source, "<img src=x") {
				t.Fatal("display-only content became executable markup")
			}
		})
	}
}

func TestRegistrationTemplateSMSMethodsAndPending(t *testing.T) {
	for _, tc := range []struct {
		mode                      string
		override, pending, manual bool
	}{
		{"1", false, false, false}, {"3", false, false, true},
		{"0", true, false, false}, {"4", true, false, false}, {"5", true, false, false},
		{"1", false, true, false},
	} {
		name := "mode-" + tc.mode
		if tc.override {
			name += "-override"
		}
		if tc.pending {
			name += "-pending"
		}
		t.Run(name, func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.SMSOverride = tc.mode, tc.override
			view.SMS = registrationTemplateSMSFixture(view)
			if !tc.manual {
				view.Form = nil
			}
			if tc.pending {
				view.SMS.Channels = nil
				view.SMS.PendingReason = "Real provider is not connected; registration is unavailable."
			}
			doc := registrationTemplateDocument(t, renderRegistrationTemplateFixture(t, view))
			if registrationTemplateSlotCount(doc, "form") != map[bool]int{false: 0, true: 1}[tc.manual] {
				t.Fatal("SMS mode changed manual form visibility")
			}
			sms := registrationTemplateByAttr(t, doc, "data-registration-slot", "sms")
			text := registrationTemplateText(sms)
			for _, want := range append(append([]string{view.SMS.Message}, view.SMS.MaskedRecentNames...), view.SMS.Notes...) {
				if !strings.Contains(text, want) {
					t.Errorf("SMS slot lost provider text %q", want)
				}
			}
			links := registrationTemplateNodes(sms, func(node *html.Node) bool {
				href, _ := registrationTemplateAttr(node, "href")
				return node.Type == html.ElementNode && node.Data == "a" && strings.HasPrefix(href, "sms:")
			})
			if len(links) != len(view.SMS.Channels) {
				t.Fatal("provider SMS channels invented, reordered or omitted")
			}
			for i, channel := range view.SMS.Channels {
				want := "sms:" + channel.Number + "?body=" + url.QueryEscape(channel.Message)
				if href, _ := registrationTemplateAttr(links[i], "href"); href != want || registrationTemplateText(links[i]) != channel.Number {
					t.Errorf("SMS channel %d changed its exact provider number/message", i)
				}
				if !strings.Contains(text, channel.Label) || !strings.Contains(text, channel.Message) {
					t.Fatal("SMS channel label or message absent")
				}
			}
			if tc.pending && !strings.Contains(text, view.SMS.PendingReason) {
				t.Fatal("provider pending reason disappeared")
			}
			refresh := registrationTemplateByAttr(t, sms, "data-registration-link", view.SMS.Refresh.Key)
			if href, _ := registrationTemplateAttr(refresh, "href"); href != view.SMS.Refresh.URL {
				t.Fatal("refresh navigation was fabricated")
			}
			errors := registrationTemplateByAttr(t, sms, "data-registration-link", view.SMS.Errors.Key)
			if errors.Data != "span" || !strings.Contains(registrationTemplateText(errors), view.SMS.Errors.PendingReason) {
				t.Fatal("pending provider errors became an active link")
			}
		})
	}
}

func TestRegistrationTemplateReceiptsDoNotImplyActivationOrLogin(t *testing.T) {
	for _, mode := range []string{"0", "5"} {
		t.Run("mode-"+mode, func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.Lang, view.Outcome = mode, "2", RegistrationCreated
			view.Message, view.Form, view.SMS = "Confirmed backend registration outcome.", nil, nil
			view.Receipt = &RegistrationReceipt{Username: "receipt-user", UserID: "321", Email: "receipt@example.test", MailMessage: "Actual provider mail result & details", ActivationRequired: mode == "5"}
			if mode == "0" {
				view.Receipt.Continue = &BookListLink{Key: "continue-login", Label: "Real login entrance", URL: "/waplogin.html?siteid=" + url.QueryEscape(view.SiteID)}
			}
			source := renderRegistrationTemplateFixture(t, view)
			doc := registrationTemplateDocument(t, source)
			receipt := registrationTemplateByAttr(t, doc, "data-registration-slot", "receipt")
			for key, want := range map[string]string{"username": view.Receipt.Username, "user-id": view.Receipt.UserID, "email": view.Receipt.Email, "mail": view.Receipt.MailMessage} {
				if registrationTemplateText(registrationTemplateByAttr(t, receipt, "data-registration-receipt", key)) != want {
					t.Errorf("receipt %s changed", key)
				}
			}
			if registrationTemplateSlotCount(doc, "form") != 0 || registrationTemplateSlotCount(doc, "sms") != 0 || strings.Contains(strings.ToLower(source), "http-equiv=\"refresh\"") || strings.Contains(source, "checkuser") || strings.Contains(source, "activationURL") {
				t.Fatal("receipt offered retry registration, automatic redirect or fabricated activation")
			}
			if mode == "5" {
				activation := registrationTemplateByAttr(t, receipt, "data-registration-slot", "activation")
				if !strings.Contains(registrationTemplateText(activation), "Complete account activation in your mailbox") {
					t.Fatal("mode5 activation waiting instruction absent")
				}
				if links := registrationTemplateNodes(receipt, func(node *html.Node) bool { return node.Type == html.ElementNode && node.Data == "a" }); len(links) != 0 {
					t.Fatal("mode5 offered immediate login/activation link")
				}
			} else {
				link := registrationTemplateByAttr(t, receipt, "data-registration-link", view.Receipt.Continue.Key)
				if href, _ := registrationTemplateAttr(link, "href"); href != view.Receipt.Continue.URL {
					t.Fatal("real continuation omitted or altered")
				}
			}
			if view.SID != "" && strings.Contains(source, view.SID) {
				t.Fatal("receipt leaked old request SID")
			}
		})
	}
}

func TestRegistrationTemplateSafeOnlyStripsPrivateSlots(t *testing.T) {
	for _, outcome := range []RegistrationOutcome{RegistrationClosed, RegistrationDenied, RegistrationPending, RegistrationReviewRequired} {
		t.Run(string(outcome), func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Outcome, view.Message = outcome, "Safe public outcome; contact the real service."
			view.Form.Username, view.Form.Nickname, view.Form.Email, view.Form.Referral = "PRIVATE_USERNAME", "PRIVATE_NICKNAME", "PRIVATE_EMAIL", "PRIVATE_REFERRAL"
			view.Form.AgreementText = []string{"PRIVATE_AGREEMENT"}
			view.SMS = registrationTemplateSMSFixture(view)
			view.SMS.Message, view.SMS.MaskedRecentNames = "PRIVATE_SMS", []string{"PRIVATE_RECENT"}
			view.Receipt = &RegistrationReceipt{Username: "PRIVATE_RECEIPT", UserID: "PRIVATE_ID", Email: "PRIVATE_MAIL", MailMessage: "PRIVATE_MAIL_STATUS"}
			view.Remark = "PRIVATE_REMARK"
			view.CustomLayout = &NativePageLayout{Template: "PRIVATE_CUSTOM_INVALID_TEMPLATE"}
			source := renderRegistrationTemplateFixture(t, view)
			doc := registrationTemplateDocument(t, source)
			if strings.Contains(source, "PRIVATE_") || view.SID != "" && strings.Contains(source, view.SID) {
				t.Fatal("safe-only outcome leaked private data or old SID")
			}
			for _, slot := range []string{"form", "sms", "receipt", "remark", "agreement", "captcha", "referral", "recent", "activation"} {
				if registrationTemplateSlotCount(doc, slot) != 0 {
					t.Errorf("safe-only rendered private slot %s", slot)
				}
			}
			if forms := registrationTemplateNodes(doc, func(node *html.Node) bool { return node.Type == html.ElementNode && node.Data == "form" }); len(forms) != 0 {
				t.Fatal("uncertain/denied registration offered a retry form")
			}
			if !strings.Contains(registrationTemplateText(registrationTemplateByAttr(t, doc, "data-registration-slot", "message")), view.Message) {
				t.Fatal("safe public message absent")
			}
			registrationTemplateByAttr(t, doc, "data-registration-slot", "return")
			registrationTemplateByAttr(t, doc, "class", "kl-native-footer")
		})
	}
}

func TestRegistrationTemplateSharedChromeCustomBodyAndCompactAsset(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "custom"}[custom], func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.SMS = "3", registrationTemplateSMSFixture(view)
			view.Remark = "Complete registration remark."
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-registration-custom="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
			}
			source := renderRegistrationTemplateFixture(t, view)
			doc := registrationTemplateDocument(t, source)
			for _, slot := range []string{"form", "captcha", "agreement", "sms", "recent", "remark", "return"} {
				registrationTemplateByAttr(t, doc, "data-registration-slot", slot)
			}
			registrationTemplateByAttr(t, doc, "data-native-slot", "body")
			registrationTemplateByAttr(t, doc, "class", "kl-native-search")
			registrationTemplateByAttr(t, doc, "class", "kl-native-header")
			registrationTemplateByAttr(t, doc, "class", "kl-native-footer")
			if strings.Contains(source, `data-registration-custom="1"`) != custom {
				t.Fatal("custom/default shell selection changed")
			}
			if !strings.Contains(source, RegistrationStylesheetPath+"?v="+RegistrationStylesheetVersion) {
				t.Fatal("registration stylesheet missing from common head")
			}
		})
	}
	asset, err := registrationAssets.ReadFile("assets/registration.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(asset)
	for _, marker := range []string{`.kl-native .kl-registration input[type="text"]`, `.kl-native .kl-registration input[type="password"]`, `.kl-native .kl-registration select`, `.kl-native .kl-registration input[type="submit"]`, "min-height: 32px;", "height: 32px;", ".kl-registration-captcha img,", "max-width: 100%; height: auto;", "overflow-wrap: anywhere;", "white-space: pre-wrap;"} {
		if !strings.Contains(css, marker) {
			t.Errorf("compact/natural-size asset contract missing %q", marker)
		}
	}
	if strings.Contains(css, "white-space: nowrap") || strings.Contains(css, "overflow-x: hidden") {
		t.Fatal("long registration content was hidden rather than wrapped")
	}
}
