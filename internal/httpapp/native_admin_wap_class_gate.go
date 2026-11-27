package httpapp

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeAdminWAPPageKind(path string) frontend.AdminLayoutClassPageKind {
	switch path {
	case NativeAdminWAPLayoutPath:
		return frontend.AdminLayoutClassLayout
	case NativeAdminWAPClassAddPath:
		return frontend.AdminLayoutClassAdd
	case NativeAdminWAPClassModifyPath:
		return frontend.AdminLayoutClassModify
	}
	return ""
}

func nativeAdminWAPGateSecret(name string) bool {
	switch strings.ToLower(name) {
	case "needpassword", "password", "logpass", "passwd", "n", "token", "session", "sessionid", "go", "g", "f":
		return true
	}
	return false
}

func nativeAdminWAPGateFieldName(name string) bool {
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

// Use the already parsed actual Query then Form snapshot (the original
// GetUrlQueryString order). No Body read, synthetic CSRF or credential echo.
func nativeAdminWAPGateFields(page nativeMemberResolvedPage, values legacy.RequestValues) ([]frontend.NativeHiddenField, error) {
	fields := []frontend.NativeHiddenField{{Name: "siteid", Value: page.context.SiteID}, {Name: "classid", Value: page.context.ClassID}, {Name: "sid", Value: page.context.SID}}
	seen := map[string]bool{"siteid": true, "classid": true, "sid": true}
	for _, collection := range []legacy.Values{values.Query, values.Form} {
		for _, parameter := range collection {
			if parameter.Name == nil {
				continue
			}
			name := parameter.Name.String()
			lower := strings.ToLower(name)
			if seen[lower] || nativeAdminWAPGateSecret(lower) {
				continue
			}
			if !nativeAdminWAPGateFieldName(name) {
				return nil, ErrNativeAdminWAPClass
			}
			seen[lower] = true
			value, err := page.filter.ToHtm(parameter.Value)
			if err != nil {
				return nil, err
			}
			text := value.String()
			if !utf8.ValidString(text) || lower == "csrf" && strings.TrimSpace(text) == "" {
				return nil, ErrNativeAdminWAPClass
			}
			if lower == "backurl" {
				text, err = nativeAdminWAPGateBackURL(text, page.context.SiteID, 0)
				if err != nil {
					return nil, err
				}
			}
			fields = append(fields, frontend.NativeHiddenField{Name: name, Value: text})
		}
	}
	return fields, nil
}

func nativeAdminWAPGateBackURL(raw, site string, depth int) (string, error) {
	if depth > 4 {
		return "", ErrNativeAdminWAPClass
	}
	raw = strings.ReplaceAll(raw, "&amp;", "&")
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || u.ForceQuery {
		return "", ErrNativeAdminWAPClass
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	// Only proven original page destinations are migrated. Unknown ASPX is
	// rejected, not executed or sent to a compatibility runtime.
	if strings.Contains(strings.ToLower(u.Path), ".aspx") {
		paths := map[string]string{
			"/hjw/wapindexeditwap.aspx":   NativeAdminWAPLayoutPath,
			"/hjw/addclasswap.aspx":       NativeAdminWAPClassAddPath,
			"/hjw/modifyclasswap.aspx":    NativeAdminWAPClassModifyPath,
			"/hjw/basesitemodifywml.aspx": "/admin/basesitemodifywml.html",
			"/wapindex.aspx":              "/wapindex.html", "/waplogin.aspx": "/waplogin.html",
		}
		target := paths[strings.ToLower(u.Path)]
		if target == "" {
			return "", ErrNativeAdminWAPClass
		}
		u.Path = target
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != site {
		return "", ErrNativeAdminWAPClass
	}
	for name, items := range q {
		lower := strings.ToLower(name)
		if (lower == "siteid" || lower == "classid") && (name != lower || len(items) != 1) {
			return "", ErrNativeAdminWAPClass
		}
		if nativeAdminWAPGateSecret(lower) || lower == "sid" || lower == "csrf" {
			return "", ErrNativeAdminWAPClass
		}
		if lower == "backurl" {
			if name != lower || len(items) != 1 {
				return "", ErrNativeAdminWAPClass
			}
			value, e := nativeAdminWAPGateBackURL(items[0], site, depth+1)
			if e != nil {
				return "", e
			}
			q.Set(name, value)
		}
	}
	u.RawQuery = q.Encode()
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

func nativeAdminWAPOriginalReturn(page nativeMemberResolvedPage, values legacy.RequestValues, path string) (frontend.AdminLayoutClassLink, error) {
	if path == NativeAdminWAPLayoutPath {
		return nativeAdminLayoutLink("/admin/basesitemodifywml.html", page.context.SiteID, ""), nil
	}
	if nativeAdminWAPPageKind(path) == "" && path != NativeAdminWAPSettingsPath {
		return frontend.AdminLayoutClassLink{}, ErrNativeAdminWAPClass
	}
	fields, err := nativeAdminWAPGateFields(page, values)
	if err != nil {
		return frontend.AdminLayoutClassLink{}, err
	}
	q := url.Values{}
	for _, field := range fields {
		if field.Name == "sid" || strings.EqualFold(field.Name, "csrf") {
			continue
		}
		q.Set(field.Name, field.Value)
	}
	return frontend.AdminLayoutClassLink{URL: path + "?" + q.Encode()}, nil
}

func nativeAdminWAPGateView(page nativeMemberResolvedPage, values legacy.RequestValues, path string, state frontend.AdminLayoutClassGateState, message string, originalReturn bool) (*frontend.AdminLayoutClassGateView, error) {
	kind := nativeAdminWAPPageKind(path)
	if kind == "" && path != NativeAdminWAPSettingsPath || message == "" {
		return nil, ErrNativeAdminWAPClass
	}
	gate := frontend.AdminLayoutClassGateView{PageContext: frontend.ClonePageContext(page.context), State: state,
		SourceVersion: page.display.Ver.String(), Confirmed: true, Message: nativeAdminWAPGateMessage(state, message),
		Home: nativeAdminLayoutLink("/wapindex.html", page.context.SiteID, "")}
	if state == frontend.AdminLayoutClassAccessDenied {
		// Latest pinned ShowWEB_list returns empty. This is the actual list-tip
		// selection, not the view layout previously selected for an admitted page.
		gate.CustomLayout = nil
		if originalReturn {
			var err error
			gate.Return, err = nativeAdminWAPOriginalReturn(page, values, path)
			if err != nil {
				return nil, err
			}
		}
	} else if state == frontend.AdminLayoutClassPasswordRequired || state == frontend.AdminLayoutClassPasswordRejected {
		fields, err := nativeAdminWAPGateFields(page, values)
		if err != nil {
			return nil, err
		}
		gate.CustomLayout = page.layout
		gate.Password = &frontend.MemberPasswordPrompt{FormActionURL: path, HiddenFields: fields, ClientIP: page.ip,
			ShowDisableHint: page.user != nil && (page.user.ManagerLevel == "00" || page.user.ManagerLevel == "01")}
	} else {
		return nil, ErrNativeAdminWAPClass
	}
	var validation error
	if path == NativeAdminWAPSettingsPath {
		validation = frontend.ValidateAdminSettingsMobileGate(gate)
	} else {
		validation = frontend.ValidateAdminLayoutClassGateView(kind, gate)
	}
	if validation != nil {
		return nil, errors.Join(ErrNativeAdminWAPClass, validation)
	}
	cloned := frontend.CloneAdminLayoutClassGateView(gate)
	return &cloned, nil
}

func nativeAdminWAPGateMessage(state frontend.AdminLayoutClassGateState, message string) *frontend.HomepageContent {
	if state == frontend.AdminLayoutClassPasswordRejected && message == "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>" {
		return &frontend.HomepageContent{Template: "<b>{{.Values.gate}}</b><br>", Values: map[string]string{"gate": "\u5bc6\u7801\u9519\u8bef\uff01"}, Lists: map[string][]frontend.HomepageItem{}}
	}
	message = strings.ReplaceAll(strings.ReplaceAll(message, "\r\n", "\n"), "\n", "<br/>")
	return nativeAdminLayoutErrorContent(message)
}
