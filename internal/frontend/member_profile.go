package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

const MemberProfileStylesheetVersion = "20261117-member-profile-original-v2"

//go:embed assets/member-profile.css
var memberProfileAssets embed.FS

var memberProfileTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member-profile.html"))

var memberProfileItemPaths = map[string]string{
	"password": "/bbs/modifypw.html", "nickname": "/bbs/modifynick.html",
	"avatar": "/bbs/modifyhead.html", "signature": "/bbs/modifyremark.html",
	"details": MemberProfileDetailsPath, "card": "/bbs/modifycard.html",
	"friends": "/bbs/modifyuserfriends.html", "device": "/wapstyle/mobileua.html",
}

var memberProfileItemOrder = []string{"password", "nickname", "avatar", "signature", "details", "card", "friends", "device"}

type memberProfileField struct {
	Name, Label, Value string
	MaxLength          int
	Options            []memberProfileOption
}

type memberProfileOption struct {
	Value, Label string
	Selected     bool
}

type memberProfileTemplateData struct {
	Layout                           pageLayout
	Labels                           map[string]string
	Directory, Interactive, Password bool
	Outcome                          MemberProfileOutcome
	Items                            []BookListLink
	OwnProfile                       *BookListLink
	Returns                          []BookListLink
	Identity                         *MemberProfileIdentity
	Form                             *MemberProfileDetailsForm
	Fields                           []memberProfileField
	Errors                           []string
	PasswordPrompt                   *MemberPasswordPrompt
	PasswordLabels                   memberPasswordLabels
	PasswordMessage                  string
	OutcomeMessage                   string
	DeviceDescription                template.HTML
}

func memberProfileLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	texts := map[string][3]string{
		"Directory":   {"\u4fee\u6539\u6211\u7684\u8d44\u6599", "\u4fee\u6539\u6211\u7684\u8cc7\u6599", "Modify my information"},
		"Details":     {"\u4fee\u6539\u8be6\u7ec6\u8d44\u6599", "\u4fee\u6539\u8be6\u7ec6\u8d44\u6599", "Modify Details"},
		"Username":    {"\u7528\u6237\u540d", "\u7528\u6236\u540d", "Username"},
		"ID":          {"\u7528\u6237ID", "\u7528\u6236ID", "User ID"},
		"Nickname":    {"\u6635\u79f0", "\u66b1\u7a31", "Nickname"},
		"sex":         {"\u6027\u522b", "\u6027\u5225", "Sex"},
		"Male":        {"1_\u7537", "1_\u7537", "1_Male"},
		"Female":      {"0_\u5973", "0_\u5973", "0_Female"},
		"age":         {"\u5e74\u9f84", "\u5e74\u9f61", "Age"},
		"shenggao":    {"\u8eab\u9ad8", "\u8eab\u9ad8", "Height"},
		"tizhong":     {"\u4f53\u91cd", "\u9ad4\u91cd", "Weight"},
		"xingzuo":     {"\u661f\u5ea7", "\u661f\u5ea7", "Constellation"},
		"aihao":       {"\u7231\u597d", "\u611b\u597d", "Hobbies"},
		"fenfuo":      {"\u5a5a\u5426", "\u5a5a\u5426", "Marital status"},
		"zhiye":       {"\u804c\u52a1", "\u8077\u52d9", "Occupation"},
		"city":        {"\u57ce\u5e02", "\u57ce\u5e02", "City"},
		"mobile":      {"\u624b\u673a\u53f7\u7801", "\u624b\u6a5f\u865f\u78bc", "Mobile number"},
		"qq":          {"QQ\u53f7\u7801", "QQ\u865f\u78bc", "QQ number"},
		"email":       {"EMAIL", "EMAIL", "EMAIL"},
		"remark":      {"\u4e2a\u6027\u7b7e\u540d", "\u500b\u6027\u7c3d\u540d", "Signature"},
		"Submit":      {"\u4fee\u6539", "\u4fee\u6539", "Update"},
		"OK":          {"\u66f4\u65b0\u6210\u529f\uff01", "\u66f4\u65b0\u6210\u529f\uff01", "Updated successfully!"},
		"INVALID":     {"\u8d44\u6599\u672a\u66f4\u65b0\uff0c\u8bf7\u68c0\u67e5\u8f93\u5165\u3002", "\u8cc7\u6599\u672a\u66f4\u65b0\uff0c\u8acb\u6aa2\u67e5\u8f38\u5165\u3002", "Profile was not updated. Check the input."},
		"DENIED":      {"\u6ca1\u6709\u6743\u9650\u4fee\u6539\u6b64\u8d44\u6599\u3002", "\u6c92\u6709\u6b0a\u9650\u4fee\u6539\u6b64\u8cc7\u6599\u3002", "This profile cannot be edited with the current authorization."},
		"PENDING":     {"\u8d44\u6599\u670d\u52a1\u5c1a\u672a\u5c31\u7eea\u3002", "\u8cc7\u6599\u670d\u52d9\u5c1a\u672a\u5c31\u7dd2\u3002", "The profile service is not ready."},
		"required":    {"\u4e0d\u80fd\u4e3a\u7a7a", "\u4e0d\u80fd\u70ba\u7a7a", "Required"},
		"integer":     {"\u8bf7\u8f93\u5165\u6709\u6548\u6574\u6570", "\u8acb\u8f38\u5165\u6709\u6548\u6574\u6578", "Enter a valid integer"},
		"invalid":     {"\u8f93\u5165\u65e0\u6548", "\u8f38\u5165\u7121\u6548", "Invalid input"},
		"unavailable": {"\u6682\u4e0d\u53ef\u66f4\u65b0", "\u66ab\u4e0d\u53ef\u66f4\u65b0", "Cannot update this field"},
	}
	labels := make(map[string]string, len(texts))
	for key, values := range texts {
		labels[key] = values[index]
	}
	return labels
}

func memberProfileText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("member profile contains invalid display text")
		}
	}
	return nil
}

func memberProfileLink(link BookListLink, page PageContext, path string) error {
	if err := memberProfileText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	native, err := NativePageURL(link.URL)
	if err != nil {
		return err
	}
	u, err := url.Parse(native)
	if err != nil || u.Path != path || u.Fragment != "" || u.ForceQuery {
		return ErrNonNativeURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != page.SiteID {
		return errors.New("profile link site binding is invalid")
	}
	for key, values := range query {
		if len(values) != 1 {
			return errors.New("profile link duplicates its context")
		}
		switch key {
		case "siteid":
		case "classid":
			if values[0] != page.ClassID {
				return errors.New("profile link class binding is invalid")
			}
		case "touserid":
			if link.Key != "own-profile" {
				return errors.New("profile navigation cannot select another account")
			}
			id, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || id < 0 || strconv.FormatInt(id, 10) != values[0] {
				return errors.New("profile user target is invalid")
			}
		case "backurl":
			if link.Key != "own-profile" && link.Key != "device" {
				return errors.New("profile return context is unexpected")
			}
			back := BookListLink{Key: "directory", Label: "return", URL: values[0]}
			if err := memberProfileLink(back, page, MemberProfileDirectoryPath); err != nil {
				return err
			}
		case "sid":
			if link.Key != "nickname" && link.Key != "avatar" && link.Key != "signature" && link.Key != "details" && link.Key != "card" && link.Key != "friends" {
				return errors.New("profile public link carries member SID")
			}
			if page.Navigation == nil || page.Navigation.State != NativeAccountMember || page.SID == "" || values[0] != page.SID {
				return errors.New("profile member navigation differs from confirmed SID")
			}
		default:
			return errors.New("profile public link contains private or unknown context")
		}
	}
	if link.Key == "own-profile" && len(query["touserid"]) != 1 {
		return errors.New("own profile target is missing")
	}
	return nil
}

func memberProfileHidden(fields []NativeHiddenField, page PageContext, action string) error {
	required := map[string]string{"siteid": page.SiteID, "classid": page.ClassID, "sid": page.SID}
	if action != "" {
		required["action"] = action
	}
	seen := map[string]bool{}
	for _, field := range fields {
		value, bound := required[field.Name]
		if seen[field.Name] || !bound && field.Name != "csrf" {
			return errors.New("profile hidden context is duplicated or unknown")
		}
		if err := memberProfileText(field.Value); err != nil {
			return err
		}
		if bound && field.Value != value {
			return errors.New("profile hidden context differs from service page")
		}
		if field.Name == "csrf" && strings.TrimSpace(field.Value) == "" {
			return errors.New("profile CSRF is missing")
		}
		seen[field.Name] = true
	}
	for key := range required {
		if !seen[key] {
			return errors.New("profile hidden binding is incomplete")
		}
	}
	if !seen["csrf"] {
		return errors.New("profile CSRF is missing")
	}
	return nil
}

func memberProfileFields(values MemberProfileValues, labels map[string]string) []memberProfileField {
	// The HTML original keeps the current raw value first, even for 0 or 1.
	sex := []memberProfileOption{{values.Sex, values.Sex, true}, {"1", "1_\u7537", false}, {"0", "0_\u5973", false}}
	fields := []memberProfileField{{Name: "sex", Value: values.Sex, Options: sex}}
	for _, field := range []struct{ name, value string }{
		{"age", values.Age}, {"shenggao", values.Height}, {"tizhong", values.Weight},
		{"xingzuo", values.Constellation}, {"aihao", values.Hobbies}, {"fenfuo", values.MaritalStatus},
		{"zhiye", values.Occupation}, {"city", values.City}, {"mobile", values.Mobile}, {"qq", values.QQ},
		{"email", values.Email}, {"remark", values.Remark},
	} {
		maximum := 50
		if field.name == "email" || field.name == "remark" {
			maximum = 0
		}
		fields = append(fields, memberProfileField{Name: field.name, Value: field.value, MaxLength: maximum})
	}
	originalLabels := []string{"\u6027\u522b", "\u5e74\u9f84", "\u8eab\u9ad8", "\u4f53\u91cd", "\u661f\u5ea7", "\u7231\u597d", "\u5a5a\u5426", "\u804c\u52a1", "\u57ce\u5e02", "\u624b\u673a\u53f7\u7801", "QQ\u53f7\u7801", "EMAIL", "\u4e2a\u6027\u7b7e\u540d"}
	for i := range fields {
		fields[i].Label = originalLabels[i]
	}
	return fields
}

func memberProfileLayout(source PageContext, title string) (pageLayout, error) {
	if source.Navigation == nil {
		return pageLayout{}, errors.New("profile page requires confirmed account navigation")
	}
	if err := memberProfileText(source.SiteID, source.ClassID, source.SID, source.SiteName, source.Lang); err != nil {
		return pageLayout{}, err
	}
	if err := ValidatePageContextNavigation(source); err != nil {
		return pageLayout{}, err
	}
	page := ClonePageContext(source)
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return pageLayout{}, errors.New("profile stylesheet must not carry member SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberProfileStylesheetPath+"?v="+MemberProfileStylesheetVersion)
	return newPageLayout(page, title)
}

func memberProfileExecute(w io.Writer, data memberProfileTemplateData, custom *NativePageLayout) error {
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberProfileTemplate, "member-profile.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err := io.Copy(w, &body)
	return err
}

func RenderMemberProfileDirectory(w io.Writer, source MemberProfileDirectoryView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	labels := memberProfileLabelsFor(view.Lang)
	layout, err := memberProfileLayout(view.PageContext, labels["Directory"])
	if err != nil {
		return err
	}
	if view.ReturnToMyFile.Key != "myfile" || view.ReturnToMyFile.URL == "" {
		return errors.New("profile directory requires the active myfile return")
	}
	if err := memberProfileLink(view.ReturnToMyFile, view.PageContext, MyFilePath); err != nil {
		return err
	}
	if view.ReturnToHome.Key != "home" || view.ReturnToHome.URL == "" {
		return errors.New("profile directory requires the original home return")
	}
	if err := memberProfileLink(view.ReturnToHome, view.PageContext, "/wapindex.html"); err != nil {
		return err
	}
	data := memberProfileTemplateData{Layout: layout, Labels: labels, Directory: true, Outcome: view.Outcome, OutcomeMessage: labels[string(view.Outcome)], Returns: []BookListLink{view.ReturnToMyFile, view.ReturnToHome}}
	data.Returns[0].Label, data.Returns[1].Label = "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875"
	custom := view.CustomLayout
	switch view.Outcome {
	case MemberProfileForm:
		if len(view.Items) != len(memberProfileItemOrder) {
			return errors.New("profile directory omits an original module")
		}
		for i, key := range memberProfileItemOrder {
			if view.Items[i].Key != key {
				return errors.New("profile directory order or purpose is invalid")
			}
			if key == "details" && view.Items[i].URL == "" {
				return errors.New("profile details capability is missing from its own registered batch")
			}
			if err := memberProfileLink(view.Items[i], view.PageContext, memberProfileItemPaths[key]); err != nil {
				return err
			}
		}
		if view.OwnProfile.Key != "own-profile" {
			return errors.New("profile directory omits own profile")
		}
		if err := memberProfileLink(view.OwnProfile, view.PageContext, "/bbs/userinfomore.html"); err != nil {
			return err
		}
		data.Items = append([]BookListLink(nil), view.Items...)
		originalLabels := []string{
			"01.\u4fee\u6539\u6211\u7684\u5bc6\u7801", "02.\u4fee\u6539\u6211\u7684\u6635\u79f0",
			"03.\u4fee\u6539\u6211\u7684\u5934\u50cf", "04.\u4fee\u6539\u4e2a\u6027\u7b7e\u540d",
			"05.\u4fee\u6539\u8be6\u7ec6\u8d44\u6599", "06.\u4fee\u6539\u6211\u7684\u540d\u7247",
			"07.\u4fee\u6539\u4ea4\u53cb\u8d44\u6599", "08.\u4fee\u6539\u624b\u673a\u578b\u53f7",
		}
		for i := range data.Items {
			data.Items[i].Label = originalLabels[i]
		}
		if view.DeviceDescription != nil {
			device := *view.DeviceDescription
			data.DeviceDescription, err = RenderBookViewContent(&device)
			if err != nil {
				return err
			}
		}
		own := view.OwnProfile
		own.Label = "\u6d4f\u89c8\u6211\u7684\u4e2a\u4eba\u8d44\u6599"
		data.OwnProfile = &own
	case MemberProfileDenied, MemberProfilePending:
		custom = nil
	default:
		return errors.New("unknown profile directory outcome")
	}
	return memberProfileExecute(w, data, custom)
}

func RenderMemberProfileDetails(w io.Writer, source MemberProfileDetailsView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	labels := memberProfileLabelsFor(view.Lang)
	layout, err := memberProfileLayout(view.PageContext, labels["Details"])
	if err != nil {
		return err
	}
	if len(view.ReturnLinks) != 1 {
		return errors.New("profile details returns are incomplete")
	}
	for i, target := range []struct{ key, path string }{{"directory", MemberProfileDirectoryPath}} {
		if view.ReturnLinks[i].Key != target.key || view.ReturnLinks[i].URL == "" {
			return errors.New("profile details active return purpose is invalid")
		}
		if err := memberProfileLink(view.ReturnLinks[i], view.PageContext, target.path); err != nil {
			return err
		}
	}
	data := memberProfileTemplateData{Layout: layout, Labels: labels, Outcome: view.Outcome, OutcomeMessage: labels[string(view.Outcome)], Returns: append([]BookListLink(nil), view.ReturnLinks...)}
	data.Returns[0].Label = "\u8fd4\u56de\u4e0a\u7ea7"
	if view.Lang != "0" && view.Lang != "1" {
		data.Returns[0].Label = "Back to set"
	}
	if view.Outcome == MemberProfileUpdated {
		data.OutcomeMessage = "\u66f4\u65b0\u6210\u529f\uff01"
	}
	custom := view.CustomLayout
	switch view.Outcome {
	case MemberProfileForm, MemberProfileUpdated, MemberProfileInvalid:
		if view.Identity == nil {
			return errors.New("profile details require real admitted identity")
		}
		identity := *view.Identity
		id, err := strconv.ParseInt(identity.UserID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != identity.UserID || strings.TrimSpace(identity.Username) == "" || strings.TrimSpace(identity.Nickname) == "" {
			return errors.New("profile identity is incomplete")
		}
		if err := memberProfileText(identity.UserID, identity.Username, identity.Nickname); err != nil {
			return err
		}
		data.Identity = &identity
		if view.Outcome == MemberProfileUpdated {
			if view.Receipt == nil || !view.Receipt.Committed || !view.Receipt.ReadBackVerified || view.Receipt.UserID != identity.UserID {
				return errors.New("profile success requires a committed owner read-back receipt")
			}
		} else if view.Receipt != nil {
			return errors.New("unconfirmed profile cannot contain a write receipt")
		}
		if view.Outcome == MemberProfileForm && view.Form == nil {
			return errors.New("profile form outcome lacks actual form admission")
		}
		if view.Form != nil {
			form := *view.Form
			form.HiddenFields = append([]NativeHiddenField(nil), view.Form.HiddenFields...)
			if form.ActionURL != MemberProfileDetailsPath {
				return errors.New("profile form must submit to its own native page")
			}
			if err := memberProfileHidden(form.HiddenFields, view.PageContext, "gomod"); err != nil {
				return err
			}
			fields := memberProfileFields(form.Values, labels)
			for _, field := range fields {
				if err := memberProfileText(field.Value); err != nil {
					return err
				}
			}
			data.Form, data.Fields, data.Interactive = &form, fields, true
		}
		if view.Outcome != MemberProfileInvalid && len(view.FieldErrors) != 0 {
			return errors.New("profile errors contradict its outcome")
		}
		seen := map[string]bool{}
		for _, fieldError := range view.FieldErrors {
			if labels[fieldError.Field] == "" || seen[fieldError.Field] {
				return errors.New("profile field error is unknown or duplicated")
			}
			found := false
			for _, field := range memberProfileFields(MemberProfileValues{}, labels) {
				found = found || field.Name == fieldError.Field
			}
			if !found || fieldError.Code != "required" && fieldError.Code != "integer" && fieldError.Code != "invalid" && fieldError.Code != "unavailable" {
				return errors.New("profile validation code is invalid")
			}
			seen[fieldError.Field] = true
			data.Errors = append(data.Errors, labels[fieldError.Field]+": "+labels[fieldError.Code])
		}
	case MemberProfilePasswordRequired, MemberProfilePasswordRejected:
		custom = nil
		prompt := cloneMemberPasswordPrompt(view.PasswordPrompt)
		if err := validateMemberPasswordPrompt(prompt, view.PageContext, MemberProfileDetailsPath); err != nil {
			return err
		}
		if err := memberProfileHidden(prompt.HiddenFields, view.PageContext, ""); err != nil {
			return err
		}
		data.Password, data.PasswordPrompt, data.PasswordLabels = true, prompt, memberPasswordLabelsFor(view.Lang)
		data.Layout.Title = data.PasswordLabels.Title
		data.PasswordMessage = data.PasswordLabels.Required
		if view.Outcome == MemberProfilePasswordRejected {
			data.PasswordMessage = data.PasswordLabels.Rejected
		}
	case MemberProfileDenied, MemberProfilePending:
		custom = nil
	default:
		return errors.New("unknown profile details outcome")
	}
	return memberProfileExecute(w, data, custom)
}

func ValidateMemberProfileDirectoryView(view MemberProfileDirectoryView) error {
	return RenderMemberProfileDirectory(io.Discard, view)
}
func ValidateMemberProfileDetailsView(view MemberProfileDetailsView) error {
	return RenderMemberProfileDetails(io.Discard, view)
}
