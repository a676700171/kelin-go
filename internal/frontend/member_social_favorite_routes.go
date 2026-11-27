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

type MemberSocialFavoriteFrontend struct {
	social   MemberSocialPageService
	favorite MemberFavoritePageService
}

func NewMemberSocialFavoriteFrontend(social MemberSocialPageService, favorite MemberFavoritePageService) (*MemberSocialFavoriteFrontend, error) {
	if nativeServiceMissing(social) || nativeServiceMissing(favorite) {
		return nil, errors.New("real member social and favorite services are required")
	}
	return &MemberSocialFavoriteFrontend{social: social, favorite: favorite}, nil
}
func memberSocialFavoritePreflight(r *gin.Engine, routes []nativeRoute) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("member social native route tree conflicts")
		}
	}()
	probe := gin.New()
	seen := map[string]bool{}
	noop := func(*gin.Context) {}
	for _, route := range r.Routes() {
		seen[route.Method+" "+route.Path] = true
		probe.Handle(route.Method, route.Path, noop)
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if seen[key] {
			return fmt.Errorf("member social native route already registered: %s", key)
		}
		seen[key] = true
		probe.Handle(route.method, route.path, noop)
	}
	return nil
}
func (f *MemberSocialFavoriteFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.social) || nativeServiceMissing(f.favorite) || r == nil {
		return errors.New("real member collection services and engine are required")
	}
	routes := []nativeRoute{}
	for _, kind := range []MemberSocialKind{MemberSocialList, MemberSocialRemark, MemberSocialDelete} {
		kind := kind
		path, _ := MemberSocialPath(kind)
		handler := func(c *gin.Context) { f.socialPage(c, kind) }
		routes = append(routes, nativeRoute{http.MethodGet, path, handler}, nativeRoute{http.MethodPost, path, handler})
	}
	for _, kind := range []MemberFavoriteKind{MemberFavoriteOverview, MemberFavoriteList, MemberFavoriteAdd, MemberFavoriteMove, MemberFavoriteDelete} {
		kind := kind
		path, _ := MemberFavoritePath(kind)
		handler := func(c *gin.Context) { f.favoritePage(c, kind) }
		routes = append(routes, nativeRoute{http.MethodGet, path, handler}, nativeRoute{http.MethodPost, path, handler})
	}
	routes = append(routes, nativeRoute{http.MethodGet, MemberSocialStylesheetPath, memberSocialFavoriteCSS})
	if err := memberSocialFavoritePreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}
func memberSocialFavoriteCSS(c *gin.Context) {
	b, err := memberSocialFavoriteAssets.ReadFile("assets/member-social-favorites.css")
	if err != nil {
		memberSocialFavoriteUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", b)
}
func memberSocialFavoriteUnavailable(c *gin.Context) {
	unavailable(c, errors.New("native member collection service unavailable"))
}
func memberSocialWriteGET(r *http.Request, kind MemberSocialKind) bool {
	action := r.URL.Query().Get("action")
	return kind == MemberSocialList && action == "addfriend" || kind == MemberSocialDelete && (action == "godel" || action == "godelall")
}
func memberFavoriteWriteGET(r *http.Request, kind MemberFavoriteKind) bool {
	action := r.URL.Query().Get("action")
	return kind == MemberFavoriteDelete && (action == "godel" || action == "godelall")
}
func memberSocialFavoriteStatus(outcome MemberSocialOutcome, status int) bool {
	switch outcome {
	case MemberSocialReady, MemberSocialConfirm, MemberSocialSucceeded, MemberSocialAdded:
		return status == http.StatusOK
	case MemberSocialInvalid:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case MemberSocialDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberSocialPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}
func memberSocialFavoriteRedirect(value string, depth int) bool {
	if depth > 2 {
		return false
	}
	native, err := NativePageURL(value)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.RawPath != "" || u.ForceQuery {
		return false
	}
	ok := u.Path == LoginPath || u.Path == GeneralLoginPath || u.Path == MyFilePath || u.Path == "/wapindex.html"
	for _, p := range []string{"/bbs/friendlist.html", "/bbs/friendlist_mod.html", "/bbs/friendlist_del.html", "/bbs/myfav.html", "/bbs/favlist.html", "/bbs/favlist_add.html", "/bbs/favlist_change.html", "/bbs/favlist_del.html"} {
		ok = ok || u.Path == p
	}
	if !ok {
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
		case "siteid", "classid", "friendtype", "favtypeid", "page", "id", "key":
		case "backurl":
			if !memberSocialFavoriteRedirect(v[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func (f *MemberSocialFavoriteFrontend) socialPage(c *gin.Context, kind MemberSocialKind) {
	var result MemberSocialResult
	var err error
	if c.Request.Method == http.MethodPost || memberSocialWriteGET(c.Request, kind) {
		result, err = f.social.SubmitMemberSocialPage(c.Request.Context(), c.Request, kind)
	} else {
		result, err = f.social.LoadMemberSocialPage(c.Request.Context(), c.Request, kind)
	}
	if err != nil {
		memberSocialFavoriteUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberSocialView{}) || !memberSocialFavoriteRedirect(result.RedirectURL, 0) {
			memberSocialFavoriteUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !memberSocialFavoriteStatus(result.View.Outcome, result.Status) {
		memberSocialFavoriteUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberSocial(w, result.View); err != nil {
			return errors.New("native member social view unavailable")
		}
		return nil
	})
}
func (f *MemberSocialFavoriteFrontend) favoritePage(c *gin.Context, kind MemberFavoriteKind) {
	var result MemberFavoriteResult
	var err error
	if c.Request.Method == http.MethodPost || memberFavoriteWriteGET(c.Request, kind) {
		result, err = f.favorite.SubmitMemberFavoritePage(c.Request.Context(), c.Request, kind)
	} else {
		result, err = f.favorite.LoadMemberFavoritePage(c.Request.Context(), c.Request, kind)
	}
	if err != nil {
		memberSocialFavoriteUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberFavoriteView{}) || !memberSocialFavoriteRedirect(result.RedirectURL, 0) {
			memberSocialFavoriteUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !memberSocialFavoriteStatus(result.View.Outcome, result.Status) {
		memberSocialFavoriteUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberFavorite(w, result.View); err != nil {
			return errors.New("native member favorite view unavailable")
		}
		return nil
	})
}
