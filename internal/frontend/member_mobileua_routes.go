package frontend

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"

	"github.com/gin-gonic/gin"
)

type MemberMobileUAFrontend struct{ service MemberMobileUAPageService }

func NewMemberMobileUAFrontend(service MemberMobileUAPageService) (*MemberMobileUAFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native mobile UA detail/add service is required")
	}
	return &MemberMobileUAFrontend{service: service}, nil
}

func (f *MemberMobileUAFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native mobile UA service and engine are required")
	}
	routes := []nativeRoute{
		{http.MethodGet, MemberMobileUAViewPath, f.view}, {http.MethodPost, MemberMobileUAViewPath, f.view},
		{http.MethodGet, MemberMobileUAAddPath, f.add}, {http.MethodPost, MemberMobileUAAddPath, f.add},
		{http.MethodGet, MemberMobileUAStylesheetPath, memberMobileUACSS},
		{http.MethodGet, MemberMobileUAScriptPath, memberMobileUAJS},
	}
	if err := memberEditorPreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func memberMobileUAUnavailable(c *gin.Context) {
	unavailable(c, errors.New("native mobile UA unavailable"))
}
func memberMobileUAResource(c *gin.Context, path, mime string) {
	data, err := memberMobileUAAssets.ReadFile(path)
	if err != nil {
		memberMobileUAUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mime, data)
}
func memberMobileUACSS(c *gin.Context) {
	memberMobileUAResource(c, "assets/member-mobileua.css", "text/css; charset=utf-8")
}
func memberMobileUAJS(c *gin.Context) {
	memberMobileUAResource(c, "assets/member-mobileua.js", "application/javascript; charset=utf-8")
}

func memberMobileUAStatus(outcome MemberMobileUAOutcome, status int) bool {
	switch outcome {
	case MemberMobileUAForm, MemberMobileUAInvalid, MemberMobileUACommitted:
		return status == http.StatusOK
	case MemberMobileUAMissing:
		return status == http.StatusNotFound
	case MemberMobileUADenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberMobileUAPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}

func memberMobileUARedirectValid(target string) bool {
	u, err := url.Parse(target)
	if err != nil {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	if len(q["siteid"]) != 1 || !memberUserInfoID(q.Get("siteid"), false) || len(q["sid"]) != 1 {
		return false
	}
	return memberMobileUAURL(target, PageContext{SiteID: q.Get("siteid"), SID: q.Get("sid")}, q.Get("sid"), 0) == nil
}

func (f *MemberMobileUAFrontend) view(c *gin.Context) { f.page(c, MemberMobileUAViewKind) }
func (f *MemberMobileUAFrontend) add(c *gin.Context)  { f.page(c, MemberMobileUAAddKind) }
func (f *MemberMobileUAFrontend) page(c *gin.Context, kind MemberMobileUAKind) {
	var result MemberMobileUAResult
	var err error
	if kind == MemberMobileUAViewKind {
		result, err = f.service.LoadMemberMobileUAViewPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadMemberMobileUAAddPage(c.Request.Context(), c.Request)
	}
	if err != nil || !profileViewCookiesValid(result.SetCookies) {
		memberMobileUAUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberMobileUAView{}) || !memberMobileUARedirectValid(result.RedirectURL) {
			memberMobileUAUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !memberMobileUAStatus(result.View.Outcome, result.Status) {
		memberMobileUAUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberMobileUA(w, result.View); err != nil {
			return errors.New("native mobile UA presentation unavailable")
		}
		return nil
	})
}
