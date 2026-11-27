package httpapp

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeIdentityDefinitions = errors.New("native identity definitions dependencies or admission are unavailable")

type NativeIdentityDefinitionsNavigation struct {
	LegacyAdminPath, AdminReturnPath string
	Targets                          NativeHomepageModuleTargetSource
	Installed                        func(context.Context, string) (bool, error)
}

func (n NativeIdentityDefinitionsNavigation) target(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	return n.targetInner(ctx, raw, page, false)
}

func (n NativeIdentityDefinitionsNavigation) targetInner(ctx context.Context, raw string, page frontend.PageContext, nested bool) (string, error) {
	u, err := url.Parse(strings.ReplaceAll(raw, "&amp;", "&"))
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\x00\r\n") {
		return "", ErrNativeIdentityDefinitions
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	switch strings.ToLower(u.Path) {
	case "/" + strings.ToLower(strings.Trim(n.LegacyAdminPath, "/")) + "/basesitemodifywml.aspx":
		u.Path = n.AdminReturnPath
	case "/wapindex.aspx":
		u.Path = frontend.HomepagePath
	case "/bbs/smalltypelist.aspx":
		u.Path = frontend.IdentityDefinitionsPath
	case "/bbs/smalltypelist_mod.aspx":
		u.Path = frontend.IdentityDefinitionsModifyPath
	case "/bbs/smalltypelist_del.aspx":
		u.Path = frontend.IdentityDefinitionsDeletePath
	case "/bbs/smalltypelist_color.aspx":
		u.Path = frontend.IdentityDefinitionsColorPath
	case "/bbs/togroupinfo.aspx":
		u.Path = NativeGroupInfoPath
	case "/bbs/togroupview.aspx":
		u.Path = frontend.GroupViewPermissionPath
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for key, values := range query {
		name := strings.ToLower(key)
		if seen[name] || len(values) != 1 || strings.ContainsAny(values[0], "\x00\r\n") {
			return "", ErrNativeIdentityDefinitions
		}
		seen[name] = true
		switch name {
		case "sid":
			if values[0] != "" && values[0] != page.SID {
				return "", ErrNativeIdentityDefinitions
			}
			delete(query, key)
		case "siteid":
			if key != "siteid" || values[0] != page.SiteID {
				return "", ErrNativeIdentityDefinitions
			}
		case "csrf", "csrftoken", "token", "password", "passwd", "changepw", "logpass", "needpassword", "secret", "session", "sessionid":
			return "", ErrNativeIdentityDefinitions
		case "backurl", "return":
			if nested {
				return "", ErrNativeIdentityDefinitions
			}
			value, e := n.targetInner(ctx, values[0], page, true)
			if e != nil {
				return "", e
			}
			query.Set(key, value)
		case "action":
			switch values[0] {
			case "goadd", "gomod", "goaddinfo", "godel", "godelall":
				return "", ErrNativeIdentityDefinitions
			}
		}
	}
	query.Set("siteid", page.SiteID)
	u.RawQuery = query.Encode()
	if strings.HasSuffix(strings.ToLower(u.Path), ".aspx") {
		if n.Targets == nil {
			return "", ErrNativeIdentityDefinitions
		}
		mapped, e := n.Targets.ResolveNativeHomepageModuleTarget(ctx, u.String(), page)
		if e != nil {
			return "", e
		}
		mappedURL, e := url.Parse(mapped)
		if e != nil || strings.HasSuffix(strings.ToLower(mappedURL.Path), ".aspx") {
			return "", ErrNativeIdentityDefinitions
		}
		// A mapper is a capability producer, not an exemption from query checks.
		return n.targetInner(ctx, mapped, page, nested)
	}
	if _, err := frontend.NativePageURL(u.String()); err != nil {
		return "", err
	}
	if u.Query().Get("siteid") != page.SiteID || n.Installed == nil {
		return "", ErrNativeIdentityDefinitions
	}
	ok, err := n.Installed(ctx, u.Path)
	if err != nil || !ok {
		return "", errors.Join(ErrNativeIdentityDefinitions, err)
	}
	return u.String(), nil
}

func (n NativeIdentityDefinitionsNavigation) back(ctx context.Context, page nativeMemberResolvedPage, values legacy.RequestValues) (string, error) {
	back := values.Query.Get("backurl")
	if len(back) == 0 {
		back = values.Form.Get("backurl")
	}
	if len(back) == 0 {
		back = legacy.TextFromString(strings.Trim(n.LegacyAdminPath, "/") + "/basesitemodifywml.aspx?siteid=" + page.context.SiteID)
	}
	filtered, err := page.filter.ToHtm(back)
	if err != nil {
		return "", err
	}
	decoded, err := legacy.ReferenceURLDecode(filtered)
	if err != nil {
		return "", err
	}
	converted, err := auth.AdminLayoutURLtoWAP(decoded)
	if err != nil {
		return "", err
	}
	return n.target(ctx, converted.String(), page.context)
}

func nativeIdentityDefinitionsURL(path string, page frontend.PageContext, extra url.Values) string {
	query := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
	for key, values := range extra {
		query[key] = values
	}
	return path + "?" + query.Encode()
}
