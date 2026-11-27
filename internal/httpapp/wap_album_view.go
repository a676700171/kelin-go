package httpapp

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var albumViewAlias = regexp.MustCompile(`(?i)^/album-([0-9]+)\.html$`)

func rewriteAlbumViewPseudoStatic(r *http.Request) bool {
	if !referenceAliasRequest(r) {
		return false
	}
	parts := albumViewAlias.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return false
	}
	rewriteReferenceEffectiveURL(r, "/album/view.aspx", "id="+parts[1])
	return true
}

func (f WAPHomepageRuntime) ServeWAPAlbumView(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{UnifiedPageStyle: f.UnifiedPageStyle})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	p := auth.WAPAlbumViewSteps{
		Collection: func() (legacy.Values, error) {
			v, err := h.Values()
			if r.Method == "POST" {
				return v.Form, err
			}
			return v.Query, err
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			if f.WAPCache == nil {
				return false, auth.ErrWAPAlbumViewPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(v)
		},
		NewBook: func() (any, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPAlbumViewPending
			}
			instance, err := f.WAPCache.InstanceName()
			if err != nil {
				return nil, err
			}
			return f.WAPBLL.NewAlbumBookViewBLL(instance, false, f.ReferencePostTemplate)
		},
		GetBook: func(owner any, id int64) (*auth.WAPAlbumBook, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return nil, err
			}
			return b.Book(r.Context(), id)
		},
	}
	target, body, err := auth.ResolveWAPAlbumView(r.Method, p)
	if err != nil {
		return err
	}
	if target == nil {
		if err := h.Write(body); err != nil {
			return err
		}
		return h.End()
	}
	return transferWAPAlbumView(h, target, f.serveWAPAlbumBookViewHTTP)
}

// Only QueryString changes during Server.Transfer. In particular, a POST
// keeps the original Form, request URL/RawUrl and eventual session owner.
func transferWAPAlbumView(h *WAPHomepageHTTP, target legacy.Text, serve func(*WAPHomepageHTTP) error) error {
	question := -1
	for i, u := range target {
		if u == '?' {
			question = i
			break
		}
	}
	if question < 0 || !strings.EqualFold(target[:question].String(), "/album/book_view.aspx") {
		return auth.ErrWAPAlbumViewPending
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
		return auth.ErrWAPAlbumViewPending
	}
	return serve(h)
}
