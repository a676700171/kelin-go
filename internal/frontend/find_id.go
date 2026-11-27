package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strings"
)

const FindIDStylesheetVersion = "20261116-find-id-v2-original"

//go:embed assets/find-id.css
var findIDAssets embed.FS

var findIDTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/find-id.html"))

type findIDTemplateData struct {
	FindIDView
	Layout                pageLayout
	Labels                map[string]string
	Interactive, SafeOnly bool
	Chrome                bool
}

func findIDLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	values := map[string][3]string{
		"Title":            {"\u90ae\u7bb1\u67e5\u8be2ID", "\u90f5\u7bb1\u67e5\u8a62ID", "Find member ID by email"},
		"Email":            {"\u6ce8\u518c\u90ae\u7bb1", "\u8a3b\u518a\u90f5\u7bb1", "Registration email"},
		"EmailPlaceholder": {"\u8f93\u5165\u6ce8\u518c\u7684\u90ae\u7bb1", "\u8f38\u5165\u8a3b\u518a\u7684\u90f5\u7bb1", "Enter the registration email"},
		"Submit":           {"\u67e5\u8be2ID", "\u67e5\u8a62ID", "Find ID"},
		"Result":           {"\u67e5\u8be2\u7ed3\u679c", "\u67e5\u8a62\u7d50\u679c", "Query result"},
		"Return":           {"\u8fd4\u56de", "\u8fd4\u56de", "Return"},
		"NotFoundResult":   {"\u8be5\u90ae\u7bb1\u6ca1\u6709\u6ce8\u518c\u8bb0\u5f55", "\u8a72\u90f5\u7bb1\u6c92\u6709\u8a3b\u518a\u8a18\u9304", "No registration record for this email"},
	}
	labels := make(map[string]string, len(values))
	for key, texts := range values {
		labels[key] = texts[index]
	}
	return labels
}

func findIDText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("find ID display text is invalid")
		}
	}
	return nil
}

func findIDRequired(values ...string) error {
	if err := findIDText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("find ID display field is missing")
		}
	}
	return nil
}

func findIDValidateForm(form *FindIDManualForm, view FindIDView) error {
	if form.ActionURL != FindIDPath {
		return errors.New("find ID form must submit to its own native page")
	}
	if err := findIDText(form.Email); err != nil {
		return err
	}
	required := map[string]string{"siteid": view.SiteID, "sid": view.SID, "action": "query"}
	seen := make(map[string]bool, len(form.HiddenFields))
	for _, field := range form.HiddenFields {
		expected, bound := required[field.Name]
		if (!bound && field.Name != "csrf") || seen[field.Name] {
			return errors.New("find ID hidden context is unknown or duplicated")
		}
		if err := findIDText(field.Value); err != nil {
			return err
		}
		if bound && field.Value != expected {
			return errors.New("find ID hidden context changes its page binding")
		}
		if field.Name == "csrf" && strings.TrimSpace(field.Value) == "" {
			return errors.New("find ID native CSRF is missing")
		}
		seen[field.Name] = true
	}
	for _, name := range []string{"siteid", "sid", "action", "csrf"} {
		if !seen[name] {
			return errors.New("find ID hidden page binding is incomplete")
		}
	}
	return nil
}

func findIDValidateReturns(view FindIDView) error {
	if len(view.ReturnLinks) != 3 {
		return errors.New("find ID login, home and recovery returns are incomplete")
	}
	seen, active := make(map[string]bool, 3), false
	for _, link := range view.ReturnLinks {
		if seen[link.Key] || link.Key != "login" && link.Key != "home" && link.Key != "recovery" {
			return errors.New("find ID return purpose is unknown or duplicated")
		}
		seen[link.Key] = true
		if err := findIDText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
			return err
		}
		if err := validateBookListLink(link); err != nil {
			return err
		}
		if link.URL == "" {
			continue
		}
		u, err := url.Parse(link.URL)
		if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(link.URL) {
			return ErrNonNativeURL
		}
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != view.SiteID {
			return errors.New("find ID return changes the selected site")
		}
		for name, values := range query {
			if len(values) != 1 || name != "siteid" && name != "classid" {
				return errors.New("find ID return carries private or unexpected context")
			}
		}
		validPurpose := link.Key == "login" && u.Path == LoginPath || link.Key == "home" && u.Path == "/wapindex.html" ||
			link.Key == "recovery" && (u.Path == "/wapgetpw.html" || u.Path == "/wapgetp.html")
		if !validPurpose {
			return errors.New("find ID return has the wrong native purpose")
		}
		active = true
	}
	if !active {
		return errors.New("find ID has no active same-site return")
	}
	return nil
}

func cloneFindIDView(view FindIDView) FindIDView {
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
	if view.CustomLayout != nil {
		layout := *view.CustomLayout
		view.CustomLayout = &layout
	}
	return view
}

func RenderFindID(w io.Writer, source FindIDView) error {
	view := cloneFindIDView(source)
	if err := findIDRequired(view.SiteID); err != nil {
		return err
	}
	if err := findIDText(view.ClassID, view.SID, view.SiteName, view.Lang, view.Message); err != nil {
		return err
	}
	safeOnly := false
	switch view.Outcome {
	case FindIDForm, FindIDRequired, FindIDNotFound, FindIDQueryConfirmed:
	case FindIDDenied, FindIDPending, FindIDReviewRequired:
		safeOnly = true
	default:
		return errors.New("find ID outcome is unknown")
	}
	if view.Outcome != FindIDForm {
		if err := findIDRequired(view.Message); err != nil {
			return err
		}
	}
	if safeOnly {
		view = FindIDView{PageContext: view.PageContext, Outcome: view.Outcome, Message: view.Message, ReturnLinks: view.ReturnLinks}
	}
	if err := findIDValidateReturns(view); err != nil {
		return err
	}
	if !safeOnly {
		if view.Outcome == FindIDQueryConfirmed {
			if view.Receipt == nil || !view.Receipt.QueryConfirmed {
				return errors.New("find ID query lacks a confirmed real receipt")
			}
			if err := findIDRequired(view.Receipt.ResultText); err != nil {
				return err
			}
		} else if view.Receipt != nil {
			return errors.New("find ID unconfirmed outcome cannot contain a result receipt")
		}
		// Admission is supplied by the service, never inferred from an outcome.
		if view.Form != nil {
			if err := findIDValidateForm(view.Form, view); err != nil {
				return err
			}
		}
	}
	interactive := !safeOnly && view.Form != nil
	view.Stylesheets = append(view.Stylesheets, FindIDStylesheetPath+"?v="+FindIDStylesheetVersion)
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	labels := findIDLabelsFor(view.Lang)
	layout, err := newPageLayout(view.PageContext, labels["Title"])
	if err != nil {
		return err
	}
	if view.Navigation == nil {
		// Lookup admission is not a registration capability.
		layout.HasAccountNavigation = true
		layout.RegisterURL, layout.RegistrationPendingReason = "", "Registration is unavailable: no registration capability was supplied."
		if view.Lang == "0" {
			layout.RegistrationPendingReason = "\u672a\u63d0\u4f9b\u6ce8\u518c\u80fd\u529b\uff0c\u6ce8\u518c\u5165\u53e3\u6682\u4e0d\u53ef\u7528\u3002"
		} else if view.Lang == "1" {
			layout.RegistrationPendingReason = "\u672a\u63d0\u4f9b\u8a3b\u518a\u80fd\u529b\uff0c\u8a3b\u518a\u5165\u53e3\u66ab\u4e0d\u53ef\u7528\u3002"
		}
		layout.LoginURL = LoginPath + "?" + url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}.Encode()
	}
	if view.Outcome == FindIDReviewRequired {
		layout.HasAccountNavigation = true
		layout.RegisterURL, layout.RegistrationPendingReason = "", view.Message
	}
	data := findIDTemplateData{FindIDView: view, Layout: layout, Labels: labels, Interactive: interactive, SafeOnly: safeOnly, Chrome: safeOnly || view.CustomLayout != nil}
	return renderNativeLayout(w, findIDTemplate, "find-id.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func ValidateFindIDView(view FindIDView) error { return RenderFindID(io.Discard, view) }
