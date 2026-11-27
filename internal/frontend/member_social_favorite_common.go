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

//go:embed assets/member-social-favorites.css
var memberSocialFavoriteAssets embed.FS

var memberSocialFavoriteTemplate = template.Must(template.New("member-social-favorites.html").Funcs(template.FuncMap{
	"mod": func(value, divisor int) int { return value % divisor },
	"confirmation": func(form *MemberSocialDeleteConfirmation, label string) any {
		return struct {
			Form  *MemberSocialDeleteConfirmation
			Label string
		}{form, label}
	},
	"operation": func(value any, label string) BookListLink {
		var link BookListLink
		switch v := value.(type) {
		case BookListLink:
			link = v
		case *BookListLink:
			if v != nil {
				link = *v
			}
		}
		link.Label = label
		return link
	},
}).ParseFS(files, "templates/layout.html", "templates/member-social-favorites.html"))

type memberSocialFavoriteData struct {
	MemberSocialBaseView
	Layout              pageLayout
	Social              *MemberSocialView
	Favorite            *MemberFavoriteView
	Title               string
	Text, Safe, Success bool
	Labels              map[string]string
}

func memberSocialNumber(value string, zero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (n > 0 || zero && n == 0) && strconv.FormatInt(n, 10) == value
}
func memberSocialText(values ...string) error {
	for _, v := range values {
		if !bookViewContentText(v) {
			return errors.New("member social display text is invalid")
		}
	}
	return nil
}
func memberSocialNativeURL(value string, base MemberSocialBaseView, depth int) (*url.URL, error) {
	if depth > 2 {
		return nil, errors.New("member social return nesting exceeds original context")
	}
	native, err := NativePageURL(value)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(native)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || u.Path != strings.ToLower(u.Path) {
		return nil, errors.New("member social URL must be a canonical native page")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != base.SiteID {
		return nil, errors.New("member social URL leaves selected site")
	}
	for k, v := range q {
		if k != strings.ToLower(k) || len(v) != 1 || memberSocialText(v[0]) != nil {
			return nil, errors.New("member social query is invalid or duplicated")
		}
		switch k {
		case "password", "needpassword", "logpass", "csrf", "secret", "content", "n":
			return nil, errors.New("member social URL carries private request data")
		case "sid":
			if v[0] != "" && (base.Navigation == nil || base.Navigation.State != NativeAccountMember || v[0] != base.SID) {
				return nil, errors.New("member social navigation SID is not admitted")
			}
		case "backurl":
			if v[0] != "" {
				if _, err := memberSocialNativeURL(v[0], base, depth+1); err != nil {
					return nil, err
				}
			}
		}
	}
	return u, nil
}
func memberSocialLink(link BookListLink, base MemberSocialBaseView, path string, expected map[string]string, pending bool) error {
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		if pending {
			return nil
		}
		return errors.New("member social original required capability is missing")
	}
	u, err := memberSocialNativeURL(link.URL, base, 0)
	if err != nil {
		return err
	}
	if path != "" && u.Path != path {
		return errors.New("member social operation targets a different native page")
	}
	for k, v := range expected {
		if len(u.Query()[k]) != 1 || u.Query().Get(k) != v {
			return errors.New("member social operation changes original target or query")
		}
	}
	return nil
}
func memberSocialHidden(fields []NativeHiddenField, base MemberSocialBaseView, order []string, expected map[string]string, csrf bool) ([]NativeHiddenField, error) {
	values := make(map[string]string)
	expectedCopy := map[string]string{"siteid": base.SiteID, "classid": base.ClassID, "sid": base.SID}
	for k, v := range expected {
		expectedCopy[k] = v
	}
	for _, f := range fields {
		if _, ok := values[f.Name]; ok {
			return nil, errors.New("member social hidden context is duplicated")
		}
		if memberSocialText(f.Value) != nil {
			return nil, errors.New("member social hidden value is invalid")
		}
		match, ok := expectedCopy[f.Name]
		if !ok && !(csrf && f.Name == "csrf") {
			return nil, errors.New("member social hidden name shadows a control or credential")
		}
		if ok && match != f.Value {
			return nil, errors.New("member social hidden context differs from real admission")
		}
		if f.Name == "csrf" && strings.TrimSpace(f.Value) == "" {
			return nil, errors.New("member social backend CSRF is missing")
		}
		values[f.Name] = f.Value
	}
	order = append([]string(nil), order...)
	if csrf {
		order = append(order, "csrf")
	}
	if len(values) != len(order) {
		return nil, errors.New("member social hidden context is incomplete")
	}
	out := make([]NativeHiddenField, 0, len(order))
	for _, k := range order {
		v, ok := values[k]
		if !ok {
			return nil, errors.New("member social original hidden field is missing")
		}
		out = append(out, NativeHiddenField{Name: k, Value: v})
	}
	return out, nil
}
func memberSocialPagerValidate(pager *MemberSocialPager, base MemberSocialBaseView, path, typeName, typeID string) error {
	if pager == nil {
		return nil
	}
	if memberSocialText(pager.Summary) != nil {
		return errors.New("member social pager text is invalid")
	}
	for _, link := range pager.Links {
		if err := memberSocialLink(link, base, path, map[string]string{typeName: typeID}, true); err != nil {
			return err
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			if !memberSocialNumber(u.Query().Get("page"), false) {
				return errors.New("member social pager page is not a positive original page")
			}
		}
	}
	if pager.Jump != nil {
		j := pager.Jump
		if j.ActionURL != path || strings.TrimSpace(j.PageLabel) == "" || strings.TrimSpace(j.SubmitLabel) == "" {
			return errors.New("member social page jump is incomplete")
		}
		q := url.Values{}
		for _, f := range j.HiddenFields {
			if f.Name == "page" || q.Has(f.Name) {
				return errors.New("member social jump shadows its page control")
			}
			q.Set(f.Name, f.Value)
		}
		u, err := memberSocialNativeURL(path+"?"+q.Encode(), base, 0)
		if err != nil || u.Query().Get(typeName) != typeID || u.Query().Get("action") != "" && u.Query().Get("action") != "class" {
			return errors.New("member social jump changes source query")
		}
	}
	return nil
}
func memberSocialBaseValidate(base MemberSocialBaseView, operations []string, emptySocialList ...bool) error {
	allowZeroPage := len(emptySocialList) == 1 && emptySocialList[0] && ((len(operations) == 1 && operations[0] == "addfriend") || (len(operations) == 0 && base.Outcome == MemberSocialReady))
	if !memberSocialNumber(base.SiteID, false) || !memberSocialNumber(base.ClassID, true) ||
		len(emptySocialList) > 1 || (!memberSocialNumber(base.OriginalPage, false) && !(allowZeroPage && base.OriginalPage == "0")) || (base.Variant != "HTML" && base.Variant != "TEXT") {
		return errors.New("member social original page identity or variant is missing")
	}
	if memberSocialText(base.RecordID, base.BackURL, base.Feedback.Info, base.Feedback.Text, base.SID) != nil {
		return errors.New("member social base text is invalid")
	}
	if err := ValidatePageContextNavigation(base.PageContext); err != nil {
		return err
	}
	if base.Navigation == nil {
		return errors.New("member social requires actual account navigation")
	}
	if base.BackURL != "" {
		if _, err := memberSocialNativeURL(base.BackURL, base, 0); err != nil {
			return err
		}
	}
	if err := memberSocialLink(base.SourceReturn, base, "", nil, false); err != nil {
		return err
	}
	if err := memberSocialLink(base.Home, base, "/wapindex.html", nil, false); err != nil {
		return err
	}
	switch base.Outcome {
	case MemberSocialDenied, MemberSocialPending:
		if base.Admission != nil || base.Receipt != nil || strings.TrimSpace(base.Feedback.Text) == "" {
			return errors.New("member social unavailable page carries owner data or no real message")
		}
		return nil
	case MemberSocialReady, MemberSocialConfirm, MemberSocialSucceeded, MemberSocialAdded, MemberSocialInvalid:
	default:
		return errors.New("unknown member social outcome")
	}
	if base.Admission == nil || !base.Admission.Granted || !memberSocialNumber(base.Admission.OwnerUserID, false) || base.Navigation.State != NativeAccountMember {
		return errors.New("member social lacks real admitted owner")
	}
	success := base.Outcome == MemberSocialSucceeded || base.Outcome == MemberSocialAdded
	if success {
		r := base.Receipt
		if r == nil || !r.Committed || !r.ReadBackVerified || r.OwnerUserID != base.Admission.OwnerUserID || r.RecordID != base.RecordID || strings.TrimSpace(base.Feedback.Text) == "" {
			return errors.New("member social success requires actual owner commit and read-back receipt")
		}
		found := false
		for _, op := range operations {
			found = found || r.Operation == op
		}
		if !found {
			return errors.New("member social receipt operation differs from page")
		}
		want := "OK"
		if base.Outcome == MemberSocialAdded {
			want = "ADDOK"
		}
		if base.Feedback.Info != want {
			return errors.New("member social success contradicts original INFO")
		}
	} else if base.Receipt != nil || base.Feedback.Info == "OK" || base.Feedback.Info == "ADDOK" {
		return errors.New("member social has a forged success projection")
	}
	return nil
}
func memberSocialFavoriteRender(w io.Writer, data memberSocialFavoriteData) error {
	page := ClonePageContext(data.PageContext)
	custom := data.CustomLayout
	if data.Safe {
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		custom = nil
	}
	for _, css := range page.Stylesheets {
		if bookViewURLHasSID(css) {
			return errors.New("member social stylesheet leaks SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberSocialStylesheetPath+"?v=20261117-original-v1")
	layout, err := newPageLayout(page, data.Title)
	if err != nil {
		return err
	}
	data.Layout = layout
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberSocialFavoriteTemplate, "member-social-favorites.html", custom, nativeLayoutData{Layout: layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}
func memberSocialLabels(lang string) map[string]string {
	// Preserve original hardcoded Chinese labels, including original odd translations.
	m := map[string]string{"Search": "搜索", "Save": " 保 存 ", "Delete": "确定要删除吗？是！", "Add": "添加", "Confirm": "确 定", "Source": "返回源来页", "Home": "返回首页", "List": "返回列表"}
	if lang != "0" && lang != "1" {
		m["Search"] = "Search"
		m["Delete"] = "Are you sure? YES"
		m["Add"] = "submit"
		m["Confirm"] = "sure? really"
	}
	return m
}
