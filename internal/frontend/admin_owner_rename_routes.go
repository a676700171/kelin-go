package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type AdminOwnerRenameFrontend struct {
	page   AdminOwnerRenamePageService
	submit AdminOwnerRenameSubmitService
}

func NewAdminOwnerRenameFrontend(page AdminOwnerRenamePageService, submit AdminOwnerRenameSubmitService) (*AdminOwnerRenameFrontend, error) {
	if nativeServiceMissing(page) || nativeServiceMissing(submit) {
		return nil, errors.New("both native owner rename page and submit services are required")
	}
	return &AdminOwnerRenameFrontend{page: page, submit: submit}, nil
}

func adminOwnerRenameRouteOverlap(existing, target string) bool {
	old, next := strings.Split(existing, "/"), strings.Split(target, "/")
	for i, segment := range old {
		if strings.HasPrefix(segment, "*") {
			return true
		}
		if i >= len(next) || segment != next[i] && !strings.HasPrefix(segment, ":") {
			return false
		}
	}
	return len(old) == len(next)
}

func (f *AdminOwnerRenameFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.page) || nativeServiceMissing(f.submit) || r == nil {
		return errors.New("native owner rename services and engine are required")
	}
	routes := []nativeRoute{
		{http.MethodGet, AdminOwnerRenamePath, f.rename},
		{http.MethodPost, AdminOwnerRenamePath, f.rename},
		{http.MethodGet, AdminOwnerRenameStylesheetPath, adminOwnerRenameStylesheet},
	}
	// The existing Site owns common CSS/header assets. Preflight our complete
	// literal batch, including existing wildcard overlaps, before adding a route.
	for _, existing := range r.Routes() {
		for _, route := range routes {
			if existing.Method == route.method && adminOwnerRenameRouteOverlap(existing.Path, route.path) {
				return fmt.Errorf("native owner rename route conflicts: %s %s", route.method, route.path)
			}
		}
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func adminOwnerRenameStylesheet(c *gin.Context) {
	data, err := adminOwnerRenameFiles.ReadFile("assets/admin_owner_rename.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func adminOwnerRenameStatusMatches(outcome AdminOwnerRenameOutcome, status int) bool {
	switch outcome {
	case AdminOwnerRenameFormReady, AdminOwnerRenameUpdated, AdminOwnerRenamePasswordRequired:
		return status == http.StatusOK
	case AdminOwnerRenamePasswordRejected:
		return status == http.StatusOK || status == http.StatusForbidden
	case AdminOwnerRenameScopeDenied:
		return status == http.StatusOK || status == http.StatusForbidden
	case AdminOwnerRenameDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case AdminOwnerRenamePending:
		return status == http.StatusServiceUnavailable
	case AdminOwnerRenameReviewRequired:
		return status == http.StatusConflict || status == http.StatusServiceUnavailable
	default:
		return false
	}
}

func (f *AdminOwnerRenameFrontend) rename(c *gin.Context) {
	var result AdminOwnerRenameResult
	var err error
	if c.Request.Method == http.MethodPost {
		result, err = f.submit.SubmitAdminOwnerRenamePage(c.Request.Context(), c.Request)
	} else {
		result, err = f.page.LoadAdminOwnerRenamePage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, AdminOwnerRenameView{}) {
			unavailable(c, errors.New("owner rename redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !adminOwnerRenameStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("owner rename outcome/status mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderAdminOwnerRename(w, result.View)
	})
}
