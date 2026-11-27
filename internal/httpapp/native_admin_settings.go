package httpapp

import (
	"context"
	"net/http"
	"strconv"

	"kelin-go/internal/render"
)

func (s *NativeAdminSite) settingsTree(ctx context.Context, r *http.Request) (Response, error) {
	return s.settingsPresentation(ctx, r, false)
}

func (s *NativeAdminSite) settingsTip(ctx context.Context, r *http.Request) (Response, error) {
	return s.settingsPresentation(ctx, r, true)
}

// The desktop tree is navigation, not permission to read or change settings.
// Each destination retains its own authorization/password/CSRF checks.
func (s *NativeAdminSite) settingsPresentation(ctx context.Context, r *http.Request, tip bool) (Response, error) {
	if response, ok := nativeAdminMethod(r, http.MethodGet); !ok {
		return response, nil
	}
	page, err := s.open(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	actor, ok, err := s.identity(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !ok {
		return page.redirect("/admin/login.html"), nil
	}
	if actor.ManagerLevel != "00" && actor.ManagerLevel != "01" {
		return Response{Status: http.StatusForbidden, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Cache-Control": {"no-store"}}, Body: []byte("没有网站设置管理权限。")}, nil
	}
	body := render.NativeAdminSettingsTip()
	if !tip {
		links := map[string]render.NativeAdminSettingsCapability{
			"defaults": {URL: "/admin/sitedefaults.html", Registered: true},
			"tip":      {URL: "/admin/settingstip.html", Registered: true},
		}
		if s.layoutClassRoutes != nil && s.layoutClassRoutes.registered() {
			site, _, _ := nativeAdminLoginIdentity(page.session)
			sid, _ := page.session.GetString("Cache:SID")
			links["layout_one"] = render.NativeAdminSettingsCapability{URL: nativeAdminLayoutLink(NativeAdminWAPLayoutPath, strconv.FormatInt(site, 10), "0", "sid", sid).URL, Registered: true}
		}
		if !nativeMemberLoginMissing(s.dependencies.SiteInfo) {
			links["siteinfo"] = render.NativeAdminSettingsCapability{URL: "/admin/siteinfo.html", Registered: true}
		}
		if !nativeMemberLoginMissing(s.dependencies.RegistrationPolicy) {
			links["registration"] = render.NativeAdminSettingsCapability{URL: "/admin/sms_close.html", Registered: true}
		}
		if s.nativeDomainBound() {
			links["domain"] = render.NativeAdminSettingsCapability{URL: "/admin/domain.html", Registered: true}
		}
		if siteID, _, proved := nativeAdminLoginIdentity(page.session); proved {
			sid, _ := page.session.GetString("Cache:SID")
			if capability, ready := s.nativeAdminSettingsDesktopIdentityCapability(siteID, sid); ready {
				links["identities"] = capability
			}
		}

		if s.nativeCharReplaceBound() {
			links["replace"] = render.NativeAdminSettingsCapability{URL: "/admin/charreplace/list.html", Registered: true}
		}
		body = render.NativeAdminSettingsTree(render.NativeAdminSettingsScope{Links: links})
	}
	response := page.htmlResponse(body)
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
