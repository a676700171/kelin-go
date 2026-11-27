package frontend

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type ClanFrontend struct{ service ClanPageService }

func NewClanFrontend(service ClanPageService) (*ClanFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("clan actual original provider/converter required")
	}
	return &ClanFrontend{service: service}, nil
}

func clanHasPost(k ClanPageKind) bool {
	switch k {
	case ClanCreate, ClanJoin, ClanSetup, ClanDissolve, ClanDeleteMember, ClanQuit, ClanArenaChat,
		ClanChat, ClanPrivateChat, ClanBuyMembers, ClanBuyPower,
		ClanBuyAdminPower, ClanConfig:
		return true
	}
	return false
}

var clanCaseAliases = map[ClanPageKind][]string{
	ClanList: {"Book_List"}, ClanCreate: {"addClan"}, ClanJoin: {"joinClan"},
	ClanSetup: {"setClan"}, ClanMembers: {"user_List"}, ClanRequests: {"user_join_List"},
	ClanArena: {"user_pk_List"}, ClanBuyMembers: {"buyMember"},
	ClanBuyAdminPower: {"buyPowerAdmin"}, ClanConfig: {"ClassConfigAll", "classconfigALL"},
}

func (f *ClanFrontend) nativeRoutes() []nativeRoute {
	var routes []nativeRoute
	for _, kind := range clanKinds {
		k := kind
		h := func(c *gin.Context) { f.page(c, k) }
		paths := []string{clanPath(k)}
		for _, alias := range clanCaseAliases[k] {
			paths = append(paths, "/clan/"+alias+".html")
		}
		for _, p := range paths {
			routes = append(routes, nativeRoute{http.MethodGet, p, h})
			if clanHasPost(k) {
				routes = append(routes, nativeRoute{http.MethodPost, p, h})
			}
		}
	}
	return routes
}

func (f *ClanFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("clan actual provider and engine required")
	}
	routes := f.nativeRoutes()
	shared := map[string]bool{StylesheetPath: true, HeaderInteractionScriptPath: true, LoginLogoPath: true, LoginBackgroundPath: true}
	for _, old := range r.Routes() {
		if shared[old.Path] {
			return registerMemberNativeRoutesWithSharedAssets(r, routes)
		}
	}
	prospective := append(append([]nativeRoute(nil), routes...),
		nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet},
		nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction},
		nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo},
		nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	if err := memberEditorPreflight(r, prospective); err != nil {
		return err
	}
	return registerNativeRoutes(r, routes)
}

// The five recovered index classes preserve relative vs host-root targets and
// the original explicitly present empty SID, unlike general member redirects.
func clanIndexTarget(r *http.Request, target string) error {
	if r == nil || r.URL == nil || strings.ContainsAny(target, "\x00\r\n") {
		return errors.New("clan index requires a native target on the actual request")
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return err
	}
	// Reuse the original collection semantics: case-insensitive keys, repeated
	// values joined with commas, then decoded values concatenated without URL
	// re-encoding. Parsing the result again would change &/+/# boundaries.
	siteID := values.Query.Get("siteid").String()
	classID := values.Query.Get("classid").String()
	sid := values.Query.Get("sid").String()
	action := values.Query.Get("action").String()
	var want string
	switch action {
	case "webAdmin", "webAdmin00":
		want = "info.html?classid=" + classID
	default:
		if r.Host == "" || strings.ContainsAny(r.Host, "\x00\r\n\t /\\?#") {
			return errors.New("clan invalid original HTTP_HOST transport")
		}
		root := "http://" + r.Host + "/"
		u, err := url.Parse(root)
		if err != nil || u.Host != r.Host || u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("clan invalid original host-root transport")
		}
		path := "clan/main.html"
		if action == "wapAdmin" || action == "wapAdmin00" {
			path = "clan/info.html"
		}
		want = root + path + "?siteid=" + siteID + "&classid=" + classID + "&sid=" + sid
	}
	if target != want {
		return errors.New("clan original index redirect query changed")
	}
	return nil
}

func (f *ClanFrontend) page(c *gin.Context, kind ClanPageKind) {
	result, err := f.service.ResolveClanPage(c.Request.Context(), c.Request, kind)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.Terminal != nil || result.LoginRedirect != nil {
		f.terminal(c, kind, result)
		return
	}
	if kind == ClanIndex {
		p := result.IndexRedirect
		if p == nil || !p.Resolved || result.Status != http.StatusFound || !reflect.DeepEqual(result.View, ClanPageView{}) || clanIndexTarget(c.Request, p.URL) != nil {
			unavailable(c, errors.New("clan index requires actual original redirect only"))
			return
		}
		for _, cookie := range result.SetCookies {
			if strings.ContainsAny(cookie, "\r\n") {
				unavailable(c, errors.New("clan invalid redirect cookie"))
				return
			}
			if _, err := http.ParseSetCookie(cookie); err != nil {
				unavailable(c, errors.New("clan invalid redirect cookie"))
				return
			}
		}
		for _, cookie := range result.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", p.URL)
		c.Status(result.Status)
		c.Abort()
		return
	}
	if result.IndexRedirect != nil || result.View.Kind != kind || result.Status != 200 && result.Status != 400 && result.Status != 401 && result.Status != 403 && result.Status != 422 {
		unavailable(c, errors.New("clan result status/kind mismatch"))
		return
	}
	if (result.Status == 401 || result.Status == 403) != (result.View.Denied != nil) {
		unavailable(c, errors.New("clan actual denial status mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderClanPage(w, c.Request, f.service, result.View)
	})
}
