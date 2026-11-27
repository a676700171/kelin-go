package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strings"
)

const (
	PasswordRecoveryStylesheetVersion = "20261116-password-recovery-v3-receipt"
	passwordRecoveryFindIDPath        = "/id.html"
	passwordRecoveryRegistrationPath  = "/wapreg.html"
)

//go:embed assets/password-recovery.css
var passwordRecoveryAssets embed.FS

var passwordRecoveryTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/password-recovery.html"))

type passwordRecoveryTemplateData struct {
	PasswordRecoveryView
	Layout                      pageLayout
	Labels                      map[string]string
	Interactive, SafeOnly, Main bool
	MailStateLabel              string
	Chrome                      bool
	MainReturns                 []BookListLink
	MainOtherReturns            []BookListLink
	LogoURL                     string
	ReceiptDisplay              passwordRecoveryReceiptDisplay
}

type passwordRecoveryReceiptPart struct {
	Key, Text string
}

type passwordRecoveryReceiptDisplay struct {
	Parts                                           []passwordRecoveryReceiptPart
	HasRecipient, HasStatus, HasMailState, HasReset bool
}

// Bind exact already-validated fields inside the provider's complete message.
// Only missing fields need another line; never append a second mail summary.
func passwordRecoveryFormatReceipt(message string, receipt *PasswordRecoveryReceipt, mailLabel string, labels map[string]string) passwordRecoveryReceiptDisplay {
	display := passwordRecoveryReceiptDisplay{}
	if receipt == nil {
		return display
	}
	fields := []passwordRecoveryReceiptPart{{"recipient", receipt.RecipientEmail}, {"mail-status", receipt.Status}, {"mail-state", mailLabel}}
	if receipt.ResetConfirmed {
		fields = append(fields, passwordRecoveryReceiptPart{"reset-confirmed", labels["ResetConfirmed"]})
		// Both original HTML variants use this literal phrase for SHOWOK.
		fields = append(fields, passwordRecoveryReceiptPart{"reset-confirmed", "\u5df2\u6210\u529f\u91cd\u7f6e\u5bc6\u7801"})
	}
	seen := make(map[string]bool, len(fields))
	for message != "" {
		position, selected := len(message), -1
		for i, field := range fields {
			if seen[field.Key] || field.Text == "" {
				continue
			}
			index := strings.Index(message, field.Text)
			if index >= 0 && (index < position || index == position && (selected < 0 || len(field.Text) > len(fields[selected].Text))) {
				position, selected = index, i
			}
		}
		if selected < 0 {
			display.Parts = append(display.Parts, passwordRecoveryReceiptPart{Text: message})
			break
		}
		if position != 0 {
			display.Parts = append(display.Parts, passwordRecoveryReceiptPart{Text: message[:position]})
		}
		field := fields[selected]
		display.Parts = append(display.Parts, field)
		seen[field.Key] = true
		message = message[position+len(field.Text):]
	}
	display.HasRecipient, display.HasStatus = seen["recipient"], seen["mail-status"]
	display.HasMailState, display.HasReset = seen["mail-state"], seen["reset-confirmed"]
	return display
}

func passwordRecoveryLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	values := map[string][3]string{
		"Title":                   {"\u53d6\u56de\u5bc6\u7801", "\u53d6\u56de\u5bc6\u78bc", "Recover password"},
		"IdentityType":            {"\u67e5\u8be2\u65b9\u5f0f", "\u67e5\u8a62\u65b9\u5f0f", "Account lookup"},
		"UserID":                  {"\u7528\u6237ID", "\u7528\u6236ID", "User ID"},
		"Username":                {"\u7528\u6237\u540d", "\u7528\u6236\u540d", "Username"},
		"Identity":                {"\u7528\u6237\u540d\u6216\u4f1a\u5458ID", "\u7528\u6236\u540d\u6216\u6703\u54e1ID", "Username or member ID"},
		"Email":                   {"\u90ae\u7bb1\u5730\u5740*:", "\u90f5\u7bb1\u5730\u5740*:", "Email address*:"},
		"MainTitle":               {"\u627e\u56de\u5bc6\u7801", "\u627e\u56de\u5bc6\u78bc", "Recover password"},
		"MainIdentityPlaceholder": {"\u8f93\u5165\u4f60\u7684ID", "\u8f38\u5165\u4f60\u7684ID", "Enter your ID"},
		"MainEmailPlaceholder":    {"\u8f93\u5165ID\u7ed1\u5b9a\u7684\u90ae\u7bb1", "\u8f38\u5165ID\u7d81\u5b9a\u7684\u90f5\u7bb1", "Enter the email linked to your ID"},
		"MethodOne":               {"\u65b9\u6cd5\u4e00\uff1a", "\u65b9\u6cd5\u4e00\uff1a", "Method one:"},
		"MethodTwo":               {"\u65b9\u6cd5\u4e8c\uff1a", "\u65b9\u6cd5\u4e8c\uff1a", "Method two:"},
		"ManualExplanation":       {"\u8f93\u5165\u7528\u6237\u540d\u6216\u4f1a\u5458ID\u548c\u7535\u5b50\u90ae\u4ef6\u5730\u5740\uff1a", "\u8f38\u5165\u7528\u6236\u540d\u6216\u6703\u54e1ID\u548c\u96fb\u5b50\u90f5\u4ef6\u5730\u5740\uff1a", "Enter your username or member ID and email address:"},
		"Submit":                  {"\u4e0b\u4e00\u6b65", "\u4e0b\u4e00\u6b65", "Next"},
		"MainSubmit":              {"\u627e\u56de\u5bc6\u7801", "\u627e\u56de\u5bc6\u78bc", "Recover password"},
		"SMSExplanation":          {"\u5982\u679c\u672c\u7ad9\u542f\u7528\u77ed\u4fe1\u6ce8\u518c\u4f1a\u5458\u529f\u80fd\uff0c\u91cd\u53d1\u77ed\u4fe1\u6307\u4ee4\u5373\u53ef\u91cd\u7f6e\u5bc6\u7801\u3002", "\u5982\u679c\u672c\u7ad9\u555f\u7528\u77ed\u4fe1\u8a3b\u518a\u6703\u54e1\u529f\u80fd\uff0c\u91cd\u767c\u77ed\u4fe1\u6307\u4ee4\u5373\u53ef\u91cd\u8a2d\u5bc6\u78bc\u3002", "If this site enables SMS member registration, resending its original SMS instruction can reset the password."},
		"Registration":            {"\u77ed\u4fe1\u6ce8\u518c\u8bf4\u660e", "\u77ed\u4fe1\u8a3b\u518a\u8aaa\u660e", "SMS registration instructions"},
		"RegistrationUnavailable": {"\u672c\u9875\u672a\u63d0\u4f9b\u6ce8\u518c\u80fd\u529b\uff0c\u6ce8\u518c\u5165\u53e3\u6682\u4e0d\u53ef\u7528\u3002", "\u672c\u9801\u672a\u63d0\u4f9b\u8a3b\u518a\u80fd\u529b\uff0c\u8a3b\u518a\u5165\u53e3\u66ab\u4e0d\u53ef\u7528\u3002", "Registration is unavailable: this page has no supplied registration capability."},
		"FindID":                  {"\u627e\u56deID", "\u627e\u56deID", "Find member ID"},
		"Receipt":                 {"\u5904\u7406\u7ed3\u679c", "\u8655\u7406\u7d50\u679c", "Recovery result"},
		"MailState":               {"\u90ae\u4ef6\u5904\u7406\u72b6\u6001", "\u90f5\u4ef6\u8655\u7406\u72c0\u614b", "Mail attempt state"},
		"MailStatus":              {"\u90ae\u4ef6\u5904\u7406\u8bf4\u660e", "\u90f5\u4ef6\u8655\u7406\u8aaa\u660e", "Mail status details"},
		"ReceiptEmail":            {"\u90ae\u7bb1\u5730\u5740\uff1a", "\u90f5\u7bb1\u5730\u5740\uff1a", "Email address: "},
		"ReceiptMailStatus":       {"\u90ae\u4ef6\u53d1\u9001\u72b6\u6001\uff1a", "\u90f5\u4ef6\u767c\u9001\u72c0\u614b\uff1a", "Mail status: "},
		"ResetConfirmed":          {"\u5bc6\u7801\u91cd\u7f6e\u5df2\u786e\u8ba4", "\u5bc6\u78bc\u91cd\u8a2d\u5df2\u78ba\u8a8d", "Password reset confirmed"},
		"MailSent":                {"\u90ae\u4ef6\u63d0\u4ea4\u5df2\u786e\u8ba4", "\u90f5\u4ef6\u63d0\u4ea4\u5df2\u78ba\u8a8d", "Mail submission confirmed"},
		"MailFailed":              {"\u90ae\u4ef6\u5c1d\u8bd5\u5931\u8d25", "\u90f5\u4ef6\u5617\u8a66\u5931\u6557", "Mail attempt failed"},
		"MailUnknown":             {"\u90ae\u4ef6\u7ed3\u679c\u672a\u786e\u8ba4", "\u90f5\u4ef6\u7d50\u679c\u672a\u78ba\u8a8d", "Mail outcome unknown"},
		"MailNotAttempted":        {"\u672a\u5c1d\u8bd5\u53d1\u9001\u90ae\u4ef6", "\u672a\u5617\u8a66\u767c\u9001\u90f5\u4ef6", "Mail not attempted"},
		"Return":                  {"\u8fd4\u56de", "\u8fd4\u56de", "Return"},
	}
	labels := make(map[string]string, len(values))
	for key, texts := range values {
		labels[key] = texts[index]
	}
	return labels
}

func passwordRecoveryText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("password recovery display text is invalid")
		}
	}
	return nil
}

func passwordRecoveryRequired(values ...string) error {
	if err := passwordRecoveryText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("password recovery display field is missing")
		}
	}
	return nil
}

func passwordRecoveryLink(link BookListLink, view PasswordRecoveryView, active bool) error {
	if err := passwordRecoveryRequired(link.Key, link.Label); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		if active {
			return errors.New("password recovery requires a real native return")
		}
		return nil
	}
	if _, err := NativePageURL(link.URL); err != nil {
		return err
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(link.URL) {
		return ErrNonNativeURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != view.SiteID {
		return errors.New("password recovery navigation changes the selected site")
	}
	for name, values := range query {
		if len(values) != 1 || name != "siteid" && name != "classid" {
			return errors.New("password recovery navigation carries private or unexpected context")
		}
	}
	return nil
}

func passwordRecoveryValidateForm(form *PasswordRecoveryManualForm, view PasswordRecoveryView) error {
	path := PasswordRecoveryPath
	if view.Variant == PasswordRecoveryGeneral {
		path = PasswordRecoveryGeneralPath
	}
	if form == nil || form.ActionURL != path {
		return errors.New("password recovery form must submit to its own native page")
	}
	if err := passwordRecoveryText(form.IdentityType, form.Identity, form.Email); err != nil {
		return err
	}
	if form.IdentityType != "0" && (view.Variant != PasswordRecoveryGeneral || form.IdentityType != "1") {
		return errors.New("password recovery lookup type disagrees with its variant")
	}
	required := map[string]string{"action": "gomod", "siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "sid": true, "csrf": true}
	if view.Variant == PasswordRecoveryMain {
		required["totype"], allowed["totype"] = "0", true
	}
	seen := make(map[string]bool, len(form.HiddenFields))
	for _, field := range form.HiddenFields {
		if !allowed[field.Name] || seen[field.Name] {
			return errors.New("password recovery hidden context is unknown or duplicated")
		}
		if err := passwordRecoveryText(field.Value); err != nil {
			return err
		}
		seen[field.Name] = true
		if expected, ok := required[field.Name]; ok && field.Value != expected {
			return errors.New("password recovery hidden context changes its page binding")
		}
		if field.Name == "csrf" && strings.TrimSpace(field.Value) == "" {
			return errors.New("password recovery native CSRF is missing")
		}
	}
	for name := range required {
		if !seen[name] {
			return errors.New("password recovery hidden page binding is incomplete")
		}
	}
	if !seen["csrf"] {
		return errors.New("password recovery form lacks independent native CSRF")
	}
	return nil
}

func passwordRecoveryMailLabel(receipt *PasswordRecoveryReceipt, outcome PasswordRecoveryOutcome, labels map[string]string) (string, error) {
	if receipt == nil {
		return "", errors.New("password recovery result lacks a real receipt")
	}
	if err := passwordRecoveryRequired(receipt.RecipientEmail, receipt.Status); err != nil {
		return "", err
	}
	if receipt.ResetConfirmed != (outcome == PasswordRecoveryResetConfirmed) {
		return "", errors.New("password recovery mail and reset confirmation disagree")
	}
	key := ""
	switch receipt.MailState {
	case PasswordRecoveryMailSent:
		key = "MailSent"
	case PasswordRecoveryMailFailed:
		key = "MailFailed"
	case PasswordRecoveryMailUnknown:
		key = "MailUnknown"
	case PasswordRecoveryMailNotAttempted:
		if outcome == PasswordRecoveryMailAttempted {
			return "", errors.New("password recovery attempted-mail result was not attempted")
		}
		key = "MailNotAttempted"
	default:
		return "", errors.New("password recovery mail state is unknown")
	}
	return labels[key], nil
}

func clonePasswordRecoveryView(view PasswordRecoveryView) PasswordRecoveryView {
	view.PageContext = ClonePageContext(view.PageContext)
	view.ReturnLinks = append([]BookListLink(nil), view.ReturnLinks...)
	if view.Form != nil {
		form := *view.Form
		form.HiddenFields = append([]NativeHiddenField(nil), form.HiddenFields...)
		view.Form = &form
	}
	if view.Receipt != nil {
		receipt := *view.Receipt
		view.Receipt = &receipt
	}
	if view.Registration != nil {
		link := *view.Registration
		view.Registration = &link
	}
	if view.FindID != nil {
		link := *view.FindID
		view.FindID = &link
	}
	if view.CustomLayout != nil {
		layout := *view.CustomLayout
		view.CustomLayout = &layout
	}
	return view
}

func RenderPasswordRecovery(w io.Writer, source PasswordRecoveryView) error {
	view := clonePasswordRecoveryView(source)
	if err := passwordRecoveryText(view.SiteID, view.ClassID, view.SID, view.SiteName, view.Lang); err != nil {
		return err
	}
	if view.Variant != PasswordRecoveryMain && view.Variant != PasswordRecoveryGeneral {
		return errors.New("password recovery variant is unknown")
	}
	interactive, safeOnly, receipt := false, false, false
	switch view.Outcome {
	case PasswordRecoveryForm, PasswordRecoveryRequired, PasswordRecoveryNotFound:
		interactive = true
	case PasswordRecoveryMailAttempted, PasswordRecoveryResetConfirmed:
		receipt = true
	case PasswordRecoveryExpired:
	case PasswordRecoveryPending, PasswordRecoveryDenied, PasswordRecoveryReviewRequired:
		safeOnly = true
	default:
		return errors.New("password recovery outcome is unknown")
	}
	if view.Outcome != PasswordRecoveryForm {
		if err := passwordRecoveryRequired(view.Message); err != nil {
			return err
		}
	}
	if safeOnly {
		view = PasswordRecoveryView{PageContext: view.PageContext, Variant: view.Variant, Outcome: view.Outcome, Message: view.Message, ReturnLinks: view.ReturnLinks}
	}
	if err := passwordRecoveryText(view.Message); err != nil {
		return err
	}
	activeReturn, seen := false, make(map[string]bool, len(view.ReturnLinks))
	for _, link := range view.ReturnLinks {
		if seen[link.Key] {
			return errors.New("password recovery return key is duplicated")
		}
		seen[link.Key] = true
		if err := passwordRecoveryLink(link, view, false); err != nil {
			return err
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			if u.Path == PasswordRecoveryPath || u.Path == PasswordRecoveryGeneralPath || view.Outcome == PasswordRecoveryReviewRequired && (u.Path == passwordRecoveryFindIDPath || u.Path == passwordRecoveryRegistrationPath) {
				return errors.New("password recovery return cannot be a retry request")
			}
			activeReturn = true
		}
	}
	if !activeReturn {
		return errors.New("password recovery has no active same-site return")
	}
	labels := passwordRecoveryLabelsFor(view.Lang)
	mailLabel := ""
	if !safeOnly {
		if interactive {
			if view.Receipt != nil {
				return errors.New("password recovery form cannot claim a reset or mail receipt")
			}
			if err := passwordRecoveryValidateForm(view.Form, view); err != nil {
				return err
			}
			capability := view.FindID
			if view.Variant == PasswordRecoveryGeneral {
				view.FindID = nil
				capability = view.Registration
			} else {
				view.Registration = nil
			}
			if capability == nil {
				return errors.New("password recovery form capability is missing")
			}
			if err := passwordRecoveryLink(*capability, view, false); err != nil {
				return err
			}
			if capability.URL != "" {
				u, _ := url.Parse(capability.URL)
				expected := passwordRecoveryFindIDPath
				if view.Variant == PasswordRecoveryGeneral {
					expected = passwordRecoveryRegistrationPath
				}
				if u.Path != expected {
					return errors.New("password recovery capability has the wrong native purpose")
				}
			}
		} else {
			if view.Form != nil {
				return errors.New("password recovery result cannot contain a retry form")
			}
			view.FindID, view.Registration = nil, nil
			if receipt {
				var err error
				mailLabel, err = passwordRecoveryMailLabel(view.Receipt, view.Outcome, labels)
				if err != nil {
					return err
				}
			} else if view.Receipt != nil {
				return errors.New("password recovery expired request cannot claim a receipt")
			}
		}
	}
	view.Stylesheets = append(view.Stylesheets, PasswordRecoveryStylesheetPath+"?v="+PasswordRecoveryStylesheetVersion)
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	title := labels["Title"]
	if view.Variant == PasswordRecoveryMain {
		title = labels["MainTitle"]
	}
	layout, err := newPageLayout(view.PageContext, title)
	if err != nil {
		return err
	}
	if view.Navigation == nil {
		// A valid recovery page is not evidence that registration is connected.
		layout.HasAccountNavigation = true
		layout.RegisterURL, layout.RegistrationPendingReason = "", labels["RegistrationUnavailable"]
		layout.LoginURL = LoginPath + "?" + url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}.Encode()
	}
	if view.Outcome == PasswordRecoveryReviewRequired {
		layout.HasAccountNavigation = true
		layout.RegisterURL, layout.RegistrationPendingReason = "", view.Message
	}
	mainReturns := view.ReturnLinks
	for _, link := range view.ReturnLinks {
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			if u.Path == LoginPath {
				mainReturns = []BookListLink{link}
				break
			}
		}
	}
	var mainOtherReturns []BookListLink
	for _, link := range view.ReturnLinks {
		shown := false
		for _, selected := range mainReturns {
			if selected.Key == link.Key {
				shown = true
				break
			}
		}
		if !shown {
			mainOtherReturns = append(mainOtherReturns, link)
		}
	}
	data := passwordRecoveryTemplateData{PasswordRecoveryView: view, Layout: layout, Labels: labels, Interactive: interactive, SafeOnly: safeOnly,
		Main: view.Variant == PasswordRecoveryMain, MailStateLabel: mailLabel, LogoURL: LoginLogoPath, MainReturns: mainReturns, MainOtherReturns: mainOtherReturns,
		Chrome: view.Variant == PasswordRecoveryGeneral || safeOnly || view.CustomLayout != nil}
	if receipt {
		data.ReceiptDisplay = passwordRecoveryFormatReceipt(view.Message, view.Receipt, mailLabel, labels)
	}
	return renderNativeLayout(w, passwordRecoveryTemplate, "password-recovery.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func ValidatePasswordRecoveryView(view PasswordRecoveryView) error {
	return RenderPasswordRecovery(io.Discard, view)
}
