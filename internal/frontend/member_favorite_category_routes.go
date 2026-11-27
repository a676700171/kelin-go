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

type MemberFavoriteCategoryFrontend struct {
	service MemberFavoriteCategoryPageService
}

func NewMemberFavoriteCategoryFrontend(service MemberFavoriteCategoryPageService) (*MemberFavoriteCategoryFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real member favorite category service is required")
	}
	return &MemberFavoriteCategoryFrontend{service: service}, nil
}

func (f *MemberFavoriteCategoryFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("real member favorite category service and engine are required")
	}
	routes := []nativeRoute{}
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify, MemberFavoriteCategoryDelete} {
		kind := kind
		path, _ := MemberFavoriteCategoryPath(kind)
		handler := func(c *gin.Context) { f.page(c, kind) }
		routes = append(routes, nativeRoute{http.MethodGet, path, handler}, nativeRoute{http.MethodPost, path, handler})
	}
	routes = append(routes, nativeRoute{http.MethodGet, MemberFavoriteCategoryStylesheetPath, memberFavoriteCategoryCSS})
	if err := memberSocialFavoritePreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func memberFavoriteCategoryCSS(c *gin.Context) {
	b, err := memberFavoriteCategoryAssets.ReadFile("assets/member-favorite-categories.css")
	if err != nil {
		memberSocialFavoriteUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", b)
}

func memberFavoriteCategoryWriteGET(r *http.Request, kind MemberFavoriteCategoryKind) bool {
	action := r.URL.Query().Get("action")
	return kind == MemberFavoriteCategoryDelete && (action == "godel" || action == "godelall")
}

func memberFavoriteCategoryStatus(outcome MemberFavoriteCategoryOutcome, status int) bool {
	switch outcome {
	case MemberFavoriteCategoryReady, MemberFavoriteCategoryConfirm, MemberFavoriteCategoryAdded, MemberFavoriteCategoryModified, MemberFavoriteCategoryDeleted:
		return status == http.StatusOK
	case MemberFavoriteCategoryInvalid:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case MemberFavoriteCategoryDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberFavoriteCategoryPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}

func memberFavoriteCategoryRedirect(value string, depth int) bool {
	if depth > 2 {
		return false
	}
	native, err := NativePageURL(value)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || u.Path != strings.ToLower(u.Path) {
		return false
	}
	allowed := u.Path == LoginPath || u.Path == GeneralLoginPath || u.Path == MyFilePath || u.Path == "/wapindex.html" || u.Path == "/bbs/myfav.html"
	for _, kind := range []MemberFavoriteCategoryKind{MemberFavoriteCategoryAdmin, MemberFavoriteCategoryModify, MemberFavoriteCategoryDelete} {
		path, _ := MemberFavoriteCategoryPath(kind)
		allowed = allowed || u.Path == path
	}
	if !allowed {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k, v := range q {
		if k != strings.ToLower(k) || len(v) != 1 {
			return false
		}
		switch k {
		case "siteid", "classid", "id", "page", "favtypeid":
		case "backurl":
			if !memberFavoriteCategoryRedirect(v[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (f *MemberFavoriteCategoryFrontend) page(c *gin.Context, kind MemberFavoriteCategoryKind) {
	var result MemberFavoriteCategoryResult
	var err error
	if c.Request.Method == http.MethodPost || memberFavoriteCategoryWriteGET(c.Request, kind) {
		result, err = f.service.SubmitMemberFavoriteCategoryPage(c.Request.Context(), c.Request, kind)
	} else {
		result, err = f.service.LoadMemberFavoriteCategoryPage(c.Request.Context(), c.Request, kind)
	}
	if err != nil {
		memberSocialFavoriteUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberFavoriteCategoryView{}) || !memberFavoriteCategoryRedirect(result.RedirectURL, 0) {
			memberSocialFavoriteUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !memberFavoriteCategoryStatus(result.View.Outcome, result.Status) {
		memberSocialFavoriteUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberFavoriteCategory(w, result.View); err != nil {
			return errors.New("native member favorite category view unavailable")
		}
		return nil
	})
}
