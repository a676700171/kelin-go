package frontend

import (
	"errors"
	"strings"
)

func adminUserAddPasswordOutcome(outcome AdminUserAddOutcome) bool {
	return outcome == AdminUserAddPasswordRequired || outcome == AdminUserAddPasswordRejected
}

// This cookie-only admin entry has no suspended add-user fields or hidden SID.
// The shared MemberPasswordPrompt validator requires SID, so it is not used here.
func adminUserAddPasswordPrepare(view AdminUserAddView) (*MemberPasswordPrompt, error) {
	prompt := cloneMemberPasswordPrompt(view.PasswordPrompt)
	if !adminUserAddPasswordOutcome(view.Outcome) || prompt == nil ||
		view.Navigation == nil || view.Navigation.State != NativeAccountMember ||
		view.Form != nil || view.Receipt != nil || view.RegisterOwnerURL != "" ||
		view.ErrorText != "" || view.WaitingSeconds != "" || view.MinimumUsernameLength != "" {
		return nil, errors.New("admin add password outcome mixes registration or missing member context")
	}
	if prompt.FormActionURL != AdminUserAddPath || !prompt.ShowDisableHint {
		return nil, errors.New("admin add password prompt is not the original manager entry")
	}
	if _, err := NativePageURL(prompt.FormActionURL); err != nil {
		return nil, err
	}
	if err := adminEditorRequired(prompt.ClientIP); err != nil {
		return nil, err
	}
	expected := map[string]string{"siteid": view.SiteID, "classid": view.ClassID}
	seen := map[string]bool{}
	for _, field := range prompt.HiddenFields {
		if seen[field.Name] {
			return nil, errors.New("admin add password context is duplicated")
		}
		seen[field.Name] = true
		if err := adminEditorText(field.Value); err != nil {
			return nil, err
		}
		switch field.Name {
		case "siteid", "classid":
			if field.Value != expected[field.Name] {
				return nil, errors.New("admin add password context changes admitted page")
			}
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return nil, errors.New("admin add password prompt lacks actual CSRF")
			}
		default:
			return nil, errors.New("admin add password prompt contains SID, credentials, submit or registration fields")
		}
	}
	for _, name := range []string{"siteid", "classid", "csrf"} {
		if !seen[name] {
			return nil, errors.New("admin add password context is incomplete")
		}
	}
	return prompt, nil
}

// PageWap.ShowNeedPassword localizes title/subtitle/home, but its modern form,
// TIP and IP/manager advice are literal Chinese even for Lang=2.
func adminUserAddPasswordLabels(lang string) map[string]string {
	labels := map[string]string{
		"Title":       "\u8bf7\u8f93\u5165\u5bc6\u7801",
		"Subtitle":    "\u6e29\u99a8\u63d0\u793a\uff1a",
		"Required":    "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a",
		"Rejected":    "\u5bc6\u7801\u9519\u8bef\uff01",
		"Password":    "\u8f93\u5165\u5bc6\u7801",
		"Confirm":     "\u786e\u5b9a",
		"Home":        "\u8fd4\u56de\u9996\u9875",
		"CurrentIP":   "\u5f53\u524dIP",
		"IPAdvice":    "\uff0c\u5982\u679c\u8001\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u770bIP\u662f\u5426\u8001\u662f\u5728\u53d8\u3002",
		"DisableHint": "(\u7ba1\u7406\u5458\u53ef\u770b\uff1a\u6b64\u9a8c\u8bc1\u53ef\u5728web.config\u4e2d\u53c2\u6570KL_WAPAdmin_NeedPassWord\u8bbe\u4e3a1\u5173\u95ed\u3002)",
	}
	if lang == "1" {
		labels["Home"] = "\u8fd4\u56de\u9996\u9801"
	}
	if lang == "2" {
		labels["Title"], labels["Subtitle"], labels["Home"] = "show my password", "Tips:", "back Index"
	}
	return labels
}
