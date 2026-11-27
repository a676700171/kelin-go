package frontend

import (
	"embed"
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

//go:embed assets/member-album.css assets/member-album.js
var memberAlbumAssets embed.FS

type MemberAlbumFrontend struct{ service MemberAlbumPageService }

func NewMemberAlbumFrontend(service MemberAlbumPageService) (*MemberAlbumFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member album service is required")
	}
	return &MemberAlbumFrontend{service: service}, nil
}

func (f *MemberAlbumFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native member album service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *MemberAlbumFrontend) nativeRoutes() []nativeRoute {
	pages := []struct {
		path string
		kind MemberAlbumKind
	}{
		{MemberAlbumOverviewPath, MemberAlbumOverview},
		{MemberAlbumListPath, MemberAlbumList},
		{MemberAlbumPublicListPath, MemberAlbumPublicList},
		{MemberAlbumSearchPath, MemberAlbumSearch},
		{MemberAlbumDetailPath, MemberAlbumDetail},
		{MemberAlbumUploadPath, MemberAlbumUpload},
		{MemberAlbumEditPath, MemberAlbumEdit},
		{MemberAlbumMovePath, MemberAlbumMove},
		{MemberAlbumDeletePath, MemberAlbumDelete},
		{MemberAlbumCategoriesPath, MemberAlbumCategories},
		{MemberAlbumCategoryEditPath, MemberAlbumCategoryEdit},
		{MemberAlbumCategoryDeletePath, MemberAlbumCategoryDelete},
		{MemberAlbumRepliesPath, MemberAlbumReplies},
		{MemberAlbumResizePath, MemberAlbumResize},
	}
	routes := make([]nativeRoute, 0, 2*len(pages)+2)
	for _, page := range pages {
		kind := page.kind
		routes = append(routes,
			nativeRoute{http.MethodGet, page.path, f.page(kind, false)},
			nativeRoute{http.MethodPost, page.path, f.page(kind, true)})
	}
	return append(routes,
		nativeRoute{http.MethodGet, MemberAlbumStylesheetPath, memberAlbumAsset("assets/member-album.css", "text/css; charset=utf-8")},
		nativeRoute{http.MethodGet, MemberAlbumScriptPath, memberAlbumAsset("assets/member-album.js", "application/javascript; charset=utf-8")})
}

func memberAlbumAsset(path, mime string) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, err := memberAlbumAssets.ReadFile(path)
		if err != nil {
			unavailable(c, err)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, mime, data)
	}
}

func (f *MemberAlbumFrontend) page(kind MemberAlbumKind, submit bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var result MemberAlbumResult
		var err error
		if submit {
			result, err = f.service.SubmitMemberAlbumPage(c.Request.Context(), c.Request, kind)
		} else {
			result, err = f.service.LoadMemberAlbumPage(c.Request.Context(), c.Request, kind)
		}
		if err != nil {
			unavailable(c, err)
			return
		}
		if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
			if !reflect.DeepEqual(result.View, MemberAlbumView{}) {
				unavailable(c, errors.New("native album redirect carries page data"))
				return
			}
			respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
			return
		}
		if result.View.Kind != kind || !memberAlbumStatusValid(result.View.Outcome, result.Status) {
			unavailable(c, errors.New("native album kind or status differs from real outcome"))
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
			return RenderMemberAlbum(w, result.View)
		})
	}
}

func memberAlbumStatusValid(outcome MemberAlbumOutcome, status int) bool {
	switch outcome {
	case MemberAlbumReady, MemberAlbumConfirm, MemberAlbumSuccess, MemberAlbumPasswordRequired:
		return status == http.StatusOK
	case MemberAlbumInvalid, MemberAlbumPasswordRejected:
		return status == http.StatusOK || status == http.StatusBadRequest
	case MemberAlbumDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberAlbumNotFound:
		return status == http.StatusNotFound
	case MemberAlbumPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}
