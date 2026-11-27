package httpapp

import (
	"mime"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ReferenceAjaxEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceAjax(c *gin.Context) error {
	if !f.ReferencePostTemplate {
		return auth.ErrWAPReferenceAjaxPending
	}
	s, err := auth.NewWAPReferenceAjaxState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadReferenceAjaxHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, auth.WAPReferenceAjaxSteps{})
}

// QueryString does not consume a POST body. Reusing Values here would parse
// Form before the source ever accesses it, and incorrectly prefer form input.
func referenceAjaxQuery(h *WAPHomepageHTTP) func(legacy.Text) (legacy.Text, error) {
	var once sync.Once
	var values legacy.RequestValues
	var readErr error
	return func(name legacy.Text) (legacy.Text, error) {
		once.Do(func() {
			r, err := h.incoming()
			if err != nil {
				readErr = err
				return
			}
			if r.URL == nil {
				readErr = legacy.ErrCLRNullString
				return
			}
			charset := h.options.RequestEncoding
			if charset == "" {
				charset = "utf-8"
			}
			if raw := r.Header.Get("Content-Type"); raw != "" {
				_, params, err := mime.ParseMediaType(raw)
				if err != nil {
					readErr = wapHomepageHTTPPending("reference AJAX request encoding")
					return
				}
				if v, ok := params["charset"]; ok {
					charset = v
				}
			}
			values, readErr = legacy.ParseRequestValues(r.URL.RawQuery, nil, charset)
		})
		if readErr != nil {
			return nil, readErr
		}
		for _, parameter := range values.Query {
			for _, unit := range parameter.Name {
				if unit > 127 {
					return nil, wapHomepageHTTPPending("reference AJAX non-ASCII query key comparison")
				}
			}
		}
		return values.Query.Get(name.String()), nil
	}
}

func (f LegacyFlow) loadReferenceAjaxHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceAjaxState, p auth.WAPReferenceAjaxSteps) error {
	r, err := h.incoming()
	if err != nil {
		return err
	}
	if p.Query == nil {
		p.Query = referenceAjaxQuery(h)
	}
	if p.Face == nil {
		p.Face = render.RenderWAPReferenceAjaxFace
	}
	if p.Write == nil {
		p.Write = h.Write
	}
	if p.WriteNumber == nil {
		p.WriteNumber = func(value int64) error { return h.Write(legacy.TextFromString(strconv.FormatInt(value, 10))) }
	}
	p = f.WAPBLL.BindReferenceAjax(r.Context(), p)
	if err := auth.LoadWAPReferenceAjax(s, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	return h.Complete()
}
