package frontend

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

var memberUserInfoImageNames = []string{"home.png", "fh.png", "guanzhu.png", "email.png", "mr.png", "mr-off.png", "miss.png", "miss-off.png", "ql.png", "haoy.png", "guangbo.png", "ziliao.png", "di.gif", "liuyan.gif", "bg.jpg"}

type MemberUserInfoFrontend struct{ service MemberUserInfoPageService }

func NewMemberUserInfoFrontend(service MemberUserInfoPageService) (*MemberUserInfoFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member userinfo service is required")
	}
	return &MemberUserInfoFrontend{service: service}, nil
}
func (f *MemberUserInfoFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native member userinfo service and engine are required")
	}
	routes := []nativeRoute{{http.MethodGet, MemberUserInfoPath, f.page}, {http.MethodPost, MemberUserInfoPath, f.page}, {http.MethodGet, MemberUserInfoStylesheetPath, memberUserInfoCSS}, {http.MethodGet, MemberUserInfoScriptPath, memberUserInfoJS}}
	for _, name := range memberUserInfoImageNames {
		name := name
		routes = append(routes, nativeRoute{http.MethodGet, MemberUserInfoAssetPath + name, func(c *gin.Context) { memberUserInfoImage(c, name) }})
	}
	if err := memberEditorPreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}
func memberUserInfoUnavailable(c *gin.Context) {
	unavailable(c, errors.New("native member userinfo unavailable"))
}
func memberUserInfoResource(c *gin.Context, path, mime string) {
	data, err := memberUserInfoAssets.ReadFile(path)
	if err != nil {
		memberUserInfoUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, mime, data)
}
func memberUserInfoCSS(c *gin.Context) {
	memberUserInfoResource(c, "assets/member-userinfo.css", "text/css; charset=utf-8")
}
func memberUserInfoJS(c *gin.Context) {
	memberUserInfoResource(c, "assets/member-userinfo.js", "application/javascript; charset=utf-8")
}
func memberUserInfoImage(c *gin.Context, name string) {
	mime := "image/png"
	if strings.HasSuffix(name, ".gif") {
		mime = "image/gif"
	} else if strings.HasSuffix(name, ".jpg") {
		mime = "image/jpeg"
	}
	memberUserInfoResource(c, "assets/member-userinfo/"+name, mime)
}
func memberUserInfoRedirectValid(target string, depth int) bool {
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
	if u.Path != MemberUserInfoPath && u.Path != MemberProfileViewPath && u.Path != MyFilePath && u.Path != LoginPath && u.Path != GeneralLoginPath && u.Path != "/wapindex.html" {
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
			if !memberUserInfoRedirectValid(values[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func memberUserInfoStatus(outcome MemberUserInfoOutcome, status int) bool {
	switch outcome {
	case MemberUserInfoReady, MemberUserInfoRewardNotice:
		return status == http.StatusOK
	case MemberUserInfoInvalid:
		return status == http.StatusBadRequest
	case MemberUserInfoMissing:
		return status == http.StatusNotFound
	case MemberUserInfoLocked:
		return status == http.StatusForbidden
	case MemberUserInfoDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberUserInfoPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}
func (f *MemberUserInfoFrontend) page(c *gin.Context) {
	result, err := f.service.LoadMemberUserInfoPage(c.Request.Context(), c.Request)
	if err != nil || !profileViewCookiesValid(result.SetCookies) {
		memberUserInfoUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberUserInfoView{}) || !memberUserInfoRedirectValid(result.RedirectURL, 0) {
			memberUserInfoUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !memberUserInfoStatus(result.View.Outcome, result.Status) {
		memberUserInfoUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberUserInfo(w, result.View); err != nil {
			return errors.New("native member userinfo presentation unavailable")
		}
		return nil
	})
}
