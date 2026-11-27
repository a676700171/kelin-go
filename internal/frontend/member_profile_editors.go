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

var memberEditorPaths = map[MemberProfileEditorKind]string{
	MemberEditorPassword: "/bbs/modifypw.html", MemberEditorNickname: "/bbs/modifynick.html",
	MemberEditorAvatar: "/bbs/modifyhead.html", MemberEditorSignature: "/bbs/modifyremark.html",
	MemberEditorCard: "/bbs/modifycard.html", MemberEditorFriends: "/bbs/modifyuserfriends.html",
	MemberEditorDevice: "/wapstyle/mobileua.html",
}
var memberEditorOrder = []MemberProfileEditorKind{MemberEditorPassword, MemberEditorNickname, MemberEditorAvatar, MemberEditorSignature, MemberEditorCard, MemberEditorFriends, MemberEditorDevice}

func MemberProfileEditorPath(kind MemberProfileEditorKind) (string, error) {
	path, ok := memberEditorPaths[kind]
	if !ok {
		return "", errors.New("unknown member profile editor")
	}
	return path, nil
}

//go:embed assets/member-profile-editors.css
var memberEditorAssets embed.FS
var memberEditorTemplate = template.Must(template.New("member-profile-editors.html").Funcs(template.FuncMap{"editorMod": func(value, divisor int) int { return value % divisor }}).ParseFS(files, "templates/layout.html", "templates/member-profile-editors.html"))

type memberEditorAvatarData struct {
	Current                    template.HTML
	SystemIndex                int
	SystemImageURL, HTTPPrefix string
	Male, Female               BookListLink
	Previous, Next             *BookListLink
}
type memberEditorTemplateData struct {
	Layout                                                   pageLayout
	Kind                                                     MemberProfileEditorKind
	Title, Subtitle, Message, ErrorText, Submit              string
	Text, HiddenFirst, Card, Password, Nickname, FriendsText bool
	Form                                                     *MemberProfileEditorForm
	Hidden                                                   []NativeHiddenField
	Fields                                                   []memberEditorField
	Avatar                                                   *memberEditorAvatarData
	Device                                                   *memberEditorDeviceTemplateData
	Directory                                                BookListLink
	SourceReturn, WAP2Editor                                 *BookListLink
	TextTail                                                 []MemberProfileViewTailPart
	PasswordPrompt                                           *MemberPasswordPrompt
	PasswordLabels                                           memberPasswordLabels
}

func memberEditorTitle(kind MemberProfileEditorKind, lang string) (string, string) {
	titles := map[MemberProfileEditorKind][2]string{
		MemberEditorPassword:  {"\u4fee\u6539\u6211\u7684\u5bc6\u7801", "Change My Password"},
		MemberEditorNickname:  {"\u4fee\u6539\u6211\u7684\u6635\u79f0", "Change My NickName"},
		MemberEditorAvatar:    {"\u4fee\u6539\u6211\u7684\u5934\u50cf", "Change My Avatar"},
		MemberEditorSignature: {"\u4fee\u6539\u8be6\u7ec6\u8d44\u6599", "Modify Details"},
		MemberEditorCard:      {"\u4fee\u6539\u6211\u7684\u540d\u7247", "Change My Card"},
		MemberEditorFriends:   {"\u4fee\u6539\u4ea4\u53cb\u8d44\u6599", "Change My Card"},
		MemberEditorDevice:    {"\u624b\u673a\u578b\u53f7\u9009\u62e9", "Select phone model"},
	}
	v := titles[kind]
	title, subtitle := v[0], v[0]
	if lang != "0" && lang != "1" {
		title = v[1]
		if kind == MemberEditorDevice {
			subtitle = v[1]
		}
	}
	if kind == MemberEditorSignature {
		subtitle = "\u4fee\u6539\u6211\u7684\u8d44\u6599"
	}
	return title, subtitle
}

func memberEditorLink(link BookListLink, page PageContext, paths ...string) error {
	if err := profileViewText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	if err := profileViewBackURL(link.URL, page, 0); err != nil {
		return err
	}
	u, _ := url.Parse(link.URL)
	for _, path := range paths {
		if u.Path == path {
			return nil
		}
	}
	return errors.New("member editor capability has a different native target")
}

func memberEditorHidden(fields []NativeHiddenField, page PageContext, extra map[string]string, order []string, csrf bool) ([]NativeHiddenField, error) {
	required := map[string]string{"siteid": page.SiteID, "classid": page.ClassID, "sid": page.SID}
	for key, value := range extra {
		required[key] = value
	}
	values := map[string]string{}
	for _, field := range fields {
		if _, ok := values[field.Name]; ok {
			return nil, errors.New("member editor duplicates hidden context")
		}
		value, bound := required[field.Name]
		if !bound && (!csrf || field.Name != "csrf") {
			return nil, errors.New("member editor carries unknown hidden context")
		}
		if err := profileViewText(field.Value); err != nil {
			return nil, err
		}
		if bound && field.Value != value {
			return nil, errors.New("member editor hidden context differs from admission")
		}
		if field.Name == "csrf" && strings.TrimSpace(field.Value) == "" {
			return nil, errors.New("member editor CSRF is missing")
		}
		values[field.Name] = field.Value
	}
	if csrf {
		order = append(append([]string(nil), order...), "csrf")
	}
	if len(values) != len(order) {
		return nil, errors.New("member editor hidden context is incomplete")
	}
	result := make([]NativeHiddenField, 0, len(order))
	for _, key := range order {
		value, ok := values[key]
		if !ok {
			return nil, errors.New("member editor hidden context is incomplete")
		}
		result = append(result, NativeHiddenField{Name: key, Value: value})
	}
	return result, nil
}

func memberEditorFeedback(kind MemberProfileEditorKind, outcome MemberProfileEditorOutcome, source MemberProfileEditorFeedback) (string, error) {
	if err := profileViewText(source.ErrorText); err != nil {
		return "", err
	}
	if outcome == MemberEditorUpdated || outcome == MemberEditorAdded {
		if source.Code != "" || source.ErrorText != "" {
			return "", errors.New("member editor success contradicts feedback")
		}
		if kind == MemberEditorPassword {
			return "\u66f4\u65b0\u6210\u529f\uff01\u8bf7\u8fd4\u56de\u91cd\u65b0\u767b\u5f55\uff01", nil
		}
		if outcome == MemberEditorAdded {
			if kind == MemberEditorCard {
				return "\u65b0\u589e\u6210\u529f\uff01", nil
			}
			if kind == MemberEditorFriends {
				return "\u4fdd\u5b58\u6210\u529f\uff01", nil
			}
			return "", errors.New("member editor has no original add operation")
		}
		return "\u66f4\u65b0\u6210\u529f\uff01", nil
	}
	if outcome == MemberEditorForm && (source.Code != "" || source.ErrorText != "") {
		return "", errors.New("unsubmitted editor has feedback")
	}
	if source.Code == "" {
		return "", nil
	}
	if outcome != MemberEditorInvalid {
		return "", errors.New("member editor feedback contradicts outcome")
	}
	switch source.Code {
	case "NULL":
		if kind == MemberEditorPassword || kind == MemberEditorNickname || kind == MemberEditorAvatar {
			return "\u4e0d\u80fd\u4e3a\u7a7a\uff01", nil
		}
	case "OLDERR":
		if kind == MemberEditorPassword {
			return "\u539f\u5bc6\u7801\u9519\u8bef\uff01", nil
		}
	case "TWOERR":
		if kind == MemberEditorPassword {
			return "\u539f\u5bc6\u7801\u548c\u65e7\u5bc6\u7801\u4e0d\u4e00\u6837\uff01", nil
		}
	case "HASEXIST":
		if kind == MemberEditorNickname {
			return "\u672c\u7f51\u7ad9\u4e2d\u6b64\u6635\u79f0\u5df2\u5b58\u5728\uff01", nil
		}
	}
	return "", errors.New("member editor feedback code is unknown")
}

func memberEditorTail(source *MemberProfileViewTextTail, page PageContext, path string) ([]MemberProfileViewTailPart, error) {
	if source == nil {
		return nil, errors.New("member editor lacks original text tail projection")
	}
	parts := append([]MemberProfileViewTailPart(nil), source.Parts...)
	seen := map[string]bool{}
	for i := range parts {
		part := &parts[i]
		if err := profileViewText(part.Text); err != nil {
			return nil, err
		}
		if part.Link == nil {
			if part.Break && part.Text != "" || !part.Break && part.Text == "" {
				return nil, errors.New("member editor text tail is ambiguous")
			}
			continue
		}
		if part.Text != "" || part.Break || seen[part.Link.Key] {
			return nil, errors.New("member editor text tail is ambiguous or duplicated")
		}
		link := *part.Link
		seen[link.Key] = true
		paths := []string{}
		switch link.Key {
		case "mode-1", "mode-2", "mode-3", "lang-0", "lang-1", "lang-2":
			paths = []string{path}
		case "choose-skin":
			paths = []string{"/wapstyle/skin.html"}
		case "choose-language":
			paths = []string{"/wapstyle/lang.html"}
		case "admin":
			paths = []string{"/admin/login.html", "/admin/loginwap.html", "/admin/menu.html", "/admin/wapmenu.html"}
		default:
			return nil, errors.New("member editor tail capability is unknown")
		}
		if err := memberEditorLink(link, page, paths...); err != nil {
			return nil, err
		}
		part.Link = &link
	}
	return parts, nil
}

func memberEditorAvatar(form *MemberProfileAvatarEditor, page PageContext) (*memberEditorAvatarData, error) {
	if form.SystemIndex < 1 || form.SystemIndex > 64 {
		return nil, errors.New("member editor system avatar index is unresolved")
	}
	if err := profileViewText(form.HTTPPrefix, form.SystemImageURL); err != nil {
		return nil, err
	}
	// The original B input stays empty. Current avatar is only an approved image
	// fragment; never concatenate a stored URL into executable HTML.
	current, err := RenderBookViewContent(&form.CurrentAvatar)
	if err != nil {
		return nil, err
	}
	if form.SystemImageURL != "/bbs/head/"+strconv.Itoa(form.SystemIndex)+".gif" {
		return nil, errors.New("member editor system avatar differs from actual index")
	}
	for _, link := range []BookListLink{form.Male, form.Female} {
		if link.URL == "" {
			return nil, errors.New("member editor system avatar capability is missing")
		}
		if err := memberEditorLink(link, page, memberEditorPaths[MemberEditorAvatar]); err != nil {
			return nil, err
		}
	}
	if form.Male.Key != "male" || form.Female.Key != "female" {
		return nil, errors.New("member editor system avatar capabilities have different purposes")
	}
	for _, item := range []struct {
		link     *BookListLink
		required bool
		key      string
		index    int
	}{
		{form.Previous, form.SystemIndex > 1 && form.SystemIndex < 64, "previous", form.SystemIndex - 1},
		{form.Next, form.SystemIndex < 63, "next", form.SystemIndex + 1},
	} {
		if (item.link != nil) != item.required {
			return nil, errors.New("member editor avatar previous/next differs from original condition")
		}
		if item.link != nil {
			if item.link.Key != item.key || item.link.URL == "" {
				return nil, errors.New("member editor avatar navigation missing")
			}
			if err := memberEditorLink(*item.link, page, memberEditorPaths[MemberEditorAvatar]); err != nil {
				return nil, err
			}
			u, _ := url.Parse(item.link.URL)
			if u.Query().Get("sysimg") != strconv.Itoa(item.index) {
				return nil, errors.New("member editor avatar navigation changes actual index")
			}
		}
	}
	for _, item := range []struct {
		link  BookListLink
		index string
	}{{form.Male, "1"}, {form.Female, "63"}} {
		u, _ := url.Parse(item.link.URL)
		if u.Query().Get("sysimg") != item.index {
			return nil, errors.New("member editor avatar selector changes original index")
		}
	}
	return &memberEditorAvatarData{Current: current, SystemIndex: form.SystemIndex, SystemImageURL: form.SystemImageURL, HTTPPrefix: form.HTTPPrefix, Male: form.Male, Female: form.Female, Previous: form.Previous, Next: form.Next}, nil
}

func memberEditorPrepareForm(source MemberProfileEditorView, data *memberEditorTemplateData) error {
	form := source.Form
	if form == nil {
		return errors.New("member editor lacks actual admitted form")
	}
	count := 0
	for _, present := range []bool{form.Password != nil, form.Nickname != nil, form.Avatar != nil, form.Signature != nil, form.Card != nil, form.Friends != nil} {
		if present {
			count++
		}
	}
	match := source.Kind == MemberEditorPassword && form.Password != nil || source.Kind == MemberEditorNickname && form.Nickname != nil || source.Kind == MemberEditorAvatar && form.Avatar != nil || source.Kind == MemberEditorSignature && form.Signature != nil || source.Kind == MemberEditorCard && form.Card != nil || source.Kind == MemberEditorFriends && form.Friends != nil
	if count != 1 || !match || form.ActionURL != memberEditorPaths[source.Kind] {
		return errors.New("member editor form payload or target differs from family")
	}
	extra := map[string]string{"action": "gomod"}
	order := []string{"action", "siteid", "classid", "sid"}
	if form.Nickname != nil {
		if form.Nickname.MaxCharacters < 1 {
			return errors.New("member editor nickname configured limit is unresolved")
		}
		if err := profileViewBackURL(form.Nickname.BackURL, source.PageContext, 0); err != nil {
			return err
		}
		extra["backurl"] = form.Nickname.BackURL
		order = append(order, "backurl")
		if source.SourceReturn == nil || source.SourceReturn.Key != "source" || source.SourceReturn.URL != form.Nickname.BackURL {
			return errors.New("member editor nickname lacks original source return")
		}
		if err := memberEditorLink(*source.SourceReturn, source.PageContext, strings.Split(form.Nickname.BackURL, "?")[0]); err != nil {
			return err
		}
		copy := *source.SourceReturn
		copy.Label = "\u8fd4\u56de\u6e90\u6765\u9875"
		data.SourceReturn = &copy
	}
	if form.Signature != nil && form.Signature.MaxCharacters < 0 {
		return errors.New("member editor signature configured limit is unresolved")
	}
	if form.Avatar != nil {
		var err error
		data.Avatar, err = memberEditorAvatar(form.Avatar, source.PageContext)
		if err != nil {
			return err
		}
		extra["sysimg"] = strconv.Itoa(form.Avatar.SystemIndex)
		order = []string{"action", "siteid", "classid", "sysimg", "sid"}
	}
	hidden, err := memberEditorHidden(form.HiddenFields, source.PageContext, extra, order, true)
	if err != nil {
		return err
	}
	data.Form = form
	data.Hidden = hidden
	data.Fields = memberEditorFields(source.Kind, form, data.Text)
	for _, field := range data.Fields {
		if err := profileViewText(field.Value); err != nil {
			return err
		}
		for _, option := range field.Options {
			if err := profileViewText(option.Value, option.Label); err != nil {
				return err
			}
		}
	}
	return nil
}

func RenderMemberProfileEditor(w io.Writer, source MemberProfileEditorView) error {
	path, err := MemberProfileEditorPath(source.Kind)
	if err != nil {
		return err
	}
	page := ClonePageContext(source.PageContext)
	if page.Navigation == nil {
		return errors.New("member editor requires confirmed navigation")
	}
	if err := profileViewText(page.SiteID, page.ClassID, page.SID, page.SiteName, page.Lang); err != nil {
		return err
	}
	if source.Variant != MemberProfileViewHTML && source.Variant != MemberProfileViewText {
		return errors.New("member editor original variant is unresolved")
	}
	title, subtitle := memberEditorTitle(source.Kind, page.Lang)
	data := memberEditorTemplateData{Kind: source.Kind, Title: title, Subtitle: subtitle, Text: source.Variant == MemberProfileViewText, Directory: source.Directory, Submit: "\u4fee \u6539", HiddenFirst: source.Kind == MemberEditorPassword || source.Kind == MemberEditorNickname, Card: source.Kind == MemberEditorCard, Password: source.Kind == MemberEditorPassword, Nickname: source.Kind == MemberEditorNickname}
	custom := source.CustomLayout
	switch source.Outcome {
	case MemberEditorForm, MemberEditorUpdated, MemberEditorAdded, MemberEditorInvalid:
		data.Message, err = memberEditorFeedback(source.Kind, source.Outcome, source.Feedback)
		if err != nil {
			return err
		}
		data.ErrorText = source.Feedback.ErrorText
		if source.Outcome == MemberEditorInvalid && data.Message == "" && data.ErrorText == "" {
			return errors.New("member editor invalid result lacks safe feedback")
		}
		if source.Kind == MemberEditorDevice {
			if source.Outcome != MemberEditorForm || source.Form != nil || source.Receipt != nil || source.Identity != nil {
				return errors.New("device listing cannot impersonate a profile write")
			}
			data.Device, err = memberEditorPrepareDevice(source)
			if err != nil {
				return err
			}
		} else {
			if source.Device != nil || source.Identity == nil {
				return errors.New("member editor lacks admitted identity or mixes device data")
			}
			id, parseErr := strconv.ParseInt(source.Identity.UserID, 10, 64)
			if parseErr != nil || id < 1 || strconv.FormatInt(id, 10) != source.Identity.UserID {
				return errors.New("member editor identity is invalid")
			}
			if err := profileViewText(source.Identity.UserID, source.Identity.Username, source.Identity.Nickname); err != nil {
				return err
			}
			if source.Outcome == MemberEditorUpdated || source.Outcome == MemberEditorAdded {
				r := source.Receipt
				if r == nil || r.Kind != source.Kind || r.UserID != source.Identity.UserID || !r.Committed || !r.ReadBackVerified || source.Kind == MemberEditorPassword && !r.PasswordSessionsInvalidated {
					return errors.New("member editor success requires real committed owner receipt")
				}
			} else if source.Receipt != nil {
				return errors.New("member editor has an unconfirmed write receipt")
			}
			if source.Kind == MemberEditorFriends && data.Text {
				if source.Form != nil || source.WAP2Editor == nil || source.WAP2Editor.Key != "wap2-editor" || source.WAP2Editor.URL == "" {
					return errors.New("original friends text variant is only a WAP2 entry")
				}
				if err := memberEditorLink(*source.WAP2Editor, page, path); err != nil {
					return err
				}
				copy := *source.WAP2Editor
				copy.Label = "\u8fdb\u5165WAP2.0\u754c\u9762\u8bbe\u7f6e"
				if page.Lang != "0" && page.Lang != "1" {
					copy.Label = "wap2.0 config"
				}
				data.WAP2Editor = &copy
				data.FriendsText = true
			} else {
				if page.Navigation.State != NativeAccountMember {
					return errors.New("member editor form lacks actual member admission")
				}
				if err := memberEditorPrepareForm(source, &data); err != nil {
					return err
				}
			}
		}
	case MemberEditorPasswordRequired, MemberEditorPasswordRejected:
		if source.Form != nil || source.Device != nil || source.Identity != nil || source.Receipt != nil || source.Feedback != (MemberProfileEditorFeedback{}) {
			return errors.New("password-gated editor leaks admitted payload")
		}
		if source.Kind == MemberEditorDevice {
			return errors.New("device listing has no profile password gate")
		}
		custom = nil
		prompt := cloneMemberPasswordPrompt(source.PasswordPrompt)
		if err := validateMemberPasswordPrompt(prompt, page, path); err != nil {
			return err
		}
		if err := memberProfileHidden(prompt.HiddenFields, page, ""); err != nil {
			return err
		}
		data.PasswordPrompt = prompt
		data.PasswordLabels = memberPasswordLabelsFor(page.Lang)
		title = data.PasswordLabels.Title
		data.Message = data.PasswordLabels.Required
		if source.Outcome == MemberEditorPasswordRejected {
			data.Message = data.PasswordLabels.Rejected
		}
	case MemberEditorDenied, MemberEditorPending:
		if source.Form != nil || source.Device != nil || source.Identity != nil || source.Receipt != nil || source.PasswordPrompt != nil || source.Feedback != (MemberProfileEditorFeedback{}) {
			return errors.New("unavailable editor leaks admitted payload")
		}
		custom = nil
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		data.Message = "\u6ca1\u6709\u6743\u9650\u4fee\u6539\u6b64\u8d44\u6599\u3002"
		if source.Outcome == MemberEditorPending {
			data.Message = "\u8d44\u6599\u7f16\u8f91\u670d\u52a1\u5c1a\u672a\u5c31\u7eea\u3002"
		}
	default:
		return errors.New("member editor outcome is unknown")
	}
	if data.Device == nil {
		if data.Directory.Key != "directory" || data.Directory.URL == "" {
			return errors.New("member editor lacks active directory return")
		}
		if err := memberEditorLink(data.Directory, page, MemberProfileDirectoryPath); err != nil {
			return err
		}
		data.Directory.Label = "\u8fd4\u56de\u4e0a\u7ea7"
		if page.Lang != "0" && page.Lang != "1" {
			data.Directory.Label = "Back to set"
		}
	}
	if data.Text && (data.Form != nil || data.Device != nil || data.FriendsText) {
		data.TextTail, err = memberEditorTail(source.TextTail, page, path)
		if err != nil {
			return err
		}
	}
	if source.Kind == MemberEditorFriends {
		data.Submit = "\u66f4\u65b0\u4fdd\u5b58"
	}
	if data.Text && page.Lang != "0" && page.Lang != "1" {
		data.Submit = "Update"
	} else if data.Text {
		data.Submit = "\u4fee\u6539"
	}
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return errors.New("member editor CSS carries member SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberProfileEditorsStylesheetPath+"?v="+MemberProfileEditorsStylesheetVersion)
	data.Layout, err = newPageLayout(page, title)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberEditorTemplate, "member-profile-editors.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberProfileEditorView(source MemberProfileEditorView) error {
	return RenderMemberProfileEditor(io.Discard, source)
}
