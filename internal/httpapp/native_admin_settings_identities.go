package httpapp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/render"
)

// Navigation uses the already installed identity module, never a guessed path.
// The destination still performs its independent member/password authorization.
func (s *NativeAdminSite) nativeAdminSettingsIdentityURL(engine *gin.Engine, siteID int64) (*url.URL, bool) {
	if s == nil || engine == nil || s.registeredEngine != engine || siteID <= 0 || s.dependencies.Sessions == nil {
		return nil, false
	}
	module := s.dependencies.IdentityDefinitions
	if module == nil {
		return nil, false
	}
	module.mu.RLock()
	bound := module.engine == engine && module.definitions != nil && module.groupView != nil &&
		module.options.Definitions.Sessions == s.dependencies.Sessions && module.options.GroupView.Sessions == s.dependencies.Sessions
	module.mu.RUnlock()
	if !bound {
		return nil, false
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		found := false
		for _, route := range engine.Routes() {
			found = found || route.Method == method && route.Path == frontend.IdentityDefinitionsPath
		}
		if !found {
			return nil, false
		}
	}
	raw, ready := module.NativeAdminUserModifyIdentityManagementURL(siteID)
	if !ready {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || u.Path != frontend.IdentityDefinitionsPath {
		return nil, false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 3 || len(query["siteid"]) != 1 || len(query["classid"]) != 1 || len(query["systype"]) != 1 ||
		query.Get("siteid") != strconv.FormatInt(siteID, 10) || query.Get("classid") != "0" || query.Get("systype") != "card" {
		return nil, false
	}
	return u, true
}

func (s *NativeAdminSite) nativeAdminSettingsDesktopIdentityCapability(siteID int64, sid string) (render.NativeAdminSettingsCapability, bool) {
	if s == nil {
		return render.NativeAdminSettingsCapability{}, false
	}
	u, ready := s.nativeAdminSettingsIdentityURL(s.registeredEngine, siteID)
	if !ready || sid == "" || strings.ContainsAny(sid, "\x00\r\n\t\\") || strings.Contains(strings.ToLower(sid), ".aspx") {
		return render.NativeAdminSettingsCapability{}, false
	}
	query := u.Query()
	query.Set("sid", sid)
	u.RawQuery = query.Encode()
	return render.NativeAdminSettingsCapability{URL: u.String(), Registered: true,
		IdentityOwner: &render.NativeAdminSettingsIdentityOwner{SiteID: strconv.FormatInt(siteID, 10), SID: sid}}, true
}

func (s *NativeAdminSite) nativeAdminSettingsMobileIdentityCapability(engine *gin.Engine, siteID int64) (render.NativeAdminSettingsCapability, bool) {
	u, ready := s.nativeAdminSettingsIdentityURL(engine, siteID)
	if !ready {
		return render.NativeAdminSettingsCapability{}, false
	}
	// This exact original mobile menu line carries siteid+systype, not SID/classid.
	query := u.Query()
	query.Del("classid")
	u.RawQuery = query.Encode()
	return render.NativeAdminSettingsCapability{URL: u.String(), Registered: true}, true
}
