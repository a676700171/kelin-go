package frontend

import (
	"bytes"
	"html/template"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// SOURCE_NOT_RUN: pure display fixtures do not reset an account or send mail.
func passwordRecoveryTemplateFixture(variant PasswordRecoveryVariant) PasswordRecoveryView {
	view := PasswordRecoveryView{
		PageContext: PageContext{SiteID: "1000", ClassID: "9", SiteName: "QA native site", Lang: "2"},
		Variant:     variant, Outcome: PasswordRecoveryForm,
		Form: &PasswordRecoveryManualForm{
			ActionURL: PasswordRecoveryPath, IdentityType: "0", Identity: "QA <account>", Email: "qa@example.test",
			HiddenFields: []NativeHiddenField{{"action", "gomod"}, {"classid", "9"}, {"siteid", "1000"}, {"sid", ""}, {"csrf", "QA independent CSRF"}},
		},
		FindID:       &BookListLink{Key: "find-id", Label: "QA find member ID", URL: "/id.html?siteid=1000&classid=9"},
		Registration: &BookListLink{Key: "sms", Label: "QA SMS registration", PendingReason: "QA native SMS capability pending"},
		ReturnLinks: []BookListLink{{Key: "login", Label: "QA return login", URL: "/waplogin.html?siteid=1000&classid=9"},
			{Key: "home", Label: "QA return home", URL: "/wapindex.html?siteid=1000&classid=9"}},
	}
	if variant == PasswordRecoveryMain {
		view.Form.HiddenFields = append(view.Form.HiddenFields, NativeHiddenField{"totype", "0"})
	} else {
		view.Form.ActionURL = PasswordRecoveryGeneralPath
	}
	return view
}

func renderPasswordRecoveryTemplateFixture(t *testing.T, view PasswordRecoveryView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderPasswordRecovery(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func passwordRecoveryAssertAtomic(t *testing.T, view PasswordRecoveryView) {
	t.Helper()
	var body bytes.Buffer
	if err := RenderPasswordRecovery(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("invalid recovery view emitted a partial page")
	}
}

func TestPasswordRecoveryRendererStatesAndVariantsAreExplicit(t *testing.T) {
	states := []PasswordRecoveryOutcome{PasswordRecoveryForm, PasswordRecoveryRequired, PasswordRecoveryNotFound,
		PasswordRecoveryMailAttempted, PasswordRecoveryExpired, PasswordRecoveryResetConfirmed,
		PasswordRecoveryPending, PasswordRecoveryDenied, PasswordRecoveryReviewRequired}
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for _, outcome := range states {
			t.Run(string(variant)+"-"+string(outcome), func(t *testing.T) {
				view := passwordRecoveryTemplateFixture(variant)
				view.Outcome, view.Message = outcome, "QA actual backend outcome"
				interactive := outcome == PasswordRecoveryForm || outcome == PasswordRecoveryRequired || outcome == PasswordRecoveryNotFound
				if !interactive {
					view.Form = nil
				}
				hasReceipt := outcome == PasswordRecoveryMailAttempted || outcome == PasswordRecoveryResetConfirmed
				if hasReceipt {
					view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "qa@example.test", Status: "QA independent mail outcome", MailState: PasswordRecoveryMailFailed, ResetConfirmed: outcome == PasswordRecoveryResetConfirmed}
				}
				output := renderPasswordRecoveryTemplateFixture(t, view)
				if strings.Contains(output, `data-recovery-slot="form"`) != interactive || strings.Contains(output, `data-recovery-slot="receipt"`) != hasReceipt ||
					strings.Contains(output, `data-recovery-slot="find-id"`) != (interactive && variant == PasswordRecoveryMain) ||
					strings.Contains(output, `data-recovery-slot="sms"`) != (interactive && variant == PasswordRecoveryGeneral) ||
					strings.Contains(output, `data-recovery-slot="reset-confirmed"`) != (outcome == PasswordRecoveryResetConfirmed) {
					t.Fatal("recovery form, capability, mail or reset state was invented")
				}
				for _, forbidden := range []string{`name="Password"`, `name="password"`, `name="codecheck"`, `name="checkcode"`, `name="token"`, ".aspx", "mailDelivered"} {
					if strings.Contains(output, forbidden) {
						t.Fatal("recovery invented a password, captcha or reset-token display", forbidden)
					}
				}
			})
		}
	}
}

func TestPasswordRecoveryRendererHiddenBindingsAreStrictAndAtomic(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for name, mutate := range map[string]func(*PasswordRecoveryView){
			"unknown variant":   func(v *PasswordRecoveryView) { v.Variant = "OTHER" },
			"unknown outcome":   func(v *PasswordRecoveryView) { v.Outcome = "GUESS" },
			"wrong action URL":  func(v *PasswordRecoveryView) { v.Form.ActionURL = "/wapindex.html" },
			"wrong lookup type": func(v *PasswordRecoveryView) { v.Form.IdentityType = "2" },
			"wrong action":      func(v *PasswordRecoveryView) { v.Form.HiddenFields[0].Value = "reset" },
			"wrong class":       func(v *PasswordRecoveryView) { v.Form.HiddenFields[1].Value = "0" },
			"wrong site":        func(v *PasswordRecoveryView) { v.Form.HiddenFields[2].Value = "2000" },
			"wrong SID":         func(v *PasswordRecoveryView) { v.Form.HiddenFields[3].Value = "PRIVATE" },
			"blank CSRF":        func(v *PasswordRecoveryView) { v.Form.HiddenFields[4].Value = " \t" },
			"missing CSRF": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields[:4], v.Form.HiddenFields[5:]...)
			},
			"missing page field": func(v *PasswordRecoveryView) { v.Form.HiddenFields = v.Form.HiddenFields[1:] },
			"duplicate field": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"csrf", "OTHER"})
			},
			"capitalized field": func(v *PasswordRecoveryView) { v.Form.HiddenFields[4].Name = "CSRF" },
			"password hidden": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"password", "PRIVATE"})
			},
			"reset secret hidden": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"checkcode", "PRIVATE"})
			},
			"captcha hidden": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"codechecks", "PRIVATE"})
			},
			"control text": func(v *PasswordRecoveryView) { v.Form.Identity = "bad\x00text" },
			"invalid UTF8": func(v *PasswordRecoveryView) { v.SiteName = "bad\xfftext" },
			"wrong hidden lookup type": func(v *PasswordRecoveryView) {
				v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"totype", "1"})
			},
		} {
			t.Run(string(variant)+"-"+name, func(t *testing.T) {
				view := passwordRecoveryTemplateFixture(variant)
				mutate(&view)
				passwordRecoveryAssertAtomic(t, view)
			})
		}
	}
	view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
	view.Form.IdentityType = "1"
	passwordRecoveryAssertAtomic(t, view)
	view = passwordRecoveryTemplateFixture(PasswordRecoveryMain)
	view.Form.HiddenFields = view.Form.HiddenFields[:5]
	passwordRecoveryAssertAtomic(t, view)
	view = passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
	view.Form.IdentityType = "1"
	if output := renderPasswordRecoveryTemplateFixture(t, view); !strings.Contains(output, `value="1" selected`) {
		t.Fatal("general username lookup was coerced to member ID")
	}
}

func TestPasswordRecoveryRendererNativeCapabilitiesAndReturnsAreBound(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for _, target := range []string{"/wapindex.html?siteid=1000", "/id.aspx?siteid=1000", "/id.html?siteid=2000", "/id.html?siteid=1000&sid=PRIVATE", "/id.html?siteid=1000&checkcode=PRIVATE", "/id.html?siteid=1000&siteid=1000", "https://outside.test/id.html?siteid=1000"} {
			view := passwordRecoveryTemplateFixture(variant)
			link := view.FindID
			if variant == PasswordRecoveryGeneral {
				link = view.Registration
			}
			link.URL, link.PendingReason = target, ""
			passwordRecoveryAssertAtomic(t, view)
		}
		view := passwordRecoveryTemplateFixture(variant)
		if variant == PasswordRecoveryMain {
			view.FindID = nil
		} else {
			view.Registration = nil
		}
		passwordRecoveryAssertAtomic(t, view)
		view = passwordRecoveryTemplateFixture(variant)
		if variant == PasswordRecoveryMain {
			view.FindID.URL, view.FindID.PendingReason = "", "QA ID lookup pending"
		} else {
			view.Registration.URL, view.Registration.PendingReason = "/wapreg.html?siteid=1000&classid=9", ""
		}
		renderPasswordRecoveryTemplateFixture(t, view)
	}
	for _, target := range []string{"/wapgetpw.html?siteid=1000", "/wapgetp.html?siteid=1000", "/id.html?siteid=1000", "/wapreg.html?siteid=1000"} {
		view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
		view.Outcome, view.Message = PasswordRecoveryReviewRequired, "QA review committed state; do not retry"
		view.ReturnLinks = []BookListLink{{Key: "retry", Label: "misleading retry", URL: target}}
		passwordRecoveryAssertAtomic(t, view)
	}
	for name, mutate := range map[string]func(*PasswordRecoveryView){
		"no return": func(v *PasswordRecoveryView) { v.ReturnLinks = nil },
		"pending returns only": func(v *PasswordRecoveryView) {
			v.ReturnLinks = []BookListLink{{Key: "home", Label: "QA home", PendingReason: "QA unavailable"}}
		},
		"duplicate keys": func(v *PasswordRecoveryView) { v.ReturnLinks[1].Key = v.ReturnLinks[0].Key },
		"private return": func(v *PasswordRecoveryView) { v.ReturnLinks[0].URL += "&SID=PRIVATE" },
	} {
		t.Run(name, func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			mutate(&view)
			passwordRecoveryAssertAtomic(t, view)
		})
	}
}

func TestPasswordRecoveryRendererReceiptMailIsIndependentOfReset(t *testing.T) {
	for _, outcome := range []PasswordRecoveryOutcome{PasswordRecoveryMailAttempted, PasswordRecoveryResetConfirmed} {
		for _, state := range []PasswordRecoveryMailState{PasswordRecoveryMailSent, PasswordRecoveryMailFailed, PasswordRecoveryMailUnknown, PasswordRecoveryMailNotAttempted} {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			view.Outcome, view.Message, view.Form = outcome, "QA actual recovery result", nil
			view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "qa@example.test", Status: "QA independent provider state", MailState: state, ResetConfirmed: outcome == PasswordRecoveryResetConfirmed}
			if outcome == PasswordRecoveryMailAttempted && state == PasswordRecoveryMailNotAttempted {
				passwordRecoveryAssertAtomic(t, view)
				continue
			}
			output := renderPasswordRecoveryTemplateFixture(t, view)
			if !strings.Contains(output, `data-recovery-mail-state="`+string(state)+`"`) ||
				strings.Contains(output, "Password reset confirmed") != (outcome == PasswordRecoveryResetConfirmed) ||
				strings.Contains(output, `data-recovery-slot="form"`) || strings.Contains(output, "QA find member ID") || strings.Contains(output, "QA SMS registration") || strings.Contains(strings.ToLower(output), "delivered") {
				t.Fatal("mail attempt, password reset and retry capabilities were conflated")
			}
		}
	}
	for name, mutate := range map[string]func(*PasswordRecoveryView){
		"missing receipt":     func(v *PasswordRecoveryView) { v.Receipt = nil },
		"unknown mail":        func(v *PasswordRecoveryView) { v.Receipt.MailState = "DELIVERED" },
		"reset not confirmed": func(v *PasswordRecoveryView) { v.Receipt.ResetConfirmed = false },
		"missing status":      func(v *PasswordRecoveryView) { v.Receipt.Status = " " },
		"missing recipient":   func(v *PasswordRecoveryView) { v.Receipt.RecipientEmail = "" },
		"retry form":          func(v *PasswordRecoveryView) { v.Form = passwordRecoveryTemplateFixture(PasswordRecoveryMain).Form },
	} {
		t.Run(name, func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			view.Outcome, view.Message, view.Form = PasswordRecoveryResetConfirmed, "QA actual reset", nil
			view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "qa@example.test", Status: "QA mail failed after confirmed reset", MailState: PasswordRecoveryMailFailed, ResetConfirmed: true}
			mutate(&view)
			passwordRecoveryAssertAtomic(t, view)
		})
	}
	view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
	view.Outcome, view.Message, view.Form = PasswordRecoveryExpired, "QA expired real link", nil
	view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "qa@example.test", Status: "invalid receipt", MailState: PasswordRecoveryMailSent}
	passwordRecoveryAssertAtomic(t, view)
}

func TestPasswordRecoveryRendererSafeOutcomesStripPrivateDataAndRetry(t *testing.T) {
	for _, outcome := range []PasswordRecoveryOutcome{PasswordRecoveryPending, PasswordRecoveryDenied, PasswordRecoveryReviewRequired} {
		for _, member := range []bool{false, true} {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
			view.Outcome, view.Message, view.SID = outcome, "QA safe actual outcome", "PRIVATE-SID"
			view.Form.Identity, view.Form.ActionURL = "PRIVATE-ACCOUNT", "PRIVATE-ACTION"
			view.FindID.URL, view.Registration.URL = "PRIVATE-FIND", "PRIVATE-REGISTRATION"
			view.Receipt = &PasswordRecoveryReceipt{RecipientEmail: "PRIVATE-MAIL", Status: "PRIVATE-STATUS", MailState: "PRIVATE-STATE"}
			view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID TEMPLATE"}
			if member {
				view.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&sid=PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=PRIVATE-SID", RegistrationURL: "/wapreg.html?siteid=1000"}
			}
			output := renderPasswordRecoveryTemplateFixture(t, view)
			for _, forbidden := range []string{"PRIVATE", "<form", `data-recovery-slot="receipt"`, `data-recovery-slot="sms"`, `data-recovery-slot="find-id"`} {
				if strings.Contains(output, forbidden) {
					t.Fatal("safe outcome leaked private or retry data", outcome, forbidden)
				}
			}
			if outcome == PasswordRecoveryReviewRequired && strings.Contains(output, `href="/wapreg.html`) {
				t.Fatal("review-required header exposed a misleading registration retry")
			}
			if !strings.Contains(output, "QA return home") || !strings.Contains(output, view.Message) || strings.Contains(output, `/myfile.html?`) != member ||
				view.Form.Identity != "PRIVATE-ACCOUNT" || view.CustomLayout.Template != "PRIVATE INVALID TEMPLATE" {
				t.Fatal("safe outcome lost real explanation/navigation or mutated source")
			}
		}
	}
}

func TestPasswordRecoveryRendererPublicChromePreservesOnlyHiddenBoundSID(t *testing.T) {
	view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
	view.SID, view.Form.HiddenFields[3].Value = "QA-PRIVATE-SID", "QA-PRIVATE-SID"
	view.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000", MyFileURL: "/myfile.html?siteid=1000&SID=QA-PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=QA-PRIVATE-SID", RegistrationURL: "/wapreg.html?siteid=1000"}
	output := renderPasswordRecoveryTemplateFixture(t, view)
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
					t.Fatal("recovery public chrome exposed private SID")
				}
			}
		}
		if name == "sid" && value == view.SID {
			hidden++
		}
	}
	if hidden != 1 || view.Form.HiddenFields[3].Value != view.SID || !strings.Contains(view.Navigation.MyFileURL, "SID=QA-PRIVATE-SID") {
		t.Fatal("recovery changed the source Session/form context")
	}
}

func TestPasswordRecoveryRendererCloneDoesNotAliasProviderState(t *testing.T) {
	view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
	view.Stylesheets = []string{"/Template/site.css"}
	view.Navigation = &NativeAccountNavigation{RegistrationPendingReason: "QA original pending"}
	view.Receipt = &PasswordRecoveryReceipt{Status: "QA original status"}
	view.CustomLayout = &NativePageLayout{Template: "QA original layout"}
	copy := clonePasswordRecoveryView(view)
	copy.Form.HiddenFields[0].Value = "changed"
	copy.Form.Identity = "changed"
	copy.Stylesheets[0] = "changed"
	copy.Navigation.RegistrationPendingReason = "changed"
	copy.Receipt.Status = "changed"
	copy.FindID.Label = "changed"
	copy.Registration.Label = "changed"
	copy.ReturnLinks[0].Label = "changed"
	copy.CustomLayout.Template = "changed"
	if view.Form.HiddenFields[0].Value != "gomod" || view.Form.Identity != "QA <account>" || view.Stylesheets[0] != "/Template/site.css" || view.Navigation.RegistrationPendingReason != "QA original pending" ||
		view.Receipt.Status != "QA original status" || view.FindID.Label != "QA find member ID" || view.Registration.Label != "QA SMS registration" || view.ReturnLinks[0].Label != "QA return login" || view.CustomLayout.Template != "QA original layout" {
		t.Fatal("recovery clone aliases provider state")
	}
}

func TestPasswordRecoveryRendererEscapesAndKeepsDefaultCustomAtomic(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		view := passwordRecoveryTemplateFixture(variant)
		view.Form.Identity, view.Form.Email = `<script>identity & "text"</script>`, `email<&>"text"`
		view.Message = `<script>message</script>`
		for _, custom := range []bool{false, true} {
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-recovery-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
			}
			output := renderPasswordRecoveryTemplateFixture(t, view)
			markers := []string{`data-native-slot="body"`, PasswordRecoveryStylesheetPath, template.HTMLEscapeString(view.Message), template.HTMLEscapeString(view.Form.Identity)}
			if variant == PasswordRecoveryGeneral || custom {
				markers = append(markers, `data-native-slot="header"`, `data-native-slot="footer"`, `class="kl-native-search"`, "QA return home")
			}
			for _, marker := range markers {
				if !strings.Contains(output, marker) {
					t.Fatal("complete recovery layout lost source content", marker)
				}
			}
			if variant == PasswordRecoveryMain && !custom && (strings.Contains(output, `data-native-slot="header"`) || strings.Contains(output, `data-native-slot="footer"`) || strings.Contains(output, "QA return home")) {
				t.Fatal("default MAIN recovery gained a public shell or extra home navigation")
			}
			if strings.Contains(output, view.Message) || strings.Contains(output, `name="codecheck"`) || strings.Contains(output, `type="password"`) {
				t.Fatal("recovery interpreted data or invented secret controls")
			}
		}
		view.CustomLayout.Template = `<html><body>{{template "native-page-body" .Page}}</body></html>`
		passwordRecoveryAssertAtomic(t, view)
		view.CustomLayout.Template = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}<p>{{.Page.Form.SecretResetToken}}</p></body></html>`
		passwordRecoveryAssertAtomic(t, view)
	}
}

func TestPasswordRecoveryRendererLabelsPreserveSourceSubmitAndSMSMeaning(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		labels := passwordRecoveryLabelsFor(lang)
		for _, name := range []string{"Title", "IdentityType", "UserID", "Username", "Identity", "Email", "Submit", "MainSubmit", "SMSExplanation", "RegistrationUnavailable", "Receipt", "MailState", "MailStatus", "ResetConfirmed", "Return"} {
			if strings.TrimSpace(labels[name]) == "" {
				t.Fatal("recovery label is missing", lang, name)
			}
		}
		if labels["MainSubmit"] == labels["Submit"] {
			t.Fatal("main recover-password action was replaced with general Next")
		}
	}
	english := passwordRecoveryLabelsFor("2")["SMSExplanation"]
	if !strings.Contains(english, "resending its original SMS instruction") || !strings.Contains(english, "reset the password") || strings.Contains(english, "sms:") {
		t.Fatal("source SMS reset explanation was lost or a channel was invented")
	}
}

func TestPasswordRecoveryRendererNilNavigationDoesNotInventRegistration(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "custom"}[custom], func(t *testing.T) {
			view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-recovery-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
			}
			output := renderPasswordRecoveryTemplateFixture(t, view)
			reason := passwordRecoveryLabelsFor(view.Lang)["RegistrationUnavailable"]
			if strings.Contains(output, `<a data-account-link="register"`) || !strings.Contains(output, `<span data-account-link="register"`) || !strings.Contains(output, `title="`+template.HTMLEscapeString(reason)+`"`) {
				t.Fatal("nil navigation invented an active registration capability or omitted its explanation")
			}
			if view.Navigation != nil || !strings.Contains(output, `data-recovery-slot="form"`) || !strings.Contains(output, `class="kl-native-search"`) || !strings.Contains(output, `data-native-slot="footer"`) {
				t.Fatal("nil-navigation fallback rejected a valid page, lost chrome or mutated the producer")
			}
			view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest,
				LoginURL: "/waplogin.html?classid=9&siteid=1000", RegistrationURL: "/wapreg.html?classid=9&siteid=1000"}
			output = renderPasswordRecoveryTemplateFixture(t, view)
			if !strings.Contains(output, `<a data-account-link="register" href="`+template.HTMLEscapeString(view.Navigation.RegistrationURL)+`"`) || strings.Contains(output, reason) {
				t.Fatal("fallback disabled a registration capability explicitly supplied by the real producer")
			}
		})
	}
}
