package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const RegistrationStylesheetVersion = "20261116-registration-v2-original"

//go:embed assets/registration.css
var registrationAssets embed.FS

var registrationTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/registration.html"))

type registrationSMSChannelDisplay struct {
	Label, Number, Message string
	Href                   template.URL
}

type registrationTemplateData struct {
	RegistrationView
	Layout                                  pageLayout
	Labels                                  map[string]string
	Interactive, Created, SafeOnly          bool
	SMSChannels                             []registrationSMSChannelDisplay
	ActivationTerminal, ActivationSucceeded bool
}

func registrationLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	values := map[string][3]string{
		"Title":        {"\u6ce8\u518c\u666e\u901a\u4f1a\u5458", "\u8a3b\u518a\u666e\u901a\u6703\u54e1", "Register account"},
		"Username":     {"\u7528\u6237\u540d\u6216\u624b\u673a\u53f7\u7801", "\u7528\u6236\u540d\u6216\u624b\u6a5f\u865f\u78bc", "Username or mobile"},
		"Nickname":     {"\u6635\u79f0", "\u66b1\u7a31", "Nickname"},
		"Password":     {"\u5bc6\u7801", "\u5bc6\u78bc", "Password"},
		"Email":        {"\u90ae\u7bb1,\u7528\u4e8e\u53d6\u56de\u5bc6\u7801", "\u90f5\u7bb1,\u7528\u65bc\u53d6\u56de\u5bc6\u78bc", "Email"},
		"Sex":          {"\u6027\u522b", "\u6027\u5225", "Sex"},
		"Female":       {"\u5973", "\u5973", "Female"},
		"Male":         {"\u7537", "\u7537", "Male"},
		"Invitation":   {"\u9080\u8bf7\u7801", "\u9080\u8acb\u78bc", "Invitation code"},
		"Captcha":      {"\u9a8c\u8bc1\u7801", "\u9a57\u8b49\u78bc", "Verification code"},
		"CaptchaInput": {"\u8f93\u5165", "\u8f38\u5165", " input"},
		"Referral":     {"\u63a8\u8350\u4eba", "\u63a8\u85a6\u4eba", "Referrer"},
		"Submit":       {"\u63d0 \u4ea4 \u6ce8 \u518c", "\u63d0 \u4ea4 \u8a3b \u518a", "reg submit"},
		"SMS":          {"\u77ed\u4fe1\u6ce8\u518c", "\u77ed\u4fe1\u8a3b\u518a", "SMS registration"},
		"Recent":       {"\u672c\u7ad9\u6700\u65b0\u6ce8\u518c\u524d8\u4f4d\uff1a", "\u672c\u7ad9\u6700\u65b0\u8a3b\u518a\u524d8\u4f4d\uff1a", "Latest eight registrations:"},
		"Receipt":      {"\u6ce8\u518c\u7ed3\u679c", "\u8a3b\u518a\u7d50\u679c", "Registration result"},
		"UserID":       {"\u4f1a\u5458ID", "\u6703\u54e1ID", "Member ID"},
		"Mail":         {"\u90ae\u4ef6\u7ed3\u679c", "\u90f5\u4ef6\u7d50\u679c", "Mail result"},
		"Activation":   {"\u8bf7\u5230\u90ae\u7bb1\u5b8c\u6210\u8d26\u53f7\u6fc0\u6d3b", "\u8acb\u5230\u90f5\u7bb1\u5b8c\u6210\u5e33\u865f\u555f\u7528", "Complete account activation in your mailbox"},
		"Return":       {"\u8fd4\u56de", "\u8fd4\u56de", "Return"},
		// Original ShowTipInfo activation strings are Chinese in every language.
		"ActivationSucceededPrefix": {"\u606d\u559c\u60a8\uff0c\u4f1a\u5458\u6635\u79f0\uff1a", "\u606d\u559c\u60a8\uff0c\u4f1a\u5458\u6635\u79f0\uff1a", "\u606d\u559c\u60a8\uff0c\u4f1a\u5458\u6635\u79f0\uff1a"},
		"ActivationSucceededSuffix": {"\u5e10\u53f7\u6fc0\u6d3b\u6210\u529f\u3002", "\u5e10\u53f7\u6fc0\u6d3b\u6210\u529f\u3002", "\u5e10\u53f7\u6fc0\u6d3b\u6210\u529f\u3002"},
		"ActivationFailure":         {"\u62b1\u6b49\uff0c\u5e10\u53f7\u6fc0\u6d3b\u5931\u8d25\uff0c\u539f\u56e0:\u53ef\u80fd\u5df2\u6fc0\u6d3b\uff0c\u6216\u6821\u9a8c\u7801\u5bf9\u4e0d\u4e0a\uff0c\u6216\u4f1a\u5458\u4e0d\u5b58\u5728\u3002", "\u62b1\u6b49\uff0c\u5e10\u53f7\u6fc0\u6d3b\u5931\u8d25\uff0c\u539f\u56e0:\u53ef\u80fd\u5df2\u6fc0\u6d3b\uff0c\u6216\u6821\u9a8c\u7801\u5bf9\u4e0d\u4e0a\uff0c\u6216\u4f1a\u5458\u4e0d\u5b58\u5728\u3002", "\u62b1\u6b49\uff0c\u5e10\u53f7\u6fc0\u6d3b\u5931\u8d25\uff0c\u539f\u56e0:\u53ef\u80fd\u5df2\u6fc0\u6d3b\uff0c\u6216\u6821\u9a8c\u7801\u5bf9\u4e0d\u4e0a\uff0c\u6216\u4f1a\u5458\u4e0d\u5b58\u5728\u3002"},
	}
	labels := make(map[string]string, len(values))
	for key, texts := range values {
		labels[key] = texts[index]
	}
	return labels
}

func registrationSafeOnly(outcome RegistrationOutcome) bool {
	return outcome == RegistrationClosed || outcome == RegistrationDenied || outcome == RegistrationPending || outcome == RegistrationReviewRequired
}

func registrationEditable(outcome RegistrationOutcome) bool {
	switch outcome {
	case RegistrationForm, RegistrationWaiting, RegistrationInvitationError, RegistrationRequiredFields,
		RegistrationEmailError, RegistrationCaptchaError, RegistrationUsernameFormat, RegistrationUsernameLength,
		RegistrationUsernameExists, RegistrationNicknameExists, RegistrationEmailExists:
		return true
	}
	return false
}

func registrationText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("registration display text is invalid")
		}
	}
	return nil
}

func registrationRequired(values ...string) error {
	if err := registrationText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("registration display field is missing")
		}
	}
	return nil
}

func validateRegistrationLink(link BookListLink, view RegistrationView, active bool) error {
	if err := registrationRequired(link.Key, link.Label); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		if active {
			return errors.New("registration requires a real native link")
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
		return errors.New("registration navigation changes the selected site")
	}
	for key, values := range query {
		if len(values) != 1 || strings.EqualFold(key, "sid") {
			return errors.New("registration navigation carries duplicate values or SID")
		}
	}
	return nil
}

func validateRegistrationForm(form *RegistrationManualForm, view RegistrationView) error {
	if form == nil || form.ActionURL != RegistrationPath {
		return errors.New("registration form must submit to its own native page")
	}
	if err := registrationText(form.Username, form.Nickname, form.Email, form.Sex, form.InvitationCode, form.VerificationCode, form.Referral, form.EmailHint, form.CaptchaText); err != nil {
		return err
	}
	if form.Sex != "" && form.Sex != "0" && form.Sex != "1" {
		return errors.New("registration sex option is invalid")
	}
	if form.InvitationRequired != (view.Mode == "4") || view.Mode == "5" && strings.TrimSpace(form.EmailHint) == "" {
		return errors.New("registration invitation or activation display disagrees with its mode")
	}
	if (form.CaptchaImage == nil) == (strings.TrimSpace(form.CaptchaText) == "") {
		return errors.New("registration requires one real captcha display")
	}
	if form.CaptchaImage != nil {
		if err := validateBookViewImage(*form.CaptchaImage); err != nil {
			return err
		}
	}
	required := map[string]string{"action": "goadd", "siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID, "tomobile": "13"}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "sid": true, "tomobile": true, "codechecks": true, "csrf": true, "tj": true}
	seen := make(map[string]bool)
	for _, field := range form.HiddenFields {
		if !allowed[field.Name] || seen[field.Name] {
			return errors.New("registration hidden context is unknown or duplicated")
		}
		if err := registrationText(field.Value); err != nil {
			return err
		}
		seen[field.Name] = true
		if expected, ok := required[field.Name]; ok && field.Value != expected {
			return errors.New("registration hidden context changes its page binding")
		}
		if (field.Name == "csrf" || field.Name == "codechecks") && strings.TrimSpace(field.Value) == "" {
			return errors.New("registration challenge or CSRF context is missing")
		}
		if field.Name == "tj" && field.Value != form.Referral {
			return errors.New("registration referral display changes its request context")
		}
	}
	for name := range required {
		if !seen[name] {
			return errors.New("registration hidden page binding is incomplete")
		}
	}
	if !seen["csrf"] || !seen["codechecks"] {
		return errors.New("registration form lacks real CSRF or challenge context")
	}
	if err := validateRegistrationLink(form.Agreement, view, true); err != nil {
		return err
	}
	agreement, _ := url.Parse(form.Agreement.URL)
	query, _ := url.ParseQuery(agreement.RawQuery)
	if agreement.Path != RegistrationPath || query.Get("classid") != view.ClassID || query.Get("lice") != "view" {
		return errors.New("registration agreement changes its form context")
	}
	for key := range query {
		if key != "siteid" && key != "classid" && key != "lice" {
			return errors.New("registration agreement carries an unexpected action")
		}
	}
	return registrationText(form.AgreementText...)
}

func registrationSMSHref(channel RegistrationSMSChannel) (template.URL, error) {
	if err := registrationRequired(channel.Label, channel.Number, channel.Message); err != nil {
		return "", err
	}
	for i, c := range channel.Number {
		if c >= '0' && c <= '9' {
			continue
		}
		if c != '+' || i != 0 {
			return "", errors.New("registration SMS number is invalid")
		}
	}
	if channel.Number == "+" || len(channel.Number) > 32 {
		return "", errors.New("registration SMS number is invalid")
	}
	return template.URL("sms:" + channel.Number + "?body=" + url.QueryEscape(channel.Message)), nil
}

func validateRegistrationSMS(sms *RegistrationSMSDisplay, view RegistrationView) ([]registrationSMSChannelDisplay, error) {
	if sms == nil {
		return nil, errors.New("registration SMS display is missing")
	}
	if err := registrationRequired(sms.Message); err != nil {
		return nil, err
	}
	if err := registrationText(sms.PendingReason); err != nil {
		return nil, err
	}
	if (len(sms.Channels) == 0) != (strings.TrimSpace(sms.PendingReason) != "") {
		return nil, errors.New("registration SMS capability is ambiguous")
	}
	channels := make([]registrationSMSChannelDisplay, 0, len(sms.Channels))
	for _, channel := range sms.Channels {
		href, err := registrationSMSHref(channel)
		if err != nil {
			return nil, err
		}
		channels = append(channels, registrationSMSChannelDisplay{channel.Label, channel.Number, channel.Message, href})
	}
	if sms.StatusImage != nil {
		if err := validateBookViewImage(*sms.StatusImage); err != nil {
			return nil, err
		}
	}
	for _, link := range []BookListLink{sms.Refresh, sms.Errors} {
		if err := validateRegistrationLink(link, view, false); err != nil {
			return nil, err
		}
	}
	if err := registrationText(sms.Notes...); err != nil {
		return nil, err
	}
	if err := registrationText(sms.MaskedRecentNames...); err != nil {
		return nil, err
	}
	if len(sms.MaskedRecentNames) > 8 || len(sms.RecentAccounts) > 8 || len(sms.MaskedRecentNames) != 0 && len(sms.RecentAccounts) != 0 {
		return nil, errors.New("registration recent accounts are duplicated or exceed the original eight rows")
	}
	for _, account := range sms.RecentAccounts {
		if err := registrationRequired(account.MaskedName, account.RegisteredAtDisplay); err != nil {
			return nil, err
		}
		stamp, err := time.Parse("01-02 15:04", account.RegisteredAtDisplay)
		if err != nil || stamp.Format("01-02 15:04") != account.RegisteredAtDisplay {
			return nil, errors.New("registration recent account time must be the supplied MM-dd HH:mm display")
		}
	}
	return channels, nil
}

func cloneRegistrationView(view RegistrationView) RegistrationView {
	view.PageContext = ClonePageContext(view.PageContext)
	view.ReturnLinks = append([]BookListLink(nil), view.ReturnLinks...)
	if view.Form != nil {
		form := *view.Form
		form.HiddenFields = append([]NativeHiddenField(nil), form.HiddenFields...)
		form.AgreementText = append([]string(nil), form.AgreementText...)
		if form.CaptchaImage != nil {
			image := *form.CaptchaImage
			form.CaptchaImage = &image
		}
		view.Form = &form
	}
	if view.SMS != nil {
		sms := *view.SMS
		sms.Channels = append([]RegistrationSMSChannel(nil), sms.Channels...)
		sms.MaskedRecentNames = append([]string(nil), sms.MaskedRecentNames...)
		sms.RecentAccounts = append([]RegistrationRecentAccount(nil), sms.RecentAccounts...)
		sms.Notes = append([]string(nil), sms.Notes...)
		if sms.StatusImage != nil {
			image := *sms.StatusImage
			sms.StatusImage = &image
		}
		view.SMS = &sms
	}
	if view.Receipt != nil {
		receipt := *view.Receipt
		if receipt.Continue != nil {
			link := *receipt.Continue
			receipt.Continue = &link
		}
		view.Receipt = &receipt
	}
	if view.Activation != nil {
		activation := *view.Activation
		view.Activation = &activation
	}
	if view.CustomLayout != nil {
		custom := *view.CustomLayout
		view.CustomLayout = &custom
	}
	return view
}

func renderRegistrationLayout(w io.Writer, data registrationTemplateData) error {
	custom := data.CustomLayout
	if custom == nil || len(data.SMSChannels) == 0 {
		return renderNativeLayout(w, registrationTemplate, "registration.html", custom, nativeLayoutData{Layout: data.Layout, Page: data})
	}
	// Shared custom-layout validation admits native page links, not SMS schemes.
	// Mask only already-validated provider channels, then restore their exact hrefs
	// after the shared validator has compared all protected slots atomically.
	const prefix = RegistrationPath + "?registration_sms_channel="
	originals := make(map[string]string, len(data.SMSChannels))
	data.SMSChannels = append([]registrationSMSChannelDisplay(nil), data.SMSChannels...)
	for i := range data.SMSChannels {
		masked := prefix + strconv.Itoa(i)
		originals[masked] = string(data.SMSChannels[i].Href)
		data.SMSChannels[i].Href = template.URL(masked)
	}
	var body layoutBuffer
	if err := renderNativeLayout(&body, registrationTemplate, "registration.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	var output layoutBuffer
	seen := make(map[string]bool, len(originals))
	z := html.NewTokenizer(strings.NewReader(body.String()))
	consumed := 0
	for {
		kind := z.Next()
		raw := string(z.Raw())
		if kind == html.ErrorToken {
			if z.Err() != io.EOF || consumed != body.Len() {
				return errors.New("registration custom layout has an incomplete SMS document")
			}
			break
		}
		consumed += len(raw)
		restored := false
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			token := z.Token()
			for i, attr := range token.Attr {
				if token.Data != "a" || attr.Key != "href" {
					continue
				}
				original, ok := originals[attr.Val]
				if !ok {
					continue
				}
				if seen[attr.Val] {
					return errors.New("registration custom layout duplicates or moves an SMS channel")
				}
				seen[attr.Val] = true
				token.Attr[i].Val, restored = original, true
			}
			if restored {
				if _, err := output.Write([]byte(token.String())); err != nil {
					return err
				}
			}
		}
		if !restored {
			if _, err := output.Write([]byte(raw)); err != nil {
				return err
			}
		}
	}
	if len(seen) != len(originals) {
		return errors.New("registration custom layout lost or leaked an SMS channel binding")
	}
	_, err := w.Write(output.Bytes())
	return err
}

func RenderRegistration(w io.Writer, source RegistrationView) error {
	view := cloneRegistrationView(source)
	if registrationActivationTerminal(view.Outcome) {
		if err := validateRegistrationActivation(view); err != nil {
			return err
		}
		return renderRegistrationActivation(w, view)
	}
	if view.Activation != nil {
		return errors.New("activation display is forbidden on non-activation outcomes")
	}
	safeOnly, editable, created := registrationSafeOnly(view.Outcome), registrationEditable(view.Outcome), view.Outcome == RegistrationCreated
	if !safeOnly && !editable && !created {
		return errors.New("registration outcome is unknown")
	}
	if view.Outcome != RegistrationForm {
		if err := registrationRequired(view.Message); err != nil {
			return err
		}
	}
	if safeOnly {
		view = RegistrationView{PageContext: view.PageContext, Outcome: view.Outcome, Message: view.Message, ReturnLinks: view.ReturnLinks}
	}
	if err := registrationText(view.Message, view.Remark); err != nil {
		return err
	}
	if len(view.ReturnLinks) == 0 {
		return errors.New("registration has no native return navigation")
	}
	seen := make(map[string]bool)
	activeReturn := false
	for _, link := range view.ReturnLinks {
		if seen[link.Key] {
			return errors.New("registration return key is duplicated")
		}
		seen[link.Key] = true
		if err := validateRegistrationLink(link, view, false); err != nil {
			return err
		}
		activeReturn = activeReturn || link.URL != ""
	}
	if !activeReturn {
		return errors.New("registration has no active native return navigation")
	}
	var channels []registrationSMSChannelDisplay
	if !safeOnly {
		if len(view.Mode) != 1 || view.Mode[0] < '0' || view.Mode[0] > '5' || view.Mode == "2" {
			return errors.New("registration mode is unsupported or closed")
		}
		if created {
			if view.Form != nil || view.SMS != nil || view.Receipt == nil {
				return errors.New("registration success cannot contain retry forms")
			}
			r := view.Receipt
			if err := registrationRequired(r.Username, r.UserID, r.Email, r.MailMessage); err != nil {
				return err
			}
			id, err := strconv.ParseInt(r.UserID, 10, 64)
			if err != nil || id < 1 || strconv.FormatInt(id, 10) != r.UserID || r.ActivationRequired != (view.Mode == "5") {
				return errors.New("registration receipt has an unconfirmed identity or activation state")
			}
			if r.ActivationRequired {
				if r.Continue != nil {
					return errors.New("registration email activation cannot imply immediate login")
				}
			} else if r.Continue == nil {
				return errors.New("registration success has no real continuation")
			} else if err := validateRegistrationLink(*r.Continue, view, true); err != nil {
				return err
			}
		} else {
			if view.Receipt != nil {
				return errors.New("registration form cannot claim an account write receipt")
			}
			manual := !view.SMSOverride && (view.Mode == "0" || view.Mode == "3" || view.Mode == "4" || view.Mode == "5")
			sms := view.SMSOverride || view.Mode == "1" || view.Mode == "3"
			if manual != (view.Form != nil) || sms != (view.SMS != nil) {
				return errors.New("registration methods disagree with selected mode and SMS override")
			}
			if manual {
				if err := validateRegistrationForm(view.Form, view); err != nil {
					return err
				}
			}
			if sms {
				var err error
				channels, err = validateRegistrationSMS(view.SMS, view)
				if err != nil {
					return err
				}
			}
		}
	}
	labels := registrationLabelsFor(view.Lang)
	view.Stylesheets = append(view.Stylesheets, RegistrationStylesheetPath+"?v="+RegistrationStylesheetVersion)
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	layout, err := newPageLayout(view.PageContext, labels["Title"])
	if err != nil {
		return err
	}
	if view.Outcome == RegistrationReviewRequired {
		layout.HasAccountNavigation = true
		layout.RegisterURL, layout.RegistrationPendingReason = "", view.Message
		if view.Navigation == nil {
			layout.LoginURL = LoginPath + "?" + url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}.Encode()
		}
	}
	data := registrationTemplateData{RegistrationView: view, Layout: layout, Labels: labels, Interactive: editable, Created: created, SafeOnly: safeOnly, SMSChannels: channels}
	return renderRegistrationLayout(w, data)
}

func ValidateRegistrationView(view RegistrationView) error {
	return RenderRegistration(io.Discard, view)
}

func registrationActivationTerminal(outcome RegistrationOutcome) bool {
	return outcome == RegistrationActivationSucceeded || outcome == RegistrationActivationFailed
}

func validateRegistrationActivation(view RegistrationView) error {
	if view.Activation == nil || view.Form != nil || view.SMS != nil || view.Receipt != nil ||
		view.Message != "" || view.Remark != "" || len(view.ReturnLinks) != 0 || view.SID != "" {
		return errors.New("activation terminal has missing display or creation/private/retry state")
	}
	siteID, err := strconv.ParseInt(view.SiteID, 10, 64)
	if err != nil || siteID <= 0 || strconv.FormatInt(siteID, 10) != view.SiteID {
		return errors.New("activation terminal has no actual selected site")
	}
	a := view.Activation
	if view.Outcome == RegistrationActivationSucceeded {
		if err := registrationText(a.Nickname); err != nil {
			return err
		}
		id, err := strconv.ParseInt(a.UserID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != a.UserID {
			return errors.New("activation success lacks a positive actual user ID")
		}
	} else if a.Nickname != "" || a.UserID != "" {
		return errors.New("activation failure cannot expose an account identity")
	}
	if err := validateRegistrationLink(a.Login, view, true); err != nil {
		return err
	}
	u, _ := url.Parse(a.Login.URL)
	query, _ := url.ParseQuery(u.RawQuery)
	if a.Login.Key != "login" || a.Login.Label != "\u70b9\u51fb\u6b64\u767b\u5f55" || u.Path != LoginPath || len(query) != 1 {
		return errors.New("activation terminal requires the original same-site login capability")
	}
	return nil
}

func renderRegistrationActivation(w io.Writer, view RegistrationView) error {
	labels := registrationLabelsFor(view.Lang)
	view.Stylesheets = append(view.Stylesheets, RegistrationStylesheetPath+"?v="+RegistrationStylesheetVersion)
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	layout, err := newPageLayout(view.PageContext, labels["Title"])
	if err != nil {
		return err
	}
	// Shared fallback chrome adds empty SID query keys. Activation remains a
	// cookie-only terminal; discard only those empty keys, never credentials.
	for _, target := range []*string{&layout.HomeURL, &layout.RegisterURL, &layout.SearchURL, &layout.LoginURL, &layout.MyFileURL, &layout.LogoutURL} {
		if *target == "" {
			continue
		}
		u, err := url.Parse(*target)
		if err != nil {
			return err
		}
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return err
		}
		for name, values := range query {
			if strings.EqualFold(name, "sid") {
				for _, value := range values {
					if value != "" {
						return errors.New("activation shell cannot expose SID credentials")
					}
				}
				delete(query, name)
			}
		}
		u.RawQuery = query.Encode()
		*target = u.String()
	}
	data := registrationTemplateData{RegistrationView: view, Layout: layout, Labels: labels,
		ActivationTerminal: true, ActivationSucceeded: view.Outcome == RegistrationActivationSucceeded}
	return renderRegistrationLayout(w, data)
}
