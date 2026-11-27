package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

//go:embed templates/admin_owner_rename.html assets/admin_owner_rename.css
var adminOwnerRenameFiles embed.FS

var adminOwnerRenameTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).ParseFS(adminOwnerRenameFiles, "templates/admin_owner_rename.html"))

type adminOwnerRenameLabels struct {
	Title, Updated, Submit, Return string
}

type adminOwnerRenameTemplateData struct {
	AdminOwnerRenameView
	Layout         pageLayout
	Labels         adminOwnerRenameLabels
	PasswordLabels memberPasswordLabels
	ActionURL      string
	Renaming       bool
}

func adminOwnerRenameLabelsFor(lang string) adminOwnerRenameLabels {
	if lang == "2" {
		return adminOwnerRenameLabels{"domain setup", "Successfully Update", "Save", "Back to set"}
	}
	return adminOwnerRenameLabels{"\u4fee\u6539\u7528\u6237\u540d", "\u66f4\u65b0\u6210\u529f\uff01", "\u4fdd \u5b58", "\u8fd4\u56de\u4e0a\u7ea7"}
}

func adminOwnerRenameText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("owner rename display text is invalid")
		}
	}
	return nil
}

func adminOwnerRenameBinding(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("owner rename display binding is missing")
	}
	return adminOwnerRenameText(value)
}

func adminOwnerRenameReturn(raw, siteID string) error {
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path == "/" || u.Fragment != "" || layoutURLHasLegacyTarget(raw) {
		return ErrNonNativeURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != siteID {
		return errors.New("owner rename return changes the selected site")
	}
	for name, values := range query {
		if len(values) != 1 || name != "siteid" && name != "classid" {
			return errors.New("owner rename return carries private or unexpected context")
		}
	}
	return nil
}

func cloneAdminOwnerRenameView(view AdminOwnerRenameView) AdminOwnerRenameView {
	view.PageContext = ClonePageContext(view.PageContext)
	if view.Form != nil {
		form := *view.Form
		view.Form = &form
	}
	if view.PasswordPrompt != nil {
		prompt := *view.PasswordPrompt
		view.PasswordPrompt = &prompt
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

func adminOwnerRenameWithoutSID(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	for name, values := range query {
		if strings.EqualFold(name, "sid") {
			for _, value := range values {
				if value != "" {
					return "", errors.New("owner rename shell cannot carry SID credentials")
				}
			}
			delete(query, name)
		}
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func RenderAdminOwnerRename(w io.Writer, source AdminOwnerRenameView) error {
	view := cloneAdminOwnerRenameView(source)
	id, err := strconv.ParseInt(view.SiteID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != view.SiteID || view.SID != "" {
		return errors.New("owner rename native page context is invalid or contains SID")
	}
	if err := adminOwnerRenameText(view.Message); err != nil {
		return err
	}
	renaming := false
	switch view.Outcome {
	case AdminOwnerRenameFormReady, AdminOwnerRenameUpdated:
		renaming = true
		if view.Form == nil || view.PasswordPrompt != nil {
			return errors.New("owner rename requires an exclusive real admitted form")
		}
		if err := adminOwnerRenameText(view.Form.Par0); err != nil {
			return err
		}
		if err := adminOwnerRenameBinding(view.Form.CSRF); err != nil {
			return err
		}
		if view.ReturnURL == "" {
			return errors.New("owner rename lacks a real registered settings return")
		}
		if view.Outcome == AdminOwnerRenameUpdated {
			if view.Receipt == nil || !view.Receipt.Complete || view.Receipt.ConfirmedCommands != 2 {
				return errors.New("owner rename OK lacks the actual two-command complete receipt")
			}
		} else if view.Receipt != nil {
			return errors.New("owner rename form cannot imply a completed write")
		}
	case AdminOwnerRenamePasswordRequired, AdminOwnerRenamePasswordRejected:
		view.Form, view.Receipt = nil, nil
		if view.PasswordPrompt == nil {
			return errors.New("owner rename password gate lacks its real prompt")
		}
		if err := adminOwnerRenameBinding(view.PasswordPrompt.CSRF); err != nil {
			return err
		}
		if err := adminOwnerRenameBinding(view.PasswordPrompt.ClientIP); err != nil {
			return err
		}
	case AdminOwnerRenameScopeDenied, AdminOwnerRenameDenied, AdminOwnerRenamePending, AdminOwnerRenameReviewRequired:
		// Dirty form fields never turn a denied or uncertain result into a retry.
		view.Form, view.PasswordPrompt = nil, nil
		if err := adminOwnerRenameBinding(view.Message); err != nil {
			return err
		}
	default:
		return errors.New("owner rename outcome is unknown")
	}
	if view.ReturnURL != "" {
		if err := adminOwnerRenameReturn(view.ReturnURL, view.SiteID); err != nil {
			return err
		}
	}
	// Reuse the shared native header/profile/footer and custom-layout validation.
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	view.Stylesheets = append(view.Stylesheets, AdminOwnerRenameStylesheetPath+"?v="+AdminOwnerRenameVersion)
	labels := adminOwnerRenameLabelsFor(view.Lang)
	layout, err := newPageLayout(view.PageContext, labels.Title)
	if err != nil {
		return err
	}
	// Shared fallback URLs historically have empty SID keys. This cookie-only
	// page removes those keys without creating new navigation capabilities.
	for _, target := range []*string{&layout.HomeURL, &layout.RegisterURL, &layout.SearchURL, &layout.LoginURL, &layout.MyFileURL, &layout.LogoutURL} {
		*target, err = adminOwnerRenameWithoutSID(*target)
		if err != nil {
			return err
		}
	}
	data := adminOwnerRenameTemplateData{AdminOwnerRenameView: view, Layout: layout, Labels: labels,
		PasswordLabels: memberPasswordLabelsFor(view.Lang), ActionURL: AdminOwnerRenamePath, Renaming: renaming}
	return renderNativeLayout(w, adminOwnerRenameTemplate, "admin_owner_rename.html", view.CustomLayout,
		nativeLayoutData{Layout: layout, Page: data})
}

func ValidateAdminOwnerRenameView(view AdminOwnerRenameView) error {
	return RenderAdminOwnerRename(io.Discard, view)
}
