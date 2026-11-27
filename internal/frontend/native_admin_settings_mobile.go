package frontend

import (
	"context"
	_ "embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

const AdminSettingsMobilePath = "/admin/basesitemodifywml.html"

// The backend supplies only the original allowlisted menu and actual page
// chrome. It retains the request, Session lease, gate and registration proof.
type AdminSettingsMobileView struct {
	PageContext
	CustomLayout  *NativePageLayout
	SourceVersion string
	Body          string
	Gate          *AdminLayoutClassGateView
}

//go:embed templates/native_admin_settings_mobile.html
var nativeAdminSettingsMobileTemplateSource string

func ValidateAdminSettingsMobileGate(p AdminLayoutClassGateView) error {
	if !p.Confirmed || !adminLayoutClassID(p.SiteID, true) || !adminLayoutClassID(p.ClassID, false) || p.SourceVersion == "" || len(p.SourceVersion) > 128 || p.Message == nil {
		return errors.New("mobile settings actual gate supply required")
	}
	for _, r := range p.SourceVersion {
		if unicode.IsControl(r) {
			return errors.New("mobile settings gate source version has control")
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
			return errors.New("mobile password gate acquired nonoriginal return")
		}
		if err := validateMemberPasswordPrompt(p.Password, p.PageContext, AdminSettingsMobilePath); err != nil {
			return err
		}
		if len(p.Password.ClientIP) > 128 {
			return errors.New("mobile password gate IP oversized")
		}
		for _, field := range p.Password.HiddenFields {
			switch strings.ToLower(field.Name) {
			case "token", "session", "sessionid", "passwd":
				return errors.New("mobile gate hidden credentials forbidden")
			}
		}
	case AdminLayoutClassAccessDenied:
		if p.Password != nil || p.CustomLayout != nil {
			return errors.New("mobile denied tip acquired private form/layout")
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
			if err != nil || u.Path != AdminSettingsMobilePath || q.Get("siteid") != p.SiteID || q.Get("classid") != p.ClassID {
				return errors.New("mobile denied return changed original target")
			}
		}
	default:
		return errors.New("mobile settings unknown gate state")
	}
	return nil
}

// Only the original menu's inert markup reaches template.HTML. Neither stored
// source HTML nor an arbitrary request fragment is accepted by this helper.
func validateAdminSettingsMobileBody(body string) error {
	if body == "" || len(body) > maxLayoutSource {
		return errors.New("mobile menu body missing or oversized")
	}
	z := html.NewTokenizer(strings.NewReader(body))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() == io.EOF {
				return nil
			}
			return z.Err()
		}
		if kind == html.TextToken {
			continue
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			return errors.New("mobile menu unsupported token")
		}
		token := z.Token()
		switch token.Data {
		case "div", "span", "a", "b", "br", "hr":
		default:
			return errors.New("mobile menu unsupported element")
		}
		for _, attr := range token.Attr {
			switch attr.Key {
			case "class", "data-settings-key", "role", "aria-disabled", "title":
			case "href":
				if token.Data != "a" {
					return errors.New("mobile menu misplaced URL")
				}
				if _, err := NativePageURL(attr.Val); err != nil {
					return err
				}
				if layoutURLHasLegacyTarget(attr.Val) {
					return errors.New("mobile menu legacy target")
				}
			default:
				return errors.New("mobile menu unsupported attribute")
			}
		}
	}
}

func RenderAdminSettingsMobile(w io.Writer, ctx context.Context, source AdminSettingsMobileView) error {
	if w == nil || ctx == nil {
		return errors.New("mobile settings render context/writer required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p := source
	p.PageContext = ClonePageContext(source.PageContext)
	if source.CustomLayout != nil {
		c := *source.CustomLayout
		p.CustomLayout = &c
	}
	title := "\u624b\u673a\u7ba1\u7406\u540e\u53f0"
	if source.Gate != nil {
		gate := CloneAdminLayoutClassGateView(*source.Gate)
		if p.Body != "" {
			return errors.New("mobile gate acquired ordinary menu")
		}
		if err := ValidateAdminSettingsMobileGate(gate); err != nil {
			return err
		}
		p.Gate, p.PageContext, p.SourceVersion, p.CustomLayout = &gate, gate.PageContext, gate.SourceVersion, gate.CustomLayout
		title = adminLayoutClassLang(gate.Lang, "\u8bf7\u8f93\u5165\u5bc6\u7801", "show my password")
		if gate.State == AdminLayoutClassAccessDenied {
			title = adminLayoutClassLang(gate.Lang, "\u63d0\u793a\u4fe1\u606f", "show Tip")
		}
	} else {
		if !adminLayoutClassID(p.SiteID, true) || !adminLayoutClassID(p.ClassID, false) || p.SourceVersion == "" || len(p.SourceVersion) > 128 {
			return errors.New("mobile settings actual display supply required")
		}
		for _, r := range p.SourceVersion {
			if unicode.IsControl(r) {
				return errors.New("mobile settings source version has control")
			}
		}
		if err := validateAdminSettingsMobileBody(p.Body); err != nil {
			return err
		}
	}
	chrome, err := newPageLayout(p.PageContext, title)
	if err != nil {
		return err
	}
	t, err := nativeAdminLayoutClassTemplate.Clone()
	if err != nil {
		return err
	}
	if _, err = t.Parse(nativeAdminSettingsMobileTemplateSource); err != nil {
		return err
	}
	d := struct {
		AdminSettingsMobileView
		Chrome        pageLayout
		Compact       bool
		Title, FormID string
		Menu          template.HTML
	}{p, chrome, p.SourceVersion == "1", title, "admin-wap-password-original-form", template.HTML(p.Body)}
	var out layoutBuffer
	if err = renderNativeLayout(&out, t, "native_admin_settings_mobile.html", p.CustomLayout, nativeLayoutData{Layout: chrome, Page: d}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
