package frontend

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

type NativeHiddenField struct {
	Name, Value string
}

// The backend selects validated request context. Credentials and permissions
// are not recovered from these presentation-only fields.
type MemberPasswordPrompt struct {
	FormActionURL   string
	HiddenFields    []NativeHiddenField
	ClientIP        string
	ShowDisableHint bool
}

func cloneMemberPasswordPrompt(prompt *MemberPasswordPrompt) *MemberPasswordPrompt {
	if prompt == nil {
		return nil
	}
	copy := *prompt
	copy.HiddenFields = append([]NativeHiddenField(nil), prompt.HiddenFields...)
	return &copy
}

func myFilePasswordOutcome(outcome MyFileOutcome) bool {
	return outcome == MyFilePasswordRequired || outcome == MyFilePasswordRejected
}

func validateMemberPasswordPrompt(prompt *MemberPasswordPrompt, page PageContext, path string) error {
	if prompt == nil || strings.TrimSpace(prompt.ClientIP) == "" {
		return errors.New("native password prompt context is missing")
	}
	validated, err := NativePageURL(prompt.FormActionURL)
	if err != nil {
		return err
	}
	u, err := url.Parse(validated)
	if err != nil || u.Path != path || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("native password prompt must submit to its own page without query or fragment")
	}
	required := map[string]string{"siteid": page.SiteID, "classid": page.ClassID, "sid": page.SID}
	seen := make(map[string]bool)
	for _, field := range prompt.HiddenFields {
		if !nativeHiddenFieldName(field.Name) || !utf8.ValidString(field.Value) {
			return errors.New("native password prompt contains an invalid hidden field")
		}
		name := strings.ToLower(field.Name)
		if seen[name] {
			return errors.New("native password prompt contains duplicate hidden context")
		}
		seen[name] = true
		switch name {
		case "needpassword", "password", "logpass", "go", "g", "n":
			return errors.New("native password prompt cannot reflect credentials or submit controls")
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return errors.New("native password prompt contains an empty backend CSRF token")
			}
		case "backurl":
			if _, err := NativePageURL(field.Value); err != nil {
				return err
			}
		}
		if value, ok := required[name]; ok && (field.Name != name || field.Value != value) {
			return errors.New("native password prompt hidden context does not match the page")
		}
	}
	for name := range required {
		if !seen[name] {
			return errors.New("native password prompt hidden context is incomplete")
		}
	}
	return nil
}

func nativeHiddenFieldName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || !(c >= '0' && c <= '9' || c == '_' || c == '-')) {
			return false
		}
	}
	return true
}

type memberPasswordLabels struct {
	Title, Required, Rejected, Password, Confirm, CurrentIP, IPAdvice, DisableHint string
}

func memberPasswordLabelsFor(lang string) memberPasswordLabels {
	switch lang {
	case "0":
		return memberPasswordLabels{
			"\u8bf7\u8f93\u5165\u5bc6\u7801", "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a", "\u5bc6\u7801\u9519\u8bef\uff01",
			"\u8f93\u5165\u5bc6\u7801", "\u786e\u5b9a", "\u5f53\u524dIP", "\u5982\u679c\u603b\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u8bf7\u68c0\u67e5IP\u662f\u5426\u53d8\u5316\u3002",
			"\u7ba1\u7406\u5458\u53ef\u5c06 KL_WAPAdmin_NeedPassWord \u8bbe\u4e3a1\u5173\u95ed\u6b64\u786e\u8ba4\u3002",
		}
	case "1":
		return memberPasswordLabels{
			"\u8acb\u8f38\u5165\u5bc6\u78bc", "\u8acb\u8f38\u5165\u60a8\u7684\u5bc6\u78bc\uff1a", "\u5bc6\u78bc\u932f\u8aa4\uff01",
			"\u8f38\u5165\u5bc6\u78bc", "\u78ba\u5b9a", "\u7576\u524dIP", "\u5982\u679c\u7e3d\u662f\u63d0\u793a\u8f38\u5165\u5bc6\u78bc\uff0c\u8acb\u6aa2\u67e5IP\u662f\u5426\u8b8a\u5316\u3002",
			"\u7ba1\u7406\u54e1\u53ef\u5c07 KL_WAPAdmin_NeedPassWord \u8a2d\u70ba1\u95dc\u9589\u6b64\u78ba\u8a8d\u3002",
		}
	default:
		return memberPasswordLabels{
			"Enter your password", "Please enter your password:", "Incorrect password!", "Password", "Confirm", "Current IP",
			"If you are repeatedly asked for your password, check whether your IP changes.",
			"Administrators can set KL_WAPAdmin_NeedPassWord to 1 to disable this confirmation.",
		}
	}
}
