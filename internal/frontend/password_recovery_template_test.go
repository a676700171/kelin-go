package frontend

import (
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// SOURCE_NOT_RUN: display assertions only; no account or mail service is used.
func recoveryTemplateDocument(t *testing.T, source string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func recoveryTemplateAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func recoveryTemplateNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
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

func recoveryTemplateByAttr(t *testing.T, root *html.Node, key, value string) *html.Node {
	t.Helper()
	nodes := recoveryTemplateNodes(root, func(node *html.Node) bool {
		return node.Type == html.ElementNode && recoveryTemplateAttr(node, key) == value
	})
	if len(nodes) != 1 {
		t.Fatalf("expected one %s=%q node, found %d", key, value, len(nodes))
	}
	return nodes[0]
}

func recoveryTemplateText(root *html.Node) string {
	var text strings.Builder
	for _, node := range recoveryTemplateNodes(root, func(node *html.Node) bool { return node.Type == html.TextNode }) {
		text.WriteString(node.Data)
	}
	return text.String()
}

func recoveryTemplateSlotCount(root *html.Node, slot string) int {
	return len(recoveryTemplateNodes(root, func(node *html.Node) bool {
		return node.Type == html.ElementNode && recoveryTemplateAttr(node, "data-recovery-slot") == slot
	}))
}

func TestPasswordRecoveryTemplateOriginalFormContract(t *testing.T) {
	for _, tc := range []struct {
		variant      PasswordRecoveryVariant
		identityType string
	}{{PasswordRecoveryMain, "0"}, {PasswordRecoveryGeneral, "0"}, {PasswordRecoveryGeneral, "1"}} {
		t.Run(string(tc.variant)+"-"+tc.identityType, func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(tc.variant)
			view.Form.IdentityType = tc.identityType
			doc := recoveryTemplateDocument(t, renderPasswordRecoveryTemplateFixture(t, view))
			main := recoveryTemplateByAttr(t, doc, "data-native-slot", "body")
			if recoveryTemplateAttr(main, "data-recovery-variant") != string(view.Variant) || recoveryTemplateAttr(main, "data-recovery-outcome") != string(view.Outcome) {
				t.Fatal("recovery QA markers changed supplied variant/outcome")
			}
			form := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "form")
			if recoveryTemplateAttr(form, "method") != "post" || recoveryTemplateAttr(form, "action") != view.Form.ActionURL || recoveryTemplateAttr(form, "accept-charset") != "utf-8" {
				t.Fatal("native POST action or charset changed")
			}
			var visible []string
			var hidden []NativeHiddenField
			for _, node := range recoveryTemplateNodes(form, func(node *html.Node) bool {
				return node.Type == html.ElementNode && (node.Data == "input" || node.Data == "select" || node.Data == "button" || node.Data == "textarea")
			}) {
				name := recoveryTemplateAttr(node, "name")
				if recoveryTemplateAttr(node, "type") == "hidden" {
					hidden = append(hidden, NativeHiddenField{Name: name, Value: recoveryTemplateAttr(node, "value")})
				} else {
					visible = append(visible, name)
				}
				for _, attr := range node.Attr {
					if attr.Key == "required" || attr.Key == "maxlength" || attr.Key == "pattern" {
						t.Fatalf("template invented browser validation %s", attr.Key)
					}
				}
			}
			want := []string{"toname", "toemail", ""}
			if tc.variant == PasswordRecoveryGeneral {
				want = []string{"totype", "toname", "toemail", "g"}
			}
			if !reflect.DeepEqual(visible, want) || !reflect.DeepEqual(hidden, view.Form.HiddenFields) {
				t.Fatalf("original visible/hidden fields changed: %v / %v", visible, hidden)
			}
			submits := recoveryTemplateNodes(form, func(node *html.Node) bool {
				return node.Type == html.ElementNode && recoveryTemplateAttr(node, "type") == "submit"
			})
			if len(submits) != 1 {
				t.Fatal("recovery submit control omitted or duplicated")
			}
			if tc.variant == PasswordRecoveryMain {
				if submits[0].Data != "button" || strings.TrimSpace(recoveryTemplateText(submits[0])) == "" {
					t.Fatal("MAIN requires a labeled keyboard-accessible submit button")
				}
				for _, attr := range submits[0].Attr {
					if attr.Key == "name" {
						t.Fatal("MAIN invented a named submit field absent from the reference")
					}
				}
				if fields := recoveryTemplateNodes(form, func(node *html.Node) bool { return recoveryTemplateAttr(node, "name") == "g" }); len(fields) != 0 {
					t.Fatal("MAIN submitted a g field absent from the reference")
				}
			} else if submits[0].Data != "input" || recoveryTemplateAttr(submits[0], "name") != "g" || strings.TrimSpace(recoveryTemplateAttr(submits[0], "value")) == "" {
				t.Fatal("GENERAL lost its named g submit control")
			}
			typeField := recoveryTemplateByAttr(t, form, "name", "totype")
			if tc.variant == PasswordRecoveryMain {
				if recoveryTemplateAttr(typeField, "type") != "hidden" || recoveryTemplateAttr(typeField, "value") != "0" {
					t.Fatal("MAIN stopped being ID-only")
				}
			} else {
				selected := recoveryTemplateNodes(typeField, func(node *html.Node) bool {
					for _, attr := range node.Attr {
						if node.Data == "option" && attr.Key == "selected" {
							return true
						}
					}
					return false
				})
				if len(selected) != 1 || recoveryTemplateAttr(selected[0], "value") != tc.identityType {
					t.Fatal("GENERAL identity selection was not retained")
				}
			}
			email := recoveryTemplateByAttr(t, form, "name", "toemail")
			if recoveryTemplateAttr(email, "type") != "text" || recoveryTemplateAttr(email, "inputmode") != "email" {
				t.Fatal("email control added unsupported validation or lost keyboard hint")
			}
		})
	}
}

func TestPasswordRecoveryTemplateMailAndResetRemainSeparate(t *testing.T) {
	for _, tc := range []struct {
		outcome PasswordRecoveryOutcome
		mail    PasswordRecoveryMailState
		reset   bool
	}{
		{PasswordRecoveryMailAttempted, PasswordRecoveryMailSent, false},
		{PasswordRecoveryMailAttempted, PasswordRecoveryMailFailed, false},
		{PasswordRecoveryMailAttempted, PasswordRecoveryMailUnknown, false},
		{PasswordRecoveryResetConfirmed, PasswordRecoveryMailFailed, true},
		{PasswordRecoveryResetConfirmed, PasswordRecoveryMailNotAttempted, true},
		{PasswordRecoveryExpired, "", false},
	} {
		t.Run(string(tc.outcome)+"-"+string(tc.mail), func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
			view.Outcome, view.Message, view.Form = tc.outcome, "Actual sanitized backend outcome.", nil
			if tc.outcome != PasswordRecoveryExpired {
				view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "actual@example.test", Status: "Actual mail result & independent details", MailState: tc.mail, ResetConfirmed: tc.reset}
			}
			source := renderPasswordRecoveryTemplateFixture(t, view)
			doc := recoveryTemplateDocument(t, source)
			for _, slot := range []string{"form", "sms", "find-id"} {
				if recoveryTemplateSlotCount(doc, slot) != 0 {
					t.Fatalf("nonretry outcome rendered %s", slot)
				}
			}
			if tc.outcome == PasswordRecoveryExpired {
				if recoveryTemplateSlotCount(doc, "receipt") != 0 {
					t.Fatal("expired link fabricated a receipt")
				}
			} else {
				if recoveryTemplateText(recoveryTemplateByAttr(t, doc, "data-recovery-slot", "recipient")) != view.Receipt.RecipientEmail || recoveryTemplateText(recoveryTemplateByAttr(t, doc, "data-recovery-slot", "mail-status")) != view.Receipt.Status {
					t.Fatal("real receipt recipient/status was omitted or changed")
				}
				mail := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "mail-state")
				if recoveryTemplateAttr(mail, "data-recovery-mail-state") != string(tc.mail) || strings.TrimSpace(recoveryTemplateText(mail)) == "" {
					t.Fatal("independent mail-state display missing")
				}
				if recoveryTemplateSlotCount(doc, "reset-confirmed") != map[bool]int{false: 0, true: 1}[tc.reset] {
					t.Fatal("mail attempt falsely implied reset or confirmed reset was hidden")
				}
			}
			if strings.Contains(strings.ToLower(source), "http-equiv=\"refresh\"") {
				t.Fatal("result fabricated an automatic redirect")
			}
			recoveryTemplateByAttr(t, doc, "data-recovery-slot", "return")
		})
	}
}

func TestPasswordRecoveryTemplateEscapesCompleteDisplay(t *testing.T) {
	view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
	view.Form.Identity, view.Form.Email = `id"><script>identity</script>`, `email<&>@example.test`
	view.Message = `outcome <img src=x onerror=alert(1)>`
	view.Registration.Label = `registration <b>label</b>`
	view.ReturnLinks[0].Label = `return <script>label</script>`
	source := renderPasswordRecoveryTemplateFixture(t, view)
	doc := recoveryTemplateDocument(t, source)
	if recoveryTemplateAttr(recoveryTemplateByAttr(t, doc, "name", "toname"), "value") != view.Form.Identity || recoveryTemplateAttr(recoveryTemplateByAttr(t, doc, "name", "toemail"), "value") != view.Form.Email {
		t.Fatal("escaped identity/email values were truncated")
	}
	for _, value := range []string{view.Message, view.Registration.Label, view.ReturnLinks[0].Label} {
		if !strings.Contains(recoveryTemplateText(doc), value) {
			t.Errorf("complete text missing: %q", value)
		}
	}
	if strings.Contains(source, "<script>") || strings.Contains(source, "<img src=x") || strings.Contains(source, "<b>label</b>") {
		t.Fatal("display text became executable markup")
	}
	view.Form, view.Outcome, view.Message = nil, PasswordRecoveryMailAttempted, "Actual mail attempt."
	view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: `recipient<&>@example.test`, Status: `provider <script>status</script>\ncomplete`, MailState: PasswordRecoveryMailFailed}
	source = renderPasswordRecoveryTemplateFixture(t, view)
	doc = recoveryTemplateDocument(t, source)
	if recoveryTemplateText(recoveryTemplateByAttr(t, doc, "data-recovery-slot", "mail-status")) != view.Receipt.Status || strings.Contains(source, "<script>") {
		t.Fatal("receipt status was truncated or executed")
	}
}

func TestPasswordRecoveryTemplateSafeOutcomesStripPrivateView(t *testing.T) {
	for _, outcome := range []PasswordRecoveryOutcome{PasswordRecoveryDenied, PasswordRecoveryPending, PasswordRecoveryReviewRequired} {
		t.Run(string(outcome), func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			view.Outcome, view.Message = outcome, "Safe outcome without a retry."
			view.Form.Identity, view.Form.Email = "PRIVATE_IDENTITY", "PRIVATE_EMAIL"
			view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "PRIVATE_RECIPIENT", Status: "PRIVATE_MAIL_STATUS", MailState: PasswordRecoveryMailSent, ResetConfirmed: true}
			view.FindID.Label = "PRIVATE_FIND_ID"
			view.Registration = &BookListLink{Key: "private", Label: "PRIVATE_REGISTRATION", PendingReason: "PRIVATE_PENDING"}
			view.CustomLayout = &NativePageLayout{Template: "PRIVATE_INVALID_CUSTOM"}
			source := renderPasswordRecoveryTemplateFixture(t, view)
			doc := recoveryTemplateDocument(t, source)
			if strings.Contains(source, "PRIVATE_") {
				t.Fatal("safe outcome leaked private view data")
			}
			for _, slot := range []string{"form", "receipt", "sms", "find-id", "recipient", "mail-state", "mail-status", "reset-confirmed"} {
				if recoveryTemplateSlotCount(doc, slot) != 0 {
					t.Errorf("safe outcome rendered private slot %s", slot)
				}
			}
			recoveryTemplateByAttr(t, doc, "data-recovery-slot", "message")
			recoveryTemplateByAttr(t, doc, "data-recovery-slot", "return")
			recoveryTemplateByAttr(t, doc, "class", "kl-native-footer")
		})
	}
}

func TestPasswordRecoveryTemplateCustomChromeAndCompactAsset(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for _, custom := range []bool{false, true} {
			t.Run(string(variant)+map[bool]string{false: "-default", true: "-custom"}[custom], func(t *testing.T) {
				view := passwordRecoveryTemplateFixture(variant)
				if custom {
					view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-recovery-custom="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
				}
				source := renderPasswordRecoveryTemplateFixture(t, view)
				doc := recoveryTemplateDocument(t, source)
				for _, slot := range []string{"form", "return"} {
					recoveryTemplateByAttr(t, doc, "data-recovery-slot", slot)
				}
				if variant == PasswordRecoveryMain {
					recoveryTemplateByAttr(t, doc, "data-recovery-slot", "find-id")
					if recoveryTemplateSlotCount(doc, "sms") != 0 {
						t.Fatal("MAIN invented the general SMS branch")
					}
				} else {
					sms := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "sms")
					if strings.TrimSpace(recoveryTemplateText(sms)) == "" {
						t.Fatal("GENERAL SMS explanation omitted")
					}
					recoveryTemplateByAttr(t, sms, "data-recovery-link", view.Registration.Key)
				}
				recoveryTemplateByAttr(t, doc, "data-native-slot", "body")
				if variant == PasswordRecoveryGeneral || custom {
					for _, class := range []string{"kl-native-header", "kl-native-search", "kl-native-footer"} {
						recoveryTemplateByAttr(t, doc, "class", class)
					}
				} else if strings.Contains(source, `data-native-slot="header"`) || strings.Contains(source, `data-native-slot="footer"`) {
					t.Fatal("default MAIN must keep the reference independent document")
				}
				if strings.Contains(source, `data-recovery-custom="1"`) != custom || !strings.Contains(source, PasswordRecoveryStylesheetPath) {
					t.Fatal("complete custom shell or stylesheet missing")
				}
				if nodes := recoveryTemplateNodes(doc, func(node *html.Node) bool {
					return node.Type == html.ElementNode && node.Data == "input" && (recoveryTemplateAttr(node, "type") == "password" || recoveryTemplateAttr(node, "name") == "codecheck" || recoveryTemplateAttr(node, "name") == "token")
				}); len(nodes) != 0 {
					t.Fatal("recovery invented captcha, password or reset-token controls")
				}
			})
		}
	}
	asset, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(asset)
	for _, marker := range []string{`.kl-native .kl-recovery input[type="text"]`, `.kl-native .kl-recovery select`, `.kl-native .kl-recovery input[type="submit"]`, `.kl-native .kl-recovery button[type="submit"]`, "min-height: 32px;", "height: 32px;", "max-width: 100%;", "overflow-wrap: anywhere;", "white-space: pre-wrap;"} {
		if !strings.Contains(css, marker) {
			t.Errorf("compact/wrapping CSS contract missing: %q", marker)
		}
	}
	if strings.Contains(css, "white-space: nowrap") || strings.Contains(css, "overflow-x: hidden") {
		t.Fatal("content was hidden instead of wrapped")
	}
}
