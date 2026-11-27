package httpapp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type desktopAdminResponseFlow func(context.Context, *http.Request) (Response, error)

func desktopAdminRoutes(login LoginFlow) map[string]desktopAdminResponseFlow {
	routes := make(map[string]desktopAdminResponseFlow)
	if flow, ok := login.(interface {
		ServeAdminSiteBaseTree(context.Context, *http.Request) (Response, error)
		ServeAdminSessionTimeout(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/sitebasetree.html"] = flow.ServeAdminSiteBaseTree
		routes["/admin/sessiontimeout.html"] = flow.ServeAdminSessionTimeout
	}
	if flow, ok := login.(interface {
		ServeAdminLogout(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/logout.html"] = flow.ServeAdminLogout
	}
	if flow, ok := login.(interface {
		ServeAdminSiteInfo(context.Context, *http.Request) (Response, error)
		ServeAdminSiteDefaults(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/siteinfo.html"] = flow.ServeAdminSiteInfo
		routes["/admin/sitedefaults.html"] = flow.ServeAdminSiteDefaults
	}
	if flow, ok := login.(interface {
		ServeAdminUserManage(context.Context, *http.Request) (Response, error)
		ServeAdminUserModify(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/usermanage.html"] = flow.ServeAdminUserManage
		routes["/admin/usermodify.html"] = flow.ServeAdminUserModify
	}
	if flow, ok := login.(interface {
		ServeAdminForum(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/forum.html"] = flow.ServeAdminForum
	}
	if flow, ok := login.(interface {
		ServeAdminForumEdit(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/bbs/adduser.html"] = flow.ServeAdminForumEdit
	}
	if flow, ok := login.(interface {
		ServeAdminWapRegSite(context.Context, *http.Request) (Response, error)
		ServeAdminWapReg(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/admin_wapregsite.html"] = flow.ServeAdminWapRegSite
		routes["/admin/admin_wapreg.html"] = flow.ServeAdminWapReg
	}
	if flow, ok := login.(interface {
		ServeAdminWebSettings(context.Context, *http.Request) (Response, error)
	}); ok {
		routes["/admin/modifyadminsite.html"] = flow.ServeAdminWebSettings
	}
	return routes
}

func serveDesktopAdminResult(c *gin.Context, serve desktopAdminResponseFlow) {
	result, err := serve(c.Request.Context(), c.Request)
	if err != nil {
		recordLegacyRequestError(c, c.Request.URL.Path, "desktop-admin", err)
	}
	if err != nil || result.Status < 200 || result.Status > 599 {
		unavailable(c)
		return
	}
	for name, values := range result.Header {
		c.Writer.Header()[name] = append([]string(nil), values...)
	}
	c.Data(result.Status, result.Header.Get("Content-Type"), result.Body)
	c.Abort()
}

func registerDesktopAdmin(r *gin.Engine, login LoginFlow) {
	for path, serve := range desktopAdminRoutes(login) {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r.Handle(method, path, func(c *gin.Context) { serveDesktopAdminResult(c, serve) })
		}
	}
}

func serveDesktopAdminCaseVariant(login LoginFlow, c *gin.Context) bool {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost {
		return false
	}
	serve := desktopAdminRoutes(login)[strings.ToLower(c.Request.URL.Path)]
	if serve == nil {
		return false
	}
	serveDesktopAdminResult(c, serve)
	return true
}
