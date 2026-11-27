package frontend

import (
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// WapGetPW NULL/NOTEXIST builds a separate result lz-form and another form.
// Keep one native form instead of reproducing that overlapping source bug;
// these structural tests are not a claim of complete pixel equivalence.
const recoveryReceiptCustomShell = "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native\">{{template \"native-header\" .Layout}}{{template \"native-page-body\" .Page}}{{template \"native-footer\" .Layout}}</body></html>"

func recoveryReceiptPosition(t *testing.T, root, wanted *html.Node) int {
	t.Helper()
	for i, node := range recoveryTemplateNodes(root, func(*html.Node) bool { return true }) {
		if node == wanted {
			return i
		}
	}
	t.Fatal("recovery receipt node missing")
	return -1
}

func TestPasswordRecoveryReceiptOriginalShowOKBindsOnlyValidatedResetFact(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
		view.Lang, view.Form = "0", nil
		view.Outcome = PasswordRecoveryMailAttempted
		if confirmed {
			view.Outcome = PasswordRecoveryResetConfirmed
		}
		view.Message = "* \u5df2\u6210\u529f\u91cd\u7f6e\u5bc6\u7801\uff0c\u5bc6\u7801\u5df2\u53d1\u9001\u81f3:actual@example.test\uff01\u8bf7\u67e5\u6536\u5e76\u6309\u90ae\u4ef6\u8bf4\u660e\u5b8c\u6210\u64cd\u4f5c\uff01\n\u90ae\u4ef6\u53d1\u9001\u72b6\u6001\uff1aActual status"
		view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "actual@example.test", Status: "Actual status", MailState: PasswordRecoveryMailFailed, ResetConfirmed: confirmed}
		doc := recoveryTemplateDocument(t, renderPasswordRecoveryTemplateFixture(t, view))
		receipt := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "receipt")
		if recoveryTemplateText(recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "message")) != view.Message ||
			recoveryTemplateSlotCount(doc, "reset-confirmed") != map[bool]int{false: 0, true: 1}[confirmed] {
			t.Fatal("original SHOWOK wording changed or inferred a reset without the validated receipt")
		}
		if confirmed && recoveryTemplateText(recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "reset-confirmed")) != "\u5df2\u6210\u529f\u91cd\u7f6e\u5bc6\u7801" {
			t.Fatal("original reset phrase was replaced or another reset summary appended")
		}
	}
}

func TestPasswordRecoveryOriginalReceiptTipBoldAndRealFields(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for _, custom := range []bool{false, true} {
			for _, tc := range []struct {
				outcome PasswordRecoveryOutcome
				mail    PasswordRecoveryMailState
			}{
				{PasswordRecoveryMailAttempted, PasswordRecoveryMailSent},
				{PasswordRecoveryMailAttempted, PasswordRecoveryMailFailed},
				{PasswordRecoveryMailAttempted, PasswordRecoveryMailUnknown},
				{PasswordRecoveryResetConfirmed, PasswordRecoveryMailSent},
				{PasswordRecoveryResetConfirmed, PasswordRecoveryMailFailed},
				{PasswordRecoveryResetConfirmed, PasswordRecoveryMailUnknown},
				{PasswordRecoveryResetConfirmed, PasswordRecoveryMailNotAttempted},
			} {
				name := string(variant) + "-" + string(tc.outcome) + "-" + string(tc.mail)
				if custom {
					name += "-custom"
				}
				t.Run(name, func(t *testing.T) {
					view := passwordRecoveryTemplateFixture(variant)
					view.Outcome, view.Form, view.Message = tc.outcome, nil, "Actual complete provider outcome"
					view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "actual@example.test", Status: "Actual complete mail status", MailState: tc.mail, ResetConfirmed: tc.outcome == PasswordRecoveryResetConfirmed}
					if custom {
						view.CustomLayout = &NativePageLayout{Template: recoveryReceiptCustomShell}
					}
					before := clonePasswordRecoveryView(view)
					body := renderPasswordRecoveryTemplateFixture(t, view)
					doc := recoveryTemplateDocument(t, body)
					receipt := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "receipt")
					if receipt.Data != "div" || !nodeClass(receipt, "tip") || recoveryTemplateAttr(receipt, "role") != "status" {
						t.Fatal("recovery result lost original tip container")
					}
					bold := recoveryTemplateByAttr(t, receipt, "id", "recovery-receipt-title")
					if bold.Data != "b" || bold.Parent != receipt {
						t.Fatal("receipt was not original bold paragraphs")
					}
					for _, forbidden := range recoveryTemplateNodes(receipt, func(n *html.Node) bool {
						return n.Type == html.ElementNode && (n.Data == "h2" || n.Data == "dl" || n.Data == "dt" || n.Data == "dd" || n.Data == "table")
					}) {
						t.Fatal("receipt retained redesigned heading/table/grid structure", forbidden.Data)
					}
					for slot, value := range map[string]string{"message": view.Message, "recipient": view.Receipt.RecipientEmail, "mail-status": view.Receipt.Status} {
						if recoveryTemplateSlotCount(doc, slot) != 1 || recoveryTemplateText(recoveryTemplateByAttr(t, receipt, "data-recovery-slot", slot)) != value {
							t.Fatal("complete real receipt field was changed, lost or duplicated", slot)
						}
					}
					message := recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "message")
					email := recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "recipient")
					status := recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "mail-status")
					if recoveryReceiptPosition(t, receipt, message) >= recoveryReceiptPosition(t, receipt, email) || recoveryReceiptPosition(t, receipt, email) >= recoveryReceiptPosition(t, receipt, status) {
						t.Fatal("original message/email/mail-status paragraph order changed")
					}
					state := recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "mail-state")
					label := passwordRecoveryLabelsFor(view.Lang)
					want, err := passwordRecoveryMailLabel(view.Receipt, view.Outcome, label)
					if err != nil || recoveryTemplateAttr(state, "data-recovery-mail-state") != string(tc.mail) || recoveryTemplateText(state) != want {
						t.Fatal("receipt inferred mail delivery rather than displaying validated state", err)
					}
					if recoveryTemplateSlotCount(doc, "reset-confirmed") != map[bool]int{false: 0, true: 1}[view.Receipt.ResetConfirmed] || recoveryTemplateSlotCount(doc, "form") != 0 {
						t.Fatal("result invented reset confirmation or a retry form")
					}
					if variant == PasswordRecoveryMain {
						if !nodeClass(receipt.Parent, "lz-box") || !nodeClass(receipt.Parent.Parent, "lz-form") {
							t.Fatal("MAIN result lost original lz-form/logo/lz-box hierarchy")
						}
						logo := recoveryTemplateByAttr(t, doc, "src", LoginLogoPath)
						if recoveryReceiptPosition(t, doc, logo) >= recoveryReceiptPosition(t, doc, receipt) {
							t.Fatal("MAIN result reordered original logo and tip")
						}
					} else if nodeClass(receipt.Parent, "lz-box") {
						t.Fatal("GENERAL acquired MAIN's independent form shell")
					}
					if !reflect.DeepEqual(before, view) {
						t.Fatal("receipt display mutated validated producer state")
					}
				})
			}
		}
	}
}

func TestPasswordRecoveryReceiptFormatterPreservesCompleteMessageAndRepeatedFragments(t *testing.T) {
	for _, tc := range []struct{ name, email, status, message string }{
		{"complete-original", "actual@example.test", "Actual status", "* Actual outcome to actual@example.test; instructions.\nMail status: Actual status"},
		{"repeated-email", "actual@example.test", "Actual status", "actual@example.test then actual@example.test; Actual status"},
		{"repeated-status", "actual@example.test", "Actual status", "Actual status before actual@example.test; Actual status"},
		{"overlap", "abc@example.test", "abc", "abc@example.test; abc"},
		{"escaped", "recipient<&>@example.test", "provider <script>safe</script> & details", "Result recipient<&>@example.test\nprovider <script>safe</script> & details"},
		{"missing-fields", "actual@example.test", "Actual status", "Complete independent provider message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			view.Outcome, view.Form, view.Message = PasswordRecoveryMailAttempted, nil, tc.message
			view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: tc.email, Status: tc.status, MailState: PasswordRecoveryMailFailed}
			display := passwordRecoveryFormatReceipt(view.Message, view.Receipt, passwordRecoveryLabelsFor(view.Lang)["MailFailed"], passwordRecoveryLabelsFor(view.Lang))
			var reconstructed strings.Builder
			for _, part := range display.Parts {
				reconstructed.WriteString(part.Text)
			}
			if reconstructed.String() != tc.message {
				t.Fatal("field formatter changed provider text, repetition or ordering")
			}
			body := renderPasswordRecoveryTemplateFixture(t, view)
			doc := recoveryTemplateDocument(t, body)
			receipt := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "receipt")
			message := recoveryTemplateByAttr(t, receipt, "data-recovery-slot", "message")
			if recoveryTemplateText(message) != tc.message {
				t.Fatal("complete message was rewritten or entity-decoded")
			}
			for slot, value := range map[string]string{"recipient": tc.email, "mail-status": tc.status} {
				if recoveryTemplateSlotCount(doc, slot) != 1 || recoveryTemplateText(recoveryTemplateByAttr(t, receipt, "data-recovery-slot", slot)) != value {
					t.Fatal("verified field binding was duplicated or changed", slot)
				}
				// Genuine repeats already in the supplied message stay as data.
				want := strings.Count(tc.message, value)
				if want == 0 {
					want = 1
				}
				if strings.Count(recoveryTemplateText(receipt), value) != want {
					t.Fatal("receipt appended another copy of a field already in the original message", slot)
				}
			}
			if strings.Contains(body, "<script>safe</script>") || strings.Contains(body, "recipient<&>") || recoveryTemplateSlotCount(doc, "reset-confirmed") != 0 {
				t.Fatal("receipt trusted HTML or inferred a reset")
			}
		})
	}
}

func TestPasswordRecoveryReceiptFormatterDoesNotInferFactsFromMessage(t *testing.T) {
	labels := passwordRecoveryLabelsFor("2")
	view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
	view.Outcome, view.Form = PasswordRecoveryMailAttempted, nil
	view.Message = labels["ResetConfirmed"] + "; " + labels["MailSent"] + "; actual@example.test; Actual status"
	view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "actual@example.test", Status: "Actual status", MailState: PasswordRecoveryMailFailed}
	doc := recoveryTemplateDocument(t, renderPasswordRecoveryTemplateFixture(t, view))
	state := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "mail-state")
	if recoveryTemplateAttr(state, "data-recovery-mail-state") != string(PasswordRecoveryMailFailed) || recoveryTemplateText(state) != labels["MailFailed"] || recoveryTemplateSlotCount(doc, "reset-confirmed") != 0 {
		t.Fatal("message wording overrode actual validated mail/reset facts")
	}
	if recoveryTemplateText(recoveryTemplateByAttr(t, doc, "data-recovery-slot", "message")) != view.Message {
		t.Fatal("display removed contradictory provider wording instead of preserving original data")
	}
}

func TestPasswordRecoveryOriginalErrorTipKeepsSingleFormAndBoldText(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		view := passwordRecoveryTemplateFixture(variant)
		view.Outcome, view.Message = PasswordRecoveryNotFound, "Actual <provider> failure"
		doc := recoveryTemplateDocument(t, renderPasswordRecoveryTemplateFixture(t, view))
		message := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "message")
		bolds := recoveryTemplateNodes(message, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "b" })
		if !nodeClass(message, "tip") || recoveryTemplateAttr(message, "role") != "alert" || len(bolds) != 1 || recoveryTemplateText(bolds[0]) != view.Message {
			t.Fatal("original error tip/bold text or alert state was lost")
		}
		forms := recoveryTemplateNodes(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "form" })
		if len(forms) != 1 || recoveryTemplateSlotCount(doc, "receipt") != 0 {
			t.Fatal("source overlapping lz-form bug introduced a duplicate form or fake result")
		}
	}
}

func TestPasswordRecoveryOriginalReceiptStyleHasNoGridResidual(t *testing.T) {
	value, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(value)
	for _, obsolete := range []string{".kl-recovery-receipt dl", ".kl-recovery-receipt dt", ".kl-recovery-receipt dd", ".kl-recovery h2", "display: grid", "grid-template-columns"} {
		if strings.Contains(css, obsolete) {
			t.Fatal("recovery receipt retained a redesign residual", obsolete)
		}
	}
	for _, original := range []string{".kl-recovery-page--main .kl-recovery-receipt { padding: 10px; text-align: center; color: green; }", ".tip[role=\"alert\"]", "color: red;", "white-space: pre-wrap;", "overflow-wrap: anywhere;", "height: 32px;"} {
		if !strings.Contains(css, original) {
			t.Fatal("original result/error styling or compact contract missing", original)
		}
	}
}
