package frontend

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	MemberProfileViewPath              = "/bbs/userinfomore.html"
	MemberProfileViewStylesheetPath    = "/Template/unified/kelin-member-profile-view.css"
	MemberProfileViewStylesheetVersion = "20261117-original-profile-view-v1"
)

type MemberProfileViewOutcome string

const (
	MemberProfileViewReady    MemberProfileViewOutcome = "READY"
	MemberProfileViewDenied   MemberProfileViewOutcome = "DENIED"
	MemberProfileViewNotFound MemberProfileViewOutcome = "NOT_FOUND"
	MemberProfileViewInvalid  MemberProfileViewOutcome = "INVALID_PARAMETER"
	MemberProfileViewLocked   MemberProfileViewOutcome = "LOCKED_TARGET"
	MemberProfileViewPending  MemberProfileViewOutcome = "PENDING"
)

type MemberProfileViewVariant string

const (
	MemberProfileViewHTML MemberProfileViewVariant = "HTML"
	MemberProfileViewText MemberProfileViewVariant = "TEXT"
)

// Rich content is a Go-produced display fragment, not an ASPX-rendered page.
// Empty ordinary fields remain empty; no invented rank or avatar defaults.
type MemberProfileViewValue struct {
	Text    string
	Content *BookViewContent
}

type MemberProfileViewVisibleContacts struct{ QQ, Mobile, Email string }

// The real service decides Version35/self/manager/VIP-expiry visibility before
// projection. The renderer receives either approved values or a capability,
// never raw private values plus a role from which to infer permission.
type MemberProfileViewContactProjection struct {
	Visible *MemberProfileViewVisibleContacts
	Upgrade *BookListLink
}

type MemberProfileViewTailPart struct {
	Text  string
	Link  *BookListLink
	Break bool
}

// A non-nil empty projection means the selected original ShowLink policy
// genuinely emits nothing. Selection and the optional admin capability are
// decided by the real producer, not by visible Permissions text.
type MemberProfileViewTextTail struct{ Parts []MemberProfileViewTailPart }

type MemberProfileViewData struct {
	UserID                                    string
	Signature, Avatar, UserIDDecoration       MemberProfileViewValue
	Nickname, Level, Title, Identity, Medals  MemberProfileViewValue
	Online                                    MemberProfileViewValue
	MoneyName, Money, Experience, Permissions string
	Sex, Age, Region, LoginDuration           string
	RegisteredAt, LastActivityAt              string
	Height, Weight, Constellation, Hobbies    string
	MaritalStatus, Occupation, City, Device   string
	AccountStatus                             string
	Contacts                                  *MemberProfileViewContactProjection
}

type MemberProfileView struct {
	PageContext
	Outcome        MemberProfileViewOutcome
	Variant        MemberProfileViewVariant
	TargetUserID   string
	Data           *MemberProfileViewData
	Home           BookListLink
	UserInfoReturn *BookListLink
	TextTail       *MemberProfileViewTextTail
	CustomLayout   *NativePageLayout
}

type MemberProfileViewResult struct {
	Status      int
	View        MemberProfileView
	SetCookies  []string
	RedirectURL string
}

// This independent details reader must not call UserInfo's activity/reward or
// space-visit path. Admission, target lookup, formatter/UA/rank conversion and
// contacts policy belong to the real native service, not the page adapter.
type MemberProfileViewPageService interface {
	LoadMemberProfileViewPage(context.Context, *http.Request) (MemberProfileViewResult, error)
}

//go:embed assets/member-profile-view.css
var memberProfileViewAssets embed.FS

var memberProfileViewTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member-profile-view.html"))

type memberProfileViewRow struct {
	Key, Label string
	Value      template.HTML
	Upgrade    *BookListLink
}

type memberProfileViewTemplateData struct {
	Layout            pageLayout
	Ready, Text       bool
	Title, Message    string
	Signature, Avatar template.HTML
	Rows              []memberProfileViewRow
	Home              BookListLink
	UserInfoReturn    *BookListLink
	UserInfoTopReturn *BookListLink
	TextTail          []MemberProfileViewTailPart
}

func profileViewText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("profile view contains invalid display text")
		}
	}
	return nil
}

func profileViewValue(value MemberProfileViewValue) (template.HTML, error) {
	if err := profileViewText(value.Text); err != nil {
		return "", err
	}
	if value.Content != nil {
		if value.Text != "" {
			return "", errors.New("profile view has ambiguous text and content")
		}
		content := *value.Content
		return RenderBookViewContent(&content)
	}
	return template.HTML(template.HTMLEscapeString(value.Text)), nil
}

func profileViewBackURL(value string, page PageContext, depth int) error {
	if depth > 2 {
		return errors.New("profile return context exceeds nesting limit")
	}
	native, err := NativePageURL(value)
	if err != nil {
		return err
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return ErrNonNativeURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != page.SiteID {
		return errors.New("profile return context differs from selected site")
	}
	for key, values := range query {
		if len(values) != 1 || key != strings.ToLower(key) {
			return errors.New("profile return context is duplicated or noncanonical")
		}
		switch key {
		case "password", "logpass", "needpassword", "csrf", "token", "cookie":
			return errors.New("profile return context contains credentials")
		case "sid":
			if values[0] != "" && (page.Navigation == nil || page.Navigation.State != NativeAccountMember || values[0] != page.SID) {
				return errors.New("profile return SID differs from confirmed member")
			}
		case "backurl":
			if err := profileViewBackURL(values[0], page, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func profileViewLink(link BookListLink, page PageContext, path, targetID string, allowSID bool) error {
	if err := profileViewText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Path != path || u.Fragment != "" || u.ForceQuery {
		return ErrNonNativeURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != page.SiteID {
		return errors.New("profile link differs from selected site")
	}
	if targetID != "" && (len(query["touserid"]) != 1 || query.Get("touserid") != targetID) {
		return errors.New("profile link differs from admitted target")
	}
	for key, values := range query {
		if len(values) != 1 {
			return errors.New("profile link duplicates request context")
		}
		switch key {
		case "siteid":
		case "touserid":
			if targetID == "" {
				return errors.New("profile link has unexpected target")
			}
		case "sid":
			if !allowSID || values[0] != "" && (page.Navigation == nil || page.Navigation.State != NativeAccountMember || values[0] != page.SID) {
				return errors.New("profile link has unconfirmed or public SID")
			}
		case "backurl":
			if targetID == "" {
				return errors.New("profile link has unexpected return context")
			}
			if err := profileViewBackURL(values[0], page, 0); err != nil {
				return err
			}
		default:
			return errors.New("profile link carries unknown context")
		}
	}
	return nil
}

func profileViewTitle(lang string) string {
	if lang == "0" {
		return "\u4e2a\u4eba\u8d44\u6599"
	}
	if lang == "1" {
		return "\u500b\u4eba\u8cc7\u6599"
	}
	return "Personal Information"
}

func profileViewTail(source *MemberProfileViewTextTail, page PageContext, targetID string) ([]MemberProfileViewTailPart, error) {
	if source == nil {
		return nil, errors.New("profile text variant lacks actual version/language/admin tail projection")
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
				return nil, errors.New("profile tail part has ambiguous or missing content")
			}
			continue
		}
		if part.Text != "" || part.Break {
			return nil, errors.New("profile tail link has mixed content")
		}
		link := *part.Link
		if seen[link.Key] {
			return nil, errors.New("profile tail duplicates original operation")
		}
		seen[link.Key] = true
		if err := validateBookListLink(link); err != nil {
			return nil, err
		}
		if err := profileViewText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
			return nil, err
		}
		allowedPaths := []string{}
		switch link.Key {
		case "mode-1", "mode-2", "mode-3", "lang-0", "lang-1", "lang-2":
			allowedPaths = []string{MemberProfileViewPath}
		case "choose-skin":
			allowedPaths = []string{"/wapstyle/skin.html"}
		case "choose-language":
			allowedPaths = []string{"/wapstyle/lang.html"}
		case "admin":
			allowedPaths = []string{"/admin/login.html", "/admin/loginwap.html", "/admin/menu.html", "/admin/wapmenu.html"}
		default:
			return nil, errors.New("profile tail operation is unknown")
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			allowed := false
			for _, path := range allowedPaths {
				allowed = allowed || path == u.Path
			}
			if !allowed {
				return nil, errors.New("profile tail operation has a different native target")
			}
			if err := profileViewBackURL(link.URL, page, 0); err != nil {
				return nil, err
			}
			if u.Path == MemberProfileViewPath && u.Query().Get("touserid") != targetID {
				return nil, errors.New("profile tail operation changes admitted target")
			}
		}
		part.Link = &link
	}
	return parts, nil
}

func profileViewRows(source MemberProfileViewData, page PageContext) ([]memberProfileViewRow, error) {
	if strings.TrimSpace(source.MoneyName) == "" || source.Contacts == nil ||
		(source.Contacts.Visible == nil) == (source.Contacts.Upgrade == nil) {
		return nil, errors.New("profile money name or contacts projection is unresolved")
	}
	var upgrade *BookListLink
	contacts := MemberProfileViewVisibleContacts{}
	if source.Contacts.Visible != nil {
		contacts = *source.Contacts.Visible
		if err := profileViewText(contacts.QQ, contacts.Mobile, contacts.Email); err != nil {
			return nil, err
		}
	} else {
		copy := *source.Contacts.Upgrade
		if copy.Key != "upgrade" {
			return nil, errors.New("profile contacts projection has an unknown capability")
		}
		if err := profileViewLink(copy, page, "/bbs/togroupinfo.html", "", true); err != nil {
			return nil, err
		}
		copy.Label = "\u5347\u7ea7VIP\u4f1a\u5458\u67e5\u770b"
		upgrade = &copy
	}
	decoration, err := profileViewValue(source.UserIDDecoration)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		key, label string
		value      MemberProfileViewValue
		contact    bool
	}{
		{"user-id", "\u7528\u6237ID", MemberProfileViewValue{Text: source.UserID}, false},
		{"nickname", "\u6635\u79f0", source.Nickname, false},
		{"money", source.MoneyName, MemberProfileViewValue{Text: source.Money}, false},
		{"experience", "\u7ecf\u9a8c", MemberProfileViewValue{Text: source.Experience}, false},
		{"level", "\u7b49\u7ea7", source.Level, false},
		{"title", "\u5934\u8854", source.Title, false},
		{"identity", "\u8eab\u4efd", source.Identity, false},
		{"permissions", "\u6743\u9650", MemberProfileViewValue{Text: source.Permissions}, false},
		{"medals", "\u52cb\u7ae0", source.Medals, false},
		{"sex", "\u6027\u522b", MemberProfileViewValue{Text: source.Sex}, false},
		{"age", "\u5e74\u9f84", MemberProfileViewValue{Text: source.Age}, false},
		{"region", "\u5730\u533a", MemberProfileViewValue{Text: source.Region}, false},
		{"online", "\u72b6\u6001", source.Online, false},
		{"duration", "\u79ef\u65f6", MemberProfileViewValue{Text: source.LoginDuration}, false},
		{"registered", "\u6ce8\u518c\u65f6\u95f4", MemberProfileViewValue{Text: source.RegisteredAt}, false},
		{"last-activity", "\u6700\u540e\u6d3b\u52a8\u65f6\u95f4", MemberProfileViewValue{Text: source.LastActivityAt}, false},
		{"qq", "QQ", MemberProfileViewValue{Text: contacts.QQ}, true},
		{"height", "\u8eab\u9ad8", MemberProfileViewValue{Text: source.Height}, false},
		{"weight", "\u4f53\u91cd", MemberProfileViewValue{Text: source.Weight}, false},
		{"constellation", "\u661f\u5ea7", MemberProfileViewValue{Text: source.Constellation}, false},
		{"hobbies", "\u7231\u597d", MemberProfileViewValue{Text: source.Hobbies}, false},
		{"marital", "\u5a5a\u5426", MemberProfileViewValue{Text: source.MaritalStatus}, false},
		{"occupation", "\u804c\u4e1a", MemberProfileViewValue{Text: source.Occupation}, false},
		{"city", "\u57ce\u5e02", MemberProfileViewValue{Text: source.City}, false},
		{"mobile", "\u624b\u673a", MemberProfileViewValue{Text: contacts.Mobile}, true},
		{"device", "\u578b\u53f7", MemberProfileViewValue{Text: source.Device}, false},
		{"email", "Email", MemberProfileViewValue{Text: contacts.Email}, true},
		{"account-status", "\u72b6\u6001", MemberProfileViewValue{Text: source.AccountStatus}, false},
	}
	result := make([]memberProfileViewRow, 0, len(rows))
	for _, row := range rows {
		if err := profileViewText(row.label); err != nil {
			return nil, err
		}
		value, err := profileViewValue(row.value)
		if err != nil {
			return nil, err
		}
		if row.key == "user-id" {
			value += decoration
		}
		entry := memberProfileViewRow{Key: row.key, Label: row.label, Value: value}
		if row.contact {
			entry.Upgrade = upgrade
		}
		result = append(result, entry)
	}
	return result, nil
}

func RenderMemberProfileView(w io.Writer, source MemberProfileView) error {
	page := ClonePageContext(source.PageContext)
	if err := profileViewText(page.SiteID, page.ClassID, page.SID, page.SiteName, page.Lang); err != nil {
		return err
	}
	if page.Navigation == nil {
		return errors.New("profile view requires confirmed account navigation")
	}
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return errors.New("profile view stylesheet carries member SID")
		}
	}
	data := memberProfileViewTemplateData{Title: profileViewTitle(page.Lang), Home: source.Home}
	custom := source.CustomLayout
	switch source.Outcome {
	case MemberProfileViewReady:
		if source.Data == nil || source.Variant != MemberProfileViewHTML && source.Variant != MemberProfileViewText {
			return errors.New("profile view lacks actual data or selected variant")
		}
		id, err := strconv.ParseInt(source.TargetUserID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != source.TargetUserID || source.Data.UserID != source.TargetUserID {
			return errors.New("profile view data differs from admitted target")
		}
		data.Ready, data.Text = true, source.Variant == MemberProfileViewText
		data.Signature, err = profileViewValue(source.Data.Signature)
		if err != nil {
			return err
		}
		data.Avatar, err = profileViewValue(source.Data.Avatar)
		if err != nil {
			return err
		}
		data.Rows, err = profileViewRows(*source.Data, page)
		if err != nil {
			return err
		}
		if data.Text {
			if source.UserInfoReturn == nil || source.UserInfoReturn.Key != "userinfo" || source.UserInfoReturn.URL == "" {
				return errors.New("profile text variant lacks actual userinfo return capability")
			}
			copy := *source.UserInfoReturn
			if err := profileViewLink(copy, page, "/bbs/userinfo.html", source.TargetUserID, true); err != nil {
				return err
			}
			copy.Label = "\u8fd4\u56de\u4e0a\u7ea7"
			data.UserInfoReturn = &copy
			top := copy
			top.Key = "userinfo-top"
			topURL, _ := url.Parse(top.URL)
			topQuery := topURL.Query()
			topQuery.Del("sid")
			topURL.RawQuery = topQuery.Encode()
			top.URL = topURL.String()
			data.UserInfoTopReturn = &top
			data.TextTail, err = profileViewTail(source.TextTail, page, source.TargetUserID)
			if err != nil {
				return err
			}
		}
	case MemberProfileViewDenied, MemberProfileViewNotFound, MemberProfileViewInvalid, MemberProfileViewLocked, MemberProfileViewPending:
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		custom = nil
		if source.Outcome == MemberProfileViewDenied {
			data.Message = "\u6ca1\u6709\u6743\u9650\u67e5\u770b\u6b64\u8d44\u6599\u3002"
		} else if source.Outcome == MemberProfileViewNotFound {
			data.Message = "\u65e0\u8d44\u6599\u8bb0\u5f55\uff0c\u5f53\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\uff0c\u4e5f\u53ef\u80fd\u88ab\u7ba1\u7406\u5458\u5220\u9664\uff01"
			if page.Lang == "1" {
				data.Message = "\u7121\u8cc7\u6599\u8a18\u9304\uff0c\u7576\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\uff0c\u4e5f\u53ef\u80fd\u88ab\u7ba1\u7406\u54e1\u522a\u9664\uff01"
			} else if page.Lang != "0" {
				data.Message = "No data records, may be anonymous, may be deleted!"
			}
		} else if source.Outcome == MemberProfileViewInvalid {
			data.Message = "\u53c2\u6570\u9519\u8bef\uff01"
			if page.Lang == "1" {
				data.Message = "\u53c3\u6578\u932f\u8aa4\uff01"
			} else if page.Lang != "0" {
				data.Message = "Invalid parameter!"
			}
		} else if source.Outcome == MemberProfileViewLocked {
			data.Message = "\u6b64\u7528\u6237\u5df2\u88ab\u9501\u5b9a\u3002"
		} else {
			data.Message = "\u4e2a\u4eba\u8d44\u6599\u670d\u52a1\u5c1a\u672a\u5c31\u7eea\u3002"
		}
	default:
		return errors.New("profile view outcome is unknown")
	}
	if data.Home.Key != "home" || data.Home.URL == "" {
		return errors.New("profile view lacks actual home return")
	}
	if err := profileViewLink(data.Home, page, "/wapindex.html", "", data.Ready && data.Text); err != nil {
		return err
	}
	data.Home.Label = "\u8fd4\u56de\u9996\u9875"
	page.Stylesheets = append(page.Stylesheets, MemberProfileViewStylesheetPath+"?v="+MemberProfileViewStylesheetVersion)
	layout, err := newPageLayout(page, data.Title)
	if err != nil {
		return err
	}
	data.Layout = layout
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberProfileViewTemplate, "member-profile-view.html", custom, nativeLayoutData{Layout: layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberProfileView(view MemberProfileView) error {
	return RenderMemberProfileView(io.Discard, view)
}
