package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// Parent-owned draft: call only after original display contracts and actual
// repository leases pass integration. This does not assemble or prove main.
func installNativeMemberAlbumRoutes(engine *gin.Engine, configuration httpapp.NativeMemberAlbumService) error {
	if engine == nil {
		return errors.New("native album engine is required")
	}
	service, e := httpapp.NewNativeMemberAlbumService(configuration)
	if e != nil {
		return e
	}
	pages := []frontend.MemberAlbumKind{frontend.MemberAlbumOverview, frontend.MemberAlbumList, frontend.MemberAlbumPublicList, frontend.MemberAlbumSearch, frontend.MemberAlbumDetail, frontend.MemberAlbumUpload, frontend.MemberAlbumEdit, frontend.MemberAlbumMove, frontend.MemberAlbumDelete, frontend.MemberAlbumCategories, frontend.MemberAlbumCategoryEdit, frontend.MemberAlbumCategoryDelete, frontend.MemberAlbumReplies, frontend.MemberAlbumResize}
	targets := []string{frontend.MemberAlbumStylesheetPath, frontend.MemberAlbumScriptPath, "/temp/picture/:file"}
	for _, kind := range pages {
		target, e := frontend.MemberAlbumPath(kind)
		if e != nil {
			return e
		}
		targets = append(targets, target)
	}
	for _, registered := range engine.Routes() {
		if registered.Method != http.MethodGet && registered.Method != http.MethodPost {
			continue
		}
		for _, target := range targets {
			if nativeAlbumRouteOverlap(registered.Path, target) {
				return errors.New("native album route collides with " + registered.Method + " " + registered.Path)
			}
		}
	}
	renderer, e := frontend.NewMemberAlbumFrontend(service)
	if e != nil {
		return e
	}
	// Added before this family's handlers: picDIY owns one lifecycle and can
	// emit the original binary response without rerunning the page loader.
	engine.Use(func(c *gin.Context) {
		if c.Request.URL.Path != frontend.MemberAlbumResizePath || c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost {
			c.Next()
			return
		}
		written, e := service.ServeNativeMemberAlbumResize(c.Writer, c.Request)
		if e != nil {
			_ = c.Error(e)
			if !written {
				http.Error(c.Writer, "native album operation unavailable", http.StatusServiceUnavailable)
			}
		}
		c.Abort()
	})
	if e := registerNativeAccountFrontendFamily(engine, renderer); e != nil {
		return e
	}
	return httpapp.RegisterNativeAlbumDownloads(engine, service.Downloads)
}

func nativeAlbumRouteOverlap(existing, target string) bool {
	if existing == target {
		return true
	}
	left, right := strings.Split(existing, "/"), strings.Split(target, "/")
	for i := 1; i < len(left) && i < len(right); i++ {
		if strings.HasPrefix(left[i], "*") || strings.HasPrefix(right[i], "*") {
			return true
		}
		if strings.HasPrefix(left[i], ":") || strings.HasPrefix(right[i], ":") {
			continue
		}
		if left[i] != right[i] {
			return false
		}
	}
	return len(left) == len(right)
}
