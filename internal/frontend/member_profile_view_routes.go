package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type MemberProfileViewFrontend struct{ service MemberProfileViewPageService }

func NewMemberProfileViewFrontend(service MemberProfileViewPageService) (*MemberProfileViewFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native profile details reader is required")
	}
	return &MemberProfileViewFrontend{service: service}, nil
}

func (f *MemberProfileViewFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native profile details reader and engine are required")
	}
	routes := []nativeRoute{
		{http.MethodGet, MemberProfileViewPath, f.page},
		{http.MethodPost, MemberProfileViewPath, f.page},
		{http.MethodGet, MemberProfileViewStylesheetPath, memberProfileViewStylesheet},
	}
	existing := map[string]bool{}
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native profile details route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func memberProfileViewUnavailable(c *gin.Context) {
	// Raw service errors can contain private profile/request data.
	unavailable(c, errors.New("native profile details reader unavailable"))
}

func memberProfileViewStylesheet(c *gin.Context) {
	data, err := memberProfileViewAssets.ReadFile("assets/member-profile-view.css")
	if err != nil {
		memberProfileViewUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func profileViewCookiesValid(cookies []string) bool {
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie, "\r\n") {
			return false
		}
		if _, err := http.ParseSetCookie(cookie); err != nil {
			return false
		}
	}
	return true
}

func profileViewRedirectValid(target string, depth int) bool {
	if depth > 2 {
		return false
	}
	native, err := NativePageURL(target)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return false
	}
	if u.Path != LoginPath && u.Path != GeneralLoginPath && u.Path != MyFilePath &&
		u.Path != "/wapindex.html" && u.Path != "/bbs/userinfo.html" && u.Path != MemberProfileViewPath {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range query {
		if len(values) != 1 {
			return false
		}
		switch key {
		case "siteid", "classid", "touserid":
		case "backurl":
			if !profileViewRedirectValid(values[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func profileViewStatusMatches(outcome MemberProfileViewOutcome, status int) bool {
	switch outcome {
	case MemberProfileViewReady:
		return status == http.StatusOK
	case MemberProfileViewDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberProfileViewNotFound:
		return status == http.StatusNotFound
	case MemberProfileViewInvalid:
		return status == http.StatusBadRequest
	case MemberProfileViewLocked:
		return status == http.StatusForbidden
	case MemberProfileViewPending:
		return status == http.StatusServiceUnavailable
	default:
		return false
	}
}

func (f *MemberProfileViewFrontend) page(c *gin.Context) {
	result, err := f.service.LoadMemberProfileViewPage(c.Request.Context(), c.Request)
	if err != nil || !profileViewCookiesValid(result.SetCookies) {
		memberProfileViewUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberProfileView{}) || !profileViewRedirectValid(result.RedirectURL, 0) {
			memberProfileViewUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !profileViewStatusMatches(result.View.Outcome, result.Status) {
		memberProfileViewUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberProfileView(w, result.View); err != nil {
			return errors.New("native profile details presentation unavailable")
		}
		return nil
	})
}
