package frontend

import (
	"context"
	"errors"
	"io"
	"net/url"
	"reflect"
	"strings"
)

func CloneAdminClassDeleteGateView(source AdminClassDeleteGateView) AdminClassDeleteGateView {
	v := source
	v.PageContext = cloneAdminLayoutClassPageContext(source.PageContext)
	v.Message = cloneAdminLayoutClassContent(source.Message)
	v.Password = cloneMemberPasswordPrompt(source.Password)
	if source.Password != nil {
		v.Password.HiddenFields = adminLayoutClassKeepEmpty(source.Password.HiddenFields, v.Password.HiddenFields)
	}
	if source.CustomLayout != nil {
		p := *source.CustomLayout
		v.CustomLayout = &p
	}
	return v
}

func ValidateAdminClassDeleteGateView(v AdminClassDeleteGateView) error {
	if !v.Confirmed || !adminLayoutClassID(v.SiteID, true) || !adminLayoutClassID(v.ClassID, false) || !adminClassDeleteVersion(v.SourceVersion) || v.Message == nil {
		return errors.New("admin class deletion actual standalone gate required")
	}
	if err := adminLayoutClassScalar(reflect.ValueOf(v)); err != nil {
		return err
	}
	if _, err := adminLayoutClassRich(v.Message, v.PageContext); err != nil {
		return err
	}
	if err := adminClassDeleteLinkCheck(v.Home, "/wapindex.html", url.Values{"siteid": {v.SiteID}}); err != nil {
		return err
	}
	switch v.State {
	case AdminClassDeletePasswordRequired, AdminClassDeletePasswordRejected:
		if v.Return != (AdminClassDeleteLink{}) {
			return errors.New("admin class deletion password gate acquired return")
		}
		if err := validateMemberPasswordPrompt(v.Password, v.PageContext, adminClassDeletePath); err != nil {
			return err
		}
		if len(v.Password.ClientIP) > 128 {
			return errors.New("admin class deletion gate client IP oversized")
		}
		for _, field := range v.Password.HiddenFields {
			switch strings.ToLower(field.Name) {
			case "token", "session", "sessionid", "passwd":
				return errors.New("admin class deletion gate hidden credentials forbidden")
			}
		}
	case AdminClassDeleteAccessDenied:
		if v.Password != nil {
			return errors.New("admin class deletion denied tip acquired password form")
		}
		if v.Return.URL != "" {
			if err := adminLayoutClassRedirect(v.Return.URL); err != nil {
				return err
			}
			u, err := url.Parse(v.Return.URL)
			if err != nil {
				return err
			}
			q, err := url.ParseQuery(u.RawQuery)
			if err != nil || u.Path != adminClassDeletePath || q.Get("siteid") != v.SiteID || q.Get("classid") != v.ClassID {
				return errors.New("admin class deletion denied return target/context changed")
			}
		}
	default:
		return errors.New("admin class deletion unknown standalone gate state")
	}
	return nil
}

func RenderAdminClassDeleteGate(w io.Writer, ctx context.Context, source AdminClassDeleteGateView) error {
	if ctx == nil || w == nil {
		return errors.New("admin class deletion gate context/writer required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v := CloneAdminClassDeleteGateView(source)
	if err := ValidateAdminClassDeleteGateView(v); err != nil {
		return err
	}
	title := adminLayoutClassLang(v.Lang, "\u8bf7\u8f93\u5165\u5bc6\u7801", "show my password")
	if v.State == AdminClassDeleteAccessDenied {
		title = adminLayoutClassLang(v.Lang, "\u63d0\u793a\u4fe1\u606f", "show Tip")
	}
	chrome, err := newPageLayout(v.PageContext, title)
	if err != nil {
		return err
	}
	t, err := nativeAdminClassDeleteTemplate.Clone()
	if err != nil {
		return err
	}
	d := adminClassDeleteRenderData{AdminClassDeletePageView: AdminClassDeletePageView{PageContext: v.PageContext, Lang: v.Lang, SourceVersion: v.SourceVersion}, Chrome: chrome, Compact: v.SourceVersion == "1", FormID: "admin-class-delete-password-original-form", Gate: &v}
	var out layoutBuffer
	if err := renderNativeLayout(&out, t, "native_admin_class_delete.html", v.CustomLayout, nativeLayoutData{Layout: chrome, Page: d}); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
