package frontend

import (
	"strings"
	"testing"
)

func TestPasswordRecoveryOriginalMainStandaloneAndNativeControls(t *testing.T) {
	view := passwordRecoveryTemplateFixture(PasswordRecoveryMain)
	view.Lang = "0"
	source := renderPasswordRecoveryTemplateFixture(t, view)
	doc := recoveryTemplateDocument(t, source)
	body := recoveryTemplateByAttr(t, doc, "data-native-slot", "body")
	if !nodeClass(body, "kl-recovery-page--main") || !strings.Contains(source, "page3-bg") || strings.Contains(source, "kl-native-card") {
		t.Fatal("MAIN did not select its independent reference form")
	}
	for _, forbidden := range []string{`data-native-slot="header"`, `data-native-slot="footer"`, "QA return home"} {
		if strings.Contains(source, forbidden) {
			t.Fatal("MAIN gained unrelated public chrome", forbidden)
		}
	}
	identity := recoveryTemplateByAttr(t, doc, "name", "toname")
	email := recoveryTemplateByAttr(t, doc, "name", "toemail")
	if recoveryTemplateAttr(identity, "placeholder") != "\u8f93\u5165\u4f60\u7684ID" || recoveryTemplateAttr(email, "placeholder") != "\u8f93\u5165ID\u7ed1\u5b9a\u7684\u90ae\u7bb1" {
		t.Fatal("MAIN reference placeholders changed")
	}
	form := recoveryTemplateByAttr(t, doc, "data-recovery-slot", "form")
	if !nodeClass(form, "lz-box") || recoveryTemplateAttr(form, "action") != PasswordRecoveryPath {
		t.Fatal("MAIN original form layout did not retain its native action")
	}
	logo := recoveryTemplateByAttr(t, doc, "src", LoginLogoPath)
	if logo.Data != "img" || !strings.Contains(source, `class="kl-recovery-submit lz-login-btn"`) {
		t.Fatal("MAIN logo or accessible reference submit position was lost")
	}
}

func TestPasswordRecoveryOriginalGeneralOrderAndIdentityChoices(t *testing.T) {
	view := passwordRecoveryTemplateFixture(PasswordRecoveryGeneral)
	view.Lang, view.Outcome, view.Message = "0", PasswordRecoveryRequired, "* \u6240\u6709\u8f93\u5165\u9879\u4e0d\u80fd\u4e3a\u7a7a\uff01"
	view.Form.IdentityType = "1"
	source := renderPasswordRecoveryTemplateFixture(t, view)
	doc := recoveryTemplateDocument(t, source)
	if recoveryTemplateText(recoveryTemplateByAttr(t, doc, "id", "recovery-title")) != "\u53d6\u56de\u5bc6\u7801" || strings.Contains(source, "kl-native-card") {
		t.Fatal("GENERAL gained a generic card or lost the reference subtitle")
	}
	if !(strings.Index(source, `class="subtitle"`) < strings.Index(source, `data-recovery-slot="message"`) && strings.Index(source, `data-recovery-slot="message"`) < strings.Index(source, `data-recovery-slot="sms"`) && strings.Index(source, `data-recovery-slot="sms"`) < strings.Index(source, `data-recovery-slot="form"`) && strings.Index(source, `data-recovery-slot="form"`) < strings.Index(source, `data-recovery-slot="return"`)) {
		t.Fatal("GENERAL reference title/message/help/form/return order changed")
	}
	selectField := recoveryTemplateByAttr(t, doc, "name", "totype")
	if !strings.Contains(recoveryTemplateText(selectField), "\u7528\u6237ID") || !strings.Contains(recoveryTemplateText(selectField), "\u7528\u6237\u540d") {
		t.Fatal("GENERAL identity option wording changed")
	}
	if !strings.Contains(source, "\u90ae\u7bb1\u5730\u5740*:") || !strings.Contains(source, "\u65b9\u6cd5\u4e00\uff1a") || !strings.Contains(source, "\u65b9\u6cd5\u4e8c\uff1a") || !strings.Contains(source, "\u8f93\u5165\u7528\u6237\u540d\u6216\u4f1a\u5458ID\u548c\u7535\u5b50\u90ae\u4ef6\u5730\u5740\uff1a") {
		t.Fatal("GENERAL reference instructions or email wording was lost")
	}
}

func TestPasswordRecoveryOriginalFailureMessagesRemainProviderFacts(t *testing.T) {
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		for _, tc := range []struct {
			outcome PasswordRecoveryOutcome
			message string
		}{
			{PasswordRecoveryRequired, "* \u6240\u6709\u8f93\u5165\u9879\u4e0d\u80fd\u4e3a\u7a7a\uff01"},
			{PasswordRecoveryNotFound, "* \u67e5\u65e0\u8bb0\u5f55\uff01"},
			{PasswordRecoveryExpired, "* \u6b64\u94fe\u63a5\u5df2\u5931\u6548\u4e86\uff01"},
		} {
			t.Run(string(variant)+"-"+string(tc.outcome), func(t *testing.T) {
				view := passwordRecoveryTemplateFixture(variant)
				view.Outcome, view.Message = tc.outcome, tc.message
				if tc.outcome == PasswordRecoveryExpired {
					view.Form = nil
				}
				source := renderPasswordRecoveryTemplateFixture(t, view)
				doc := recoveryTemplateDocument(t, source)
				if recoveryTemplateText(recoveryTemplateByAttr(t, doc, "data-recovery-slot", "message")) != tc.message || recoveryTemplateSlotCount(doc, "receipt") != 0 || recoveryTemplateSlotCount(doc, "reset-confirmed") != 0 {
					t.Fatal("failure outcome was changed or acquired a fake success")
				}
				if tc.outcome == PasswordRecoveryExpired && recoveryTemplateSlotCount(doc, "form") != 0 {
					t.Fatal("expired link acquired a retry form")
				}
			})
		}
	}
}

func TestPasswordRecoveryOriginalMainCompactStyleSource(t *testing.T) {
	asset, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(asset)
	for _, marker := range []string{"max-width: 280px;", "padding: 10px;", "background: rgba(0,0,0,0.2);", "blur(1.5px)", "/Template/lz_kelink_2015_06_07/png/03.jpg", "/img/name.png", "/img/pass.png", "height: 32px;", "background-size: 20px 20px;", "max-width: 35%;"} {
		if !strings.Contains(css, marker) {
			t.Error("MAIN reference compact style missing", marker)
		}
	}
	for _, forbidden := range []string{"max-width: 460px", "max-width: 720px", "overflow-x: hidden"} {
		if strings.Contains(css, forbidden) {
			t.Error("independent MAIN gained generic or clipping geometry", forbidden)
		}
	}
}
