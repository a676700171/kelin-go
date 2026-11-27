package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Display fixtures only: no account, captcha, SMS or mail service is called.
func registrationTemplateFixture() RegistrationView {
	return RegistrationView{
		PageContext: PageContext{SiteID: "1000", ClassID: "9", SiteName: "QA native site", Lang: "2"},
		Outcome:     RegistrationForm, Mode: "0", Remark: "QA real site remark",
		Form: &RegistrationManualForm{
			ActionURL: RegistrationPath, Username: "QA <username>", Nickname: "QA <nickname>",
			Email: "qa@example.test", Sex: "1", Referral: "QA referrer", CaptchaText: "QA challenge display",
			HiddenFields: []NativeHiddenField{{"action", "goadd"}, {"classid", "9"}, {"siteid", "1000"},
				{"codechecks", "qa-server-challenge"}, {"tomobile", "13"}, {"sid", ""}, {"csrf", "qa-server-csrf"}},
			Agreement:     BookListLink{Key: "agreement", Label: "QA site agreement", URL: RegistrationPath + "?siteid=1000&classid=9&lice=view"},
			AgreementText: []string{"QA first agreement paragraph", "QA second agreement paragraph"},
		},
		ReturnLinks: []BookListLink{{Key: "home", Label: "QA return home", URL: "/wapindex.html?siteid=1000&classid=9"}},
	}
}

func registrationSMSFixture() *RegistrationSMSDisplay {
	return &RegistrationSMSDisplay{
		Message:           "QA provider SMS instructions",
		Channels:          []RegistrationSMSChannel{{Label: "QA provider channel", Number: "10001", Message: "QA & # + instruction"}},
		Refresh:           BookListLink{Key: "refresh", Label: "QA refresh", URL: RegistrationPath + "?siteid=1000&classid=9"},
		Errors:            BookListLink{Key: "errors", Label: "QA errors", PendingReason: "Native provider diagnostics pending"},
		MaskedRecentNames: []string{"QA-mask*****"}, Notes: []string{"QA source SMS note"},
	}
}

func TestRegistrationRendererOriginalRecentAccountsNeedRealProducerDisplay(t *testing.T) {
	for name, mutate := range map[string]func(*RegistrationSMSDisplay){
		"duplicated old and typed list": func(s *RegistrationSMSDisplay) { s.MaskedRecentNames = []string{"old****"} },
		"missing mask":                  func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].MaskedName = " " },
		"missing time":                  func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].RegisteredAtDisplay = "" },
		"noncanonical time":             func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].RegisteredAtDisplay = "1-2 3:04" },
		"invalid date":                  func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].RegisteredAtDisplay = "02-30 03:04" },
		"invalid clock":                 func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].RegisteredAtDisplay = "11-15 24:00" },
		"raw time":                      func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].RegisteredAtDisplay = "2026-11-15T08:09:00Z" },
		"control name":                  func(s *RegistrationSMSDisplay) { s.RecentAccounts[0].MaskedName = "mask\x00" },
		"ninth typed row":               func(s *RegistrationSMSDisplay) { s.RecentAccounts = make([]RegistrationRecentAccount, 9) },
		"ninth old row":                 func(s *RegistrationSMSDisplay) { s.RecentAccounts = nil; s.MaskedRecentNames = make([]string, 9) },
	} {
		t.Run(name, func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Mode, view.Form, view.SMS = "1", nil, registrationSMSFixture()
			view.SMS.MaskedRecentNames = nil
			view.SMS.RecentAccounts = []RegistrationRecentAccount{{MaskedName: "actual*****", RegisteredAtDisplay: "11-15 08:09"}}
			mutate(view.SMS)
			var output bytes.Buffer
			if err := RenderRegistration(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("unproven recent-account state emitted a partial registration page")
			}
		})
	}
	for _, supplied := range []bool{false, true} {
		view := registrationTemplateFixture()
		view.Mode, view.Form, view.SMS = "1", nil, registrationSMSFixture()
		if supplied {
			view.SMS.MaskedRecentNames = nil
			view.SMS.RecentAccounts = make([]RegistrationRecentAccount, 8)
			for i := range view.SMS.RecentAccounts {
				view.SMS.RecentAccounts[i] = RegistrationRecentAccount{MaskedName: "actual*****", RegisteredAtDisplay: "11-15 08:09"}
			}
		}
		doc := registrationTemplateDocument(t, renderRegistrationTemplateFixture(t, view))
		timeNodes := registrationTemplateNodes(doc, func(n *html.Node) bool {
			actual, _ := registrationTemplateAttr(n, "data-registration-recent")
			return actual == "time"
		})
		if len(timeNodes) != map[bool]int{false: 0, true: 8}[supplied] {
			t.Fatal("names-only list invented missing RegTime, or supplied eight rows disappeared")
		}
	}
	view := registrationTemplateFixture()
	view.SMS = registrationSMSFixture()
	view.SMS.MaskedRecentNames = nil
	view.SMS.RecentAccounts = []RegistrationRecentAccount{{MaskedName: "actual*****", RegisteredAtDisplay: "11-15 08:09"}}
	cloned := cloneRegistrationView(view)
	cloned.SMS.RecentAccounts[0] = RegistrationRecentAccount{MaskedName: "changed*****", RegisteredAtDisplay: "11-16 09:10"}
	if view.SMS.RecentAccounts[0].MaskedName != "actual*****" || view.SMS.RecentAccounts[0].RegisteredAtDisplay != "11-15 08:09" {
		t.Fatal("registration clone aliases producer-owned recent RegTime records")
	}
}

func renderRegistrationTemplateFixture(t *testing.T, view RegistrationView) string {
	t.Helper()
	var output bytes.Buffer
	if err := RenderRegistration(&output, view); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func TestRegistrationRendererModesAndSMSOverrideAreExplicit(t *testing.T) {
	for _, mode := range []string{"0", "1", "2", "3", "4", "5"} {
		for _, override := range []bool{false, true} {
			t.Run(mode+map[bool]string{false: "-default", true: "-override"}[override], func(t *testing.T) {
				view := registrationTemplateFixture()
				view.Mode, view.SMSOverride = mode, override
				manual := !override && (mode == "0" || mode == "3" || mode == "4" || mode == "5")
				if !manual {
					view.Form = nil
				} else {
					view.Form.InvitationRequired = mode == "4"
					if mode == "5" {
						view.Form.EmailHint = "QA real mailbox verification required"
					}
				}
				if override || mode == "1" || mode == "3" {
					view.SMS = registrationSMSFixture()
				}
				if mode == "2" {
					view.Outcome, view.Message = RegistrationClosed, "QA registration closed"
				}
				output := renderRegistrationTemplateFixture(t, view)
				if strings.Contains(output, `name="topassword"`) != (manual && mode != "2") ||
					strings.Contains(output, "QA provider SMS instructions") != (view.SMS != nil && mode != "2") ||
					strings.Contains(output, `name="regcode"`) != (manual && mode == "4") {
					t.Fatal("selected registration mode or override was changed")
				}
			})
		}
	}
}

func TestRegistrationRendererInvalidFactsAreAtomic(t *testing.T) {
	for name, mutate := range map[string]func(*RegistrationView){
		"unknown mode":    func(v *RegistrationView) { v.Mode = "6" },
		"unknown outcome": func(v *RegistrationView) { v.Outcome = "GUESSED_SUCCESS" },
		"wrong action":    func(v *RegistrationView) { v.Form.ActionURL = "/other.html" },
		"no csrf":         func(v *RegistrationView) { v.Form.HiddenFields = v.Form.HiddenFields[:6] },
		"blank csrf":      func(v *RegistrationView) { v.Form.HiddenFields[6].Value = " \t" },
		"blank challenge": func(v *RegistrationView) { v.Form.HiddenFields[3].Value = " " },
		"no challenge": func(v *RegistrationView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields[:3], v.Form.HiddenFields[4:]...)
		},
		"wrong site":   func(v *RegistrationView) { v.Form.HiddenFields[2].Value = "2000" },
		"wrong class":  func(v *RegistrationView) { v.Form.HiddenFields[1].Value = "0" },
		"wrong sid":    func(v *RegistrationView) { v.Form.HiddenFields[5].Value = "PRIVATE" },
		"wrong mobile": func(v *RegistrationView) { v.Form.HiddenFields[4].Value = "other" },
		"wrong write":  func(v *RegistrationView) { v.Form.HiddenFields[0].Value = "other" },
		"wrong referral": func(v *RegistrationView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"tj", "OTHER"})
		},
		"duplicate hidden": func(v *RegistrationView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"siteid", "1000"})
		},
		"credential hidden": func(v *RegistrationView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"topassword", "PRIVATE"})
		},
		"missing captcha": func(v *RegistrationView) { v.Form.CaptchaText = "" },
		"invented captcha modes": func(v *RegistrationView) {
			v.Form.CaptchaImage = &BookViewImage{URL: "/NetImages/captcha.gif", Alt: "QA image"}
		},
		"missing invitation mode":    func(v *RegistrationView) { v.Mode = "4" },
		"mode5 missing email notice": func(v *RegistrationView) { v.Mode = "5" },
		"wrong agreement": func(v *RegistrationView) {
			v.Form.Agreement.URL = RegistrationPath + "?siteid=1000&classid=0&lice=view"
		},
		"SID return":    func(v *RegistrationView) { v.ReturnLinks[0].URL += "&sid=PRIVATE" },
		"legacy return": func(v *RegistrationView) { v.ReturnLinks[0].URL = "/wapindex.aspx?siteid=1000" },
		"no return":     func(v *RegistrationView) { v.ReturnLinks = nil },
		"pending returns only": func(v *RegistrationView) {
			v.ReturnLinks[0].URL, v.ReturnLinks[0].PendingReason = "", "QA not connected"
		},
		"closed interactive mode": func(v *RegistrationView) { v.Mode = "2" },
		"unexpected sms":          func(v *RegistrationView) { v.SMS = registrationSMSFixture() },
		"missing sms":             func(v *RegistrationView) { v.Mode, v.Form = "1", nil },
		"control text":            func(v *RegistrationView) { v.Remark = "bad\x00text" },
	} {
		t.Run(name, func(t *testing.T) {
			view := registrationTemplateFixture()
			mutate(&view)
			var output bytes.Buffer
			if err := RenderRegistration(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("invalid registration view emitted a partial page")
			}
		})
	}
}

func TestRegistrationRendererSafeOnlyStripsPrivateAndRetryData(t *testing.T) {
	for _, outcome := range []RegistrationOutcome{RegistrationClosed, RegistrationDenied, RegistrationPending, RegistrationReviewRequired} {
		view := registrationTemplateFixture()
		view.Outcome, view.Message, view.SID, view.Mode = outcome, "QA safe nonretry explanation", "PRIVATE-SID", "bad private mode"
		view.Form.Username, view.Remark = "PRIVATE-USERNAME", "PRIVATE-REMARK"
		view.SMS = &RegistrationSMSDisplay{Message: "PRIVATE-SMS", Channels: []RegistrationSMSChannel{{Number: "PRIVATE"}}}
		view.Receipt = &RegistrationReceipt{UserID: "PRIVATE-USER-ID", Username: "PRIVATE-RECEIPT"}
		view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID TEMPLATE"}
		output := renderRegistrationTemplateFixture(t, view)
		for _, forbidden := range []string{"PRIVATE", "<form", `name="topassword"`, "sms:", "<button"} {
			if strings.Contains(output, forbidden) {
				t.Fatalf("safe %s leaked %q", outcome, forbidden)
			}
		}
		if !strings.Contains(output, "QA safe nonretry explanation") || !strings.Contains(output, "QA return home") ||
			view.Form.Username != "PRIVATE-USERNAME" || view.CustomLayout.Template != "PRIVATE INVALID TEMPLATE" {
			t.Fatal("safe explanation/return/source changed")
		}
	}
}

func TestRegistrationRendererReceiptDoesNotImplyActivationOrLogin(t *testing.T) {
	for _, mode := range []string{"0", "5"} {
		view := registrationTemplateFixture()
		view.Outcome, view.Message, view.Mode, view.Form = RegistrationCreated, "QA verified registration result", mode, nil
		view.Receipt = &RegistrationReceipt{Username: "QA created account", UserID: "1001", Email: "qa@example.test", MailMessage: "QA provider accepted mail", ActivationRequired: mode == "5"}
		if mode == "0" {
			view.Receipt.Continue = &BookListLink{Key: "continue", Label: "QA continue to native account", URL: "/myfile.html?siteid=1000&classid=9"}
		}
		output := renderRegistrationTemplateFixture(t, view)
		if !strings.Contains(output, "1001") || !strings.Contains(output, "QA provider accepted mail") || strings.Contains(output, `name="topassword"`) ||
			strings.Contains(output, "QA continue to native account") != (mode == "0") || strings.Contains(output, "Complete account activation in your mailbox") != (mode == "5") {
			t.Fatal("registration write, mailbox activation and login were conflated")
		}
		if mode == "5" {
			view.Receipt.Continue = &BookListLink{Key: "continue", Label: "must not login", URL: "/myfile.html?siteid=1000"}
			var body bytes.Buffer
			if err := RenderRegistration(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("unactivated account exposed immediate-login capability")
			}
		}
	}
}

func TestRegistrationRendererSMSUsesOnlySuppliedEncodedChannels(t *testing.T) {
	channel := RegistrationSMSChannel{Label: "QA supplied", Number: "+10001", Message: "a & # + 50%"}
	href, err := registrationSMSHref(channel)
	if err != nil || string(href) != "sms:+10001?body="+url.QueryEscape(channel.Message) {
		t.Fatal("SMS action was synthesized or decoded", err)
	}
	for _, bad := range []string{"", "+", "++100", "100+001", "\u0661\u0660\u0660", "\uff0b10001", strings.Repeat("1", 33), "100?body=other", "100\r\nInjected", "javascript:alert(1)", "100 001"} {
		channel.Number = bad
		if _, err := registrationSMSHref(channel); err == nil {
			t.Fatal("unsafe SMS number accepted", bad)
		}
	}
	view := registrationTemplateFixture()
	view.Mode, view.Form, view.SMS = "1", nil, registrationSMSFixture()
	view.SMS.Channels, view.SMS.PendingReason = nil, "QA real SMS provider pending"
	output := renderRegistrationTemplateFixture(t, view)
	if !strings.Contains(output, "QA real SMS provider pending") || strings.Contains(output, "sms:") {
		t.Fatal("pending SMS fabricated a send action")
	}
}

func TestRegistrationRendererCloneKeepsProviderStateIndependent(t *testing.T) {
	view := registrationTemplateFixture()
	view.SMS = registrationSMSFixture()
	view.Stylesheets = []string{"/Template/default/site.css"}
	view.Form.CaptchaImage = &BookViewImage{URL: "/NetImages/captcha.gif", Alt: "QA original image"}
	view.SMS.StatusImage = &BookViewImage{URL: "/NetImages/status.gif", Alt: "QA original status"}
	view.Receipt = &RegistrationReceipt{Continue: &BookListLink{Label: "QA original continuation"}}
	view.CustomLayout = &NativePageLayout{Template: "QA original definition"}
	view.Navigation = &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: "/waplogin.html?siteid=1000", RegistrationPendingReason: "QA registration pending"}
	copy := cloneRegistrationView(view)
	copy.Form.HiddenFields[0].Value = "changed"
	copy.Form.AgreementText[0] = "changed"
	copy.Form.CaptchaImage.Alt = "changed"
	copy.SMS.Channels[0].Number = "changed"
	copy.SMS.MaskedRecentNames[0] = "changed"
	copy.SMS.Notes[0] = "changed"
	copy.SMS.StatusImage.Alt = "changed"
	copy.Receipt.Continue.Label = "changed"
	copy.CustomLayout.Template = "changed"
	copy.ReturnLinks[0].Label = "changed"
	copy.Stylesheets[0] = "changed"
	copy.Navigation.RegistrationPendingReason = "changed"
	if view.Form.HiddenFields[0].Value != "goadd" || view.Form.AgreementText[0] != "QA first agreement paragraph" ||
		view.Form.CaptchaImage.Alt != "QA original image" || view.SMS.Channels[0].Number != "10001" || view.SMS.MaskedRecentNames[0] != "QA-mask*****" ||
		view.SMS.Notes[0] != "QA source SMS note" || view.SMS.StatusImage.Alt != "QA original status" ||
		view.Navigation.RegistrationPendingReason != "QA registration pending" || view.Receipt.Continue.Label != "QA original continuation" || view.CustomLayout.Template != "QA original definition" ||
		view.ReturnLinks[0].Label != "QA return home" || view.Stylesheets[0] != "/Template/default/site.css" {
		t.Fatal("registration clone aliases provider state")
	}
}

func TestRegistrationRendererUnconfirmedReceiptsAreAtomic(t *testing.T) {
	for name, mutate := range map[string]func(*RegistrationView){
		"zero identity":         func(v *RegistrationView) { v.Receipt.UserID = "0" },
		"noncanonical identity": func(v *RegistrationView) { v.Receipt.UserID = "01001" },
		"missing mail outcome":  func(v *RegistrationView) { v.Receipt.MailMessage = " " },
		"wrong activation mode": func(v *RegistrationView) { v.Receipt.ActivationRequired = true },
		"missing continuation":  func(v *RegistrationView) { v.Receipt.Continue = nil },
		"pending continuation": func(v *RegistrationView) {
			v.Receipt.Continue.URL, v.Receipt.Continue.PendingReason = "", "QA native continuation pending"
		},
		"retry form": func(v *RegistrationView) { v.Form = registrationTemplateFixture().Form },
		"retry sms":  func(v *RegistrationView) { v.SMS = registrationSMSFixture() },
	} {
		t.Run(name, func(t *testing.T) {
			view := registrationTemplateFixture()
			view.Outcome, view.Message, view.Form = RegistrationCreated, "QA confirmed-account result", nil
			view.Receipt = &RegistrationReceipt{
				Username: "QA account", UserID: "1001", Email: "qa@example.test", MailMessage: "QA mail delivery failed, account creation confirmed",
				Continue: &BookListLink{Key: "continue", Label: "QA real continuation", URL: "/waplogin.html?siteid=1000"},
			}
			mutate(&view)
			var body bytes.Buffer
			if err := RenderRegistration(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("unconfirmed or retrying registration receipt emitted a page")
			}
		})
	}
}

func TestRegistrationRendererPublicChromeKeepsSIDOnlyInBoundForm(t *testing.T) {
	view := registrationTemplateFixture()
	view.SID, view.Form.HiddenFields[5].Value = "QA-PRIVATE-SID", "QA-PRIVATE-SID"
	view.Navigation = &NativeAccountNavigation{
		State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000&classid=9",
		MyFileURL: "/myfile.html?siteid=1000&classid=9&SID=QA-PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&classid=9&sid=QA-PRIVATE-SID",
		RegistrationURL: "/wapreg.html?siteid=1000&classid=9",
	}
	output := renderRegistrationTemplateFixture(t, view)
	hiddenSID := 0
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
			if attr.Key == "href" || attr.Key == "src" || attr.Key == "action" {
				if strings.Contains(attr.Val, view.SID) {
					t.Fatal("public chrome propagated the private request SID")
				}
			}
		}
		if name == "sid" && value == view.SID {
			hiddenSID++
		}
	}
	if hiddenSID != 1 || view.Form.HiddenFields[5].Value != view.SID || !strings.Contains(view.Navigation.MyFileURL, "SID=QA-PRIVATE-SID") {
		t.Fatal("registration mutated or lost its incoming form/navigation binding")
	}
}

func TestRegistrationRendererReviewRequiredDisablesOnlyRegistrationCapability(t *testing.T) {
	for _, member := range []bool{false, true} {
		view := registrationTemplateFixture()
		view.Outcome, view.Message, view.SID = RegistrationReviewRequired, "QA committed-prefix review; do not retry", "QA-PRIVATE-SID"
		if member {
			view.Navigation = &NativeAccountNavigation{
				State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000&classid=9",
				MyFileURL: "/myfile.html?siteid=1000&sid=QA-PRIVATE-SID", LogoutURL: LogoutPath + "?siteid=1000&sid=QA-PRIVATE-SID",
				RegistrationURL: "/wapreg.html?siteid=1000&classid=9",
			}
		}
		output := renderRegistrationTemplateFixture(t, view)
		for _, forbidden := range []string{`href="/wapreg.html`, `name="topassword"`, "QA-PRIVATE-SID"} {
			if strings.Contains(output, forbidden) {
				t.Fatal("review-required outcome exposed registration retry or private SID", forbidden)
			}
		}
		if !strings.Contains(output, view.Message) || !strings.Contains(output, "QA return home") || strings.Contains(output, `/myfile.html?`) != member || strings.Contains(output, LogoutPath+"?") != member {
			t.Fatal("review-required explanation or existing identity navigation was changed")
		}
		if !member && !strings.Contains(output, `/waplogin.html?classid=9&amp;siteid=1000`) {
			t.Fatal("review-required guest lacks same-site/class native login navigation")
		}
		if member && view.Navigation.RegistrationURL != "/wapreg.html?siteid=1000&classid=9" {
			t.Fatal("review-required rendering mutated provider registration capability")
		}
	}
}

func TestRegistrationRendererCustomSMSRestoresOnlyVerifiedHrefAtomically(t *testing.T) {
	view := registrationTemplateFixture()
	view.Mode, view.SMS = "3", registrationSMSFixture()
	view.SMS.Channels = []RegistrationSMSChannel{
		{Label: "QA first supplied channel", Number: "+10001", Message: "a & # + 50% /path.aspx"},
		{Label: "QA second supplied channel", Number: "10002", Message: "second supplied body"},
	}
	const shell = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-sms-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`
	view.CustomLayout = &NativePageLayout{Template: shell}
	output := renderRegistrationTemplateFixture(t, view)
	var hrefs []string
	z := html.NewTokenizer(strings.NewReader(output))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken {
			continue
		}
		token := z.Token()
		for _, attr := range token.Attr {
			if token.Data == "a" && attr.Key == "href" && strings.HasPrefix(attr.Val, "sms:") {
				hrefs = append(hrefs, attr.Val)
			}
		}
	}
	if len(hrefs) != len(view.SMS.Channels) || strings.Contains(output, "registration_sms_channel=") || !strings.Contains(output, `data-qa-sms-shell="1"`) {
		t.Fatal("custom registration lost or leaked its typed SMS bindings")
	}
	messageNodes := registrationTemplateNodes(registrationTemplateDocument(t, output), func(node *html.Node) bool {
		class, ok := registrationTemplateAttr(node, "class")
		return node.Type == html.ElementNode && node.Data == "p" && ok &&
			strings.Contains(" "+class+" ", " kl-registration-sms-message ")
	})
	if len(messageNodes) != len(view.SMS.Channels) {
		t.Fatal("custom registration lost or duplicated a visible SMS message")
	}
	for i, channel := range view.SMS.Channels {
		want, err := registrationSMSHref(channel)
		if err != nil || hrefs[i] != string(want) || registrationTemplateText(messageNodes[i]) != channel.Message {
			t.Fatalf("custom registration changed supplied SMS href or visible message: channel=%d got_href=%q want_href=%q got_message=%q want_message=%q href_error=%v",
				i, hrefs[i], string(want), registrationTemplateText(messageNodes[i]), channel.Message, err)
		}
	}
	// Scratch-looking user text is data, not an additional SMS capability.
	const dataText = "/wapreg.html?registration_sms_channel=0"
	view.Form.Username, view.SMS.Notes = dataText, []string{dataText}
	output = renderRegistrationTemplateFixture(t, view)
	if !strings.Contains(output, `name="tousername" value="`+dataText+`"`) || !strings.Contains(output, dataText+"</p>") {
		t.Fatal("typed SMS restoration rejected or changed ordinary provider text")
	}
	for _, extra := range []string{
		`<a href="/wapreg.html?registration_sms_channel=0">duplicated binding</a>`,
		`<a href="sms:999?body=injected">unverified channel</a>`,
		`<img src="unfinished`,
	} {
		view.CustomLayout.Template = strings.Replace(shell, "</body>", extra+"</body>", 1)
		var body bytes.Buffer
		if err := RenderRegistration(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("custom SMS failure emitted a partial page or unverified channel")
		}
	}
}

func TestRegistrationRendererDefaultCustomAndLateFailureAreAtomic(t *testing.T) {
	view := registrationTemplateFixture()
	view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-registration-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
	output := renderRegistrationTemplateFixture(t, view)
	for _, marker := range []string{`data-qa-registration-shell="1"`, "QA first agreement paragraph", "QA return home", RegistrationStylesheetPath, `class="kl-native-search"`, `data-native-slot="footer"`} {
		if !strings.Contains(output, marker) {
			t.Fatal("custom layout truncated registration flow", marker)
		}
	}
	view.CustomLayout.Template = `<html><body>{{template "native-page-body" .Page}}</body></html>`
	var body bytes.Buffer
	if err := RenderRegistration(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("late custom-layout failure committed partial form or receipt")
	}
}
