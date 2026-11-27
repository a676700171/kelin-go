package httpapp

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var albumPublicListAlias = regexp.MustCompile(`(?i)^/albumlist-([0-9]+)(?:-([0-9]+))?\.html$`)
var albumBookListAlias = regexp.MustCompile(`(?i)^/album/list-([0-9]+)-([0-9]+)(?:-([0-9]+))?\.html$`)

func rewriteAlbumPublicListPseudoStatic(r *http.Request) bool {
	if !referenceAliasRequest(r) {
		return false
	}
	parts := albumPublicListAlias.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return false
	}
	query := "classid=" + parts[1]
	if parts[2] != "" {
		query += "&page=" + parts[2]
	}
	rewriteReferenceEffectiveURL(r, "/album/list.aspx", query)
	return true
}

func rewriteAlbumBookListPseudoStatic(r *http.Request) bool {
	if !referenceAliasRequest(r) {
		return false
	}
	parts := albumBookListAlias.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return false
	}
	query := "siteid=" + parts[1] + "&classid=" + parts[2]
	if parts[3] != "" {
		query += "&page=" + parts[3]
	}
	rewriteReferenceEffectiveURL(r, "/album/book_list.aspx", query)
	return true
}

func (f WAPHomepageRuntime) ServeWAPAlbumPublicList(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	p := auth.WAPAlbumPublicListSteps{
		Collection: func(post bool) (legacy.Values, error) {
			v, err := h.Values()
			if post {
				return v.Form, err
			}
			return v.Query, err
		},
		Lower: legacy.CLRLowerZhCN, URLEncode: favoritesURLEncode,
		Host: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		ClassSite: func(class int64, domain legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil || f.WAPBLL == nil {
				return nil, auth.ErrWAPAlbumPublicListPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			p := f.WAPBLL.ReferenceClassSiteLookups(r.Context(), f.WAPCache.InstanceName)
			p.Lower, p.IndexOf, p.IsNumeric = legacy.CLRLowerZhCN, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRIsNumericZhCN
			if f.ReferencePostTemplate {
				domain = referenceLocalListLookupHost(r, class, domain)
			}
			return auth.GetWAPReferenceClassToSiteID(class, domain, p)
		},
	}
	target, err := auth.ResolveWAPAlbumPublicList(legacy.TextFromString(r.Method), p)
	if err != nil {
		return err
	}
	return transferWAPAlbumPublicList(h, target, f.serveWAPAlbumBookListHTTP)
}

// Server.Transfer changes QueryString only, preserving Form and RawURL.
func transferWAPAlbumPublicList(h *WAPHomepageHTTP, target legacy.Text, serve func(*WAPHomepageHTTP) error) error {
	question := -1
	for i, u := range target {
		if u == '?' {
			question = i
			break
		}
	}
	if question < 0 || !strings.EqualFold(target[:question].String(), "/album/book_list.aspx") {
		return auth.ErrWAPAlbumPublicListPending
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	query, err := parseReferenceTransferQuery(target[question+1:], h.encoding)
	if err != nil {
		return err
	}
	h.values = legacy.RequestValues{Form: values.Form, Query: query}
	if serve == nil {
		return auth.ErrWAPAlbumPublicListPending
	}
	return serve(h)
}
