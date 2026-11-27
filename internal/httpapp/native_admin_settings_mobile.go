package httpapp

import (
	"bytes"
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/render"
)

func (owner *NativeAdminLayoutClassRegistrar) mobileRegistered() bool {
	if !owner.registered() {
		return false
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		found := false
		for _, route := range owner.engine.Routes() {
			found = found || route.Method == method && route.Path == NativeAdminWAPSettingsPath
		}
		if !found {
			return false
		}
	}
	return true
}

func (owner *NativeAdminLayoutClassRegistrar) mobileSettingsHandler(c *gin.Context) {
	response, err := owner.mobileSettings(c.Request.Context(), c.Request)
	if err != nil {
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("native mobile settings unavailable"))
		return
	}
	for name, values := range response.Header {
		for _, value := range values {
			c.Writer.Header().Add(name, value)
		}
	}
	c.Status(response.Status)
	_, _ = c.Writer.Write(response.Body)
}

func (owner *NativeAdminLayoutClassRegistrar) mobileSettings(ctx context.Context, r *http.Request) (out Response, err error) {
	if owner == nil || !owner.mobileRegistered() || owner.provider == nil || owner.provider.Class == nil || r == nil || r.URL == nil || r.URL.Path != NativeAdminWAPSettingsPath {
		return out, ErrNativeAdminWAPClass
	}
	raw, err := owner.provider.Class.resolveWAPClassPage(ctx, r, func(result *NativeAdminWAPClassPageResult) error {
		var e error
		out, e = owner.mobileSettingsResponse(ctx, result)
		return e
	})
	if err == nil && raw.Status == http.StatusUnsupportedMediaType {
		out = Response{Status: raw.Status, Header: http.Header{"Cache-Control": {"no-store"}}}
	}
	return out, err
}

// Invoked under the Class service's actual request Session lease, after the
// real Pages resolution and cookie manager gate. No request URL is rewritten.
func (owner *NativeAdminLayoutClassRegistrar) mobileSettingsResponse(ctx context.Context, result *NativeAdminWAPClassPageResult) (Response, error) {
	if result == nil || !owner.mobileRegistered() {
		return Response{}, ErrNativeAdminWAPClass
	}
	response := Response{Status: result.Status, Header: http.Header{"Cache-Control": {"no-store"}}}
	for _, cookie := range result.SetCookies {
		response.Header.Add("Set-Cookie", cookie)
	}
	if result.RedirectURL != "" {
		response.Header.Set("Location", result.RedirectURL)
		return response, nil
	}
	view := frontend.AdminSettingsMobileView{}
	if result.Gate != nil {
		gate := frontend.CloneAdminLayoutClassGateView(*result.Gate)
		view.Gate = &gate
	} else {
		if result.Status != http.StatusOK || result.resolved == nil || result.resolved.user == nil || result.resolved.envelope.Site == nil {
			return Response{}, ErrNativeAdminWAPClass
		}
		page := result.resolved
		if strconv.FormatInt(page.envelope.Site.SiteID, 10) != page.context.SiteID {
			return Response{}, ErrNativeAdminWAPClass
		}
		links := map[string]render.NativeAdminSettingsCapability{}
		links["layout_one"] = render.NativeAdminSettingsCapability{URL: nativeAdminLayoutLink(NativeAdminWAPLayoutPath, page.context.SiteID, "0", "sid", page.context.SID).URL, Registered: true,
			LayoutOwner: &render.NativeAdminSettingsLayoutOwner{SiteID: page.context.SiteID, SID: page.context.SID}}
		// These destinations already belong to this engine; unknown menu entries
		// stay visible but inert until their native route is actually installed.
		destinations := map[string]string{"web_login": "/admin/login.html", "defaults": "/admin/sitedefaults.html", "siteinfo": "/admin/siteinfo.html", "registration": "/admin/sms_close.html", "domain": "/admin/domain.html", "replace": "/admin/charreplace/list.html", "myfile": "/myfile.html", "home": "/wapindex.html"}
		for key, path := range destinations {
			for _, route := range owner.engine.Routes() {
				if route.Method == http.MethodGet && route.Path == path {
					links[key] = render.NativeAdminSettingsCapability{URL: nativeAdminLayoutLink(path, page.context.SiteID, "").URL, Registered: true}
					break
				}
			}
		}
		if capability, ready := owner.admin.nativeAdminSettingsMobileIdentityCapability(owner.engine, page.envelope.Site.SiteID); ready {
			links["identities"] = capability
		}
		view.PageContext, view.CustomLayout, view.SourceVersion = frontend.ClonePageContext(page.context), page.layout, page.display.Ver.String()
		view.Body = render.NativeAdminSettingsMobileBody(render.NativeAdminSettingsScope{Links: links})
	}
	var body bytes.Buffer
	if err := frontend.RenderAdminSettingsMobile(&body, ctx, view); err != nil {
		return Response{}, err
	}
	response.Header.Set("Content-Type", "text/html; charset=utf-8")
	response.Body = body.Bytes()
	return response, nil
}
