package frontend

import (
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"

	"golang.org/x/net/html"
)

var waBaoManagementPasswordTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/wabao_management_password.html"))

type waBaoManagementPasswordData struct {
	WaBaoManagementPasswordView
	Layout                                     pageLayout
	PageTitle, TipsTitle, HomeLabel, BackLabel string
	PasswordForm                               bool
	DenialHTML                                 template.HTML
}

func ValidateWaBaoManagementPasswordView(v WaBaoManagementPasswordView) error {
	if v.SourceVersion != "2" || !v.OriginalPromptConfirmed || !v.TerminalConfirmed ||
		(v.Page != WaBaoRebate && v.Page != WaBaoRanking) {
		return errors.New("waBao management password requires the actual terminal modern challenge")
	}
	if _, err := newPageLayout(v.PageContext, "management password"); err != nil {
		return err
	}
	if v.Prompt == WaBaoManagementLoginRequired || v.Prompt == WaBaoManagementRoleForbidden {
		if v.Denial == nil || strings.TrimSpace(v.DenialTitle) == "" || v.FormActionURL != "" || len(v.QueryFields) != 0 || v.HomeURL != "" || v.ClientIP != "" || v.ShowDisableHint || v.CustomLayout != nil {
			return errors.New("waBao management denial must carry only the actual safe denial projection")
		}
		if v.DenialBackURL != "" {
			if err := validateWaBaoManagementDenialBackURL(v.DenialBackURL, v.PageContext); err != nil {
				return err
			}
		}
		if _, err := NativePageURL(v.DenialHomeURL); err != nil {
			return err
		}
		home, err := url.Parse(v.DenialHomeURL)
		if err != nil || home.Path != "/wapindex.html" || home.RawPath != "" || home.Fragment != "" || home.ForceQuery {
			return errors.New("waBao denial home target differs")
		}
		q, err := url.ParseQuery(home.RawQuery)
		if err != nil || len(q) != 1 || len(q["siteid"]) != 1 || q.Get("siteid") != v.SiteID {
			return errors.New("waBao denial home must retain only the actual siteid")
		}
		_, err = renderWaBaoManagementDenial(v.Denial, v.PageContext)
		return err
	}
	if (v.Prompt != WaBaoManagementPasswordRequired && v.Prompt != WaBaoManagementPasswordRejected) || v.Denial != nil || v.DenialTitle != "" || v.DenialBackURL != "" || v.DenialHomeURL != "" || v.DenialCustomLayout != nil || !waBaoText(v.ClientIP) {
		return errors.New("waBao management password and denial projections were mixed")
	}
	if _, err := NativePageURL(v.FormActionURL); err != nil {
		return err
	}
	u, err := url.Parse(v.FormActionURL)
	if err != nil || u.Path != waBaoPath(v.Page) || u.RawQuery != "" || u.RawPath != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("waBao management challenge action must be its actual native page without query")
	}
	if _, err := NativePageURL(v.HomeURL); err != nil {
		return err
	}
	home, err := url.Parse(v.HomeURL)
	if err != nil || home.Path != "/wapindex.html" {
		return errors.New("waBao management challenge home target differs")
	}
	q, err := url.ParseQuery(home.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != v.SiteID {
		return errors.New("waBao management challenge home site differs")
	}
	for key, values := range q {
		if key != "siteid" || len(values) != 1 {
			return errors.New("waBao management challenge home query expanded")
		}
	}
	if !waBaoText(v.SID) {
		return errors.New("waBao management challenge SID is invalid")
	}
	seen := make(map[string]bool)
	for _, field := range v.QueryFields {
		if !nativeHiddenFieldName(field.Name) || !waBaoText(field.Value) {
			return errors.New("waBao management challenge hidden field is unsafe")
		}
		if seen[field.Name] {
			return errors.New("waBao management hidden fields must match original first-occurrence deduplication")
		}
		seen[field.Name] = true
		switch strings.ToLower(field.Name) {
		case "needpassword", "password", "logpass":
			return errors.New("waBao management challenge contains a non-original raw credential field")
		case "siteid":
			if field.Value != v.SiteID {
				return errors.New("waBao management challenge hidden site changed")
			}
		case "classid":
			if field.Value != v.ClassID {
				return errors.New("waBao management challenge hidden class changed")
			}
		case "sid":
			if field.Value != v.SID {
				return errors.New("waBao management challenge query SID changed")
			}
		}
	}
	return nil
}

func validateWaBaoManagementDenialBackURL(value string, page PageContext) error {
	if _, err := NativePageURL(value); err != nil {
		return err
	}
	u, err := url.Parse(value)
	if err != nil || (u.Path != "/wapindex.html" && u.Path != waBaoPath(WaBaoIndex) && u.Path != waBaoPath(WaBaoRebate) && u.Path != waBaoPath(WaBaoRanking)) {
		return errors.New("waBao denial back must be an actual migrated read target")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != page.SiteID {
		return errors.New("waBao denial back site differs")
	}
	for key, values := range q {
		if len(values) != 1 || !waBaoText(values[0]) {
			return errors.New("waBao denial back query is ambiguous")
		}
		switch key {
		case "siteid", "type":
		case "classid":
			if values[0] != page.ClassID {
				return errors.New("waBao denial back class differs")
			}
		case "sid":
			if values[0] != page.SID {
				return errors.New("waBao denial back SID differs")
			}
		default:
			return errors.New("waBao denial back contains a command or unprojected query")
		}
	}
	return nil
}

func renderWaBaoManagementDenial(content *HomepageContent, page PageContext) (template.HTML, error) {
	value, err := renderHomepageContent(content, page)
	if err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		switch z.Token().Data {
		case "form", "input", "button", "select", "textarea", "fieldset", "option", "optgroup", "datalist", "output", "label", "legend":
			return "", errors.New("waBao terminal management denial contains form controls")
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	return value, nil
}

// Requires result-field.patch. The existing owner checks this before selecting
// the terminal body; ordinary WaBaoView and terminal state cannot coexist.
func ValidateWaBaoManagementPasswordResult(result WaBaoResult, page WaBaoPage) error {
	v := result.PasswordChallenge
	if v == nil || v.Page != page || !reflect.DeepEqual(result.View, WaBaoView{}) {
		return errors.New("waBao terminal result carries ordinary page state or wrong route")
	}
	want := 200
	if v.Prompt == WaBaoManagementLoginRequired {
		want = 401
	}
	if v.Prompt == WaBaoManagementRoleForbidden {
		want = 403
	}
	if result.Status != want {
		return errors.New("waBao terminal result status differs from actual management outcome")
	}
	return ValidateWaBaoManagementPasswordView(*v)
}

// The caller must return after rendering this body. No ordinary waBao form,
// INFO, receipt, ranking rows, pagination or gameplay chrome is included.
func RenderWaBaoManagementPassword(w io.Writer, view WaBaoManagementPasswordView) error {
	v := view
	v.PageContext = ClonePageContext(view.PageContext)
	v.QueryFields = append([]NativeHiddenField(nil), view.QueryFields...)
	if view.CustomLayout != nil {
		copy := *view.CustomLayout
		v.CustomLayout = &copy
	}
	if view.DenialCustomLayout != nil {
		copy := *view.DenialCustomLayout
		v.DenialCustomLayout = &copy
	}
	if err := ValidateWaBaoManagementPasswordView(v); err != nil {
		return err
	}
	title, tips, home := "\u8bf7\u8f93\u5165\u5bc6\u7801", "\u6e29\u99a8\u63d0\u793a\uff1a", "\u8fd4\u56de\u9996\u9875"
	back := "\u8fd4 \u56de"
	if v.Lang == "1" {
		home = "\u8fd4\u56de\u9996\u9801"
	}
	if v.Lang == "2" {
		title, tips, home, back = "show my password", "Tips:", "back Index", "Go Back"
	}
	layout, err := newPageLayout(v.PageContext, title)
	if err != nil {
		return err
	}
	d := waBaoManagementPasswordData{WaBaoManagementPasswordView: v, Layout: layout, PageTitle: title, TipsTitle: tips, HomeLabel: home, BackLabel: back,
		PasswordForm: v.Prompt == WaBaoManagementPasswordRequired || v.Prompt == WaBaoManagementPasswordRejected}
	custom := v.CustomLayout
	if !d.PasswordForm {
		d.Layout, err = newPageLayout(v.PageContext, v.DenialTitle)
		if err != nil {
			return err
		}
		d.PageTitle, custom = v.DenialTitle, v.DenialCustomLayout
		d.DenialHTML, err = renderWaBaoManagementDenial(v.Denial, v.PageContext)
		if err != nil {
			return err
		}
	}
	base := waBaoManagementPasswordTemplate
	if custom != nil {
		base, err = rankRulesResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "wabao_management_password.html", custom, nativeLayoutData{Layout: d.Layout, Page: d})
}
