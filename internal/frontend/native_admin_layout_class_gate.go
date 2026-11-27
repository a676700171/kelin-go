package frontend

import (
	"context"
	"errors"
	"io"
	"net/url"
	"reflect"
	"strings"
	"unicode"
)

func CloneAdminLayoutClassGateView(source AdminLayoutClassGateView) AdminLayoutClassGateView {
	p := source
	p.PageContext = ClonePageContext(source.PageContext)
	p.Message = CloneHomepageContent(source.Message)
	p.Password = cloneMemberPasswordPrompt(source.Password)
	if source.CustomLayout != nil {
		c := *source.CustomLayout
		p.CustomLayout = &c
	}
	return p
}

func ValidateAdminLayoutClassGateView(kind AdminLayoutClassPageKind, p AdminLayoutClassGateView) error {
	if adminLayoutClassPath(kind) == "" || !p.Confirmed || !adminLayoutClassID(p.SiteID, true) || !adminLayoutClassID(p.ClassID, false) || p.SourceVersion == "" || len(p.SourceVersion) > 128 || p.Message == nil {
		return errors.New("admin layout actual standalone gate supply required")
	}
	for _, r := range p.SourceVersion {
		if unicode.IsControl(r) {
			return errors.New("admin layout gate source version has control")
		}
	}
	if err := adminLayoutClassScalar(reflect.ValueOf(p)); err != nil {
		return err
	}
	if _, err := adminLayoutClassRich(p.Message, p.PageContext); err != nil {
		return err
	}
	if err := adminLayoutClassLinkCheck(p.Home, "/wapindex.html", url.Values{"siteid": {p.SiteID}}); err != nil {
		return err
	}
	switch p.State {
	case AdminLayoutClassPasswordRequired, AdminLayoutClassPasswordRejected:
		if p.Return != (AdminLayoutClassLink{}) {
			return errors.New("admin layout password gate acquired nonoriginal return")
		}
		if err := validateMemberPasswordPrompt(p.Password, p.PageContext, adminLayoutClassPath(kind)); err != nil {
			return err
		}
		if len(p.Password.ClientIP) > 128 {
			return errors.New("admin layout password gate client IP oversized")
		}
		// Shared validation rejects credentials and their original renamed n
		// parameter. Do not reconstruct them from the request or echo passwords.
		for _, field := range p.Password.HiddenFields {
			switch strings.ToLower(field.Name) {
			case "token", "session", "sessionid", "passwd":
				return errors.New("admin layout gate hidden credentials forbidden")
			}
		}
	case AdminLayoutClassAccessDenied:
		if p.Password != nil {
			return errors.New("admin layout denied tip acquired password form")
		}
		if p.Return.URL != "" {
			if err := adminLayoutClassRedirect(p.Return.URL); err != nil {
				return err
			}
			u, err := url.Parse(p.Return.URL)
			if err != nil {
				return err
			}
			q, err := url.ParseQuery(u.RawQuery)
			if err != nil || q.Get("siteid") != p.SiteID {
				return errors.New("admin layout denied return site changed")
			}
			if kind == AdminLayoutClassLayout {
				if err := adminLayoutClassLinkCheck(p.Return, "/admin/basesitemodifywml.html", url.Values{"siteid": {p.SiteID}}); err != nil {
					return err
				}
			} else if u.Path != adminLayoutClassPath(kind) || q.Get("classid") != p.ClassID {
				return errors.New("admin layout denied return original target changed")
			}
		}
	default:
		return errors.New("admin layout unknown standalone gate state")
	}
	return nil
}

func RenderAdminLayoutClassGate(w io.Writer, ctx context.Context, kind AdminLayoutClassPageKind, source AdminLayoutClassGateView) error {
	if ctx == nil || w == nil {
		return errors.New("admin layout gate render context/writer required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p := CloneAdminLayoutClassGateView(source)
	if err := ValidateAdminLayoutClassGateView(kind, p); err != nil {
		return err
	}
	title := adminLayoutClassLang(p.Lang, "\u8bf7\u8f93\u5165\u5bc6\u7801", "show my password")
	if p.State == AdminLayoutClassAccessDenied {
		title = adminLayoutClassLang(p.Lang, "\u63d0\u793a\u4fe1\u606f", "show Tip")
	}
	chrome, err := newPageLayout(p.PageContext, title)
	if err != nil {
		return err
	}
	t, err := nativeAdminLayoutClassTemplate.Clone()
	if err != nil {
		return err
	}
	d := adminLayoutClassRenderData{AdminLayoutClassPageView: AdminLayoutClassPageView{PageContext: p.PageContext, Kind: kind, SourceVersion: p.SourceVersion, Lang: p.Lang}, Chrome: chrome, Compact: p.SourceVersion == "1", Gate: &p, Title: title, FormID: "admin-wap-password-original-form"}
	var out layoutBuffer
	if err = renderNativeLayout(&out, t, "native_admin_layout_class.html", p.CustomLayout, nativeLayoutData{Layout: chrome, Page: d}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
