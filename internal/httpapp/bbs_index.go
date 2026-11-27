package httpapp

import (
	"mime"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f WAPHomepageRuntime) ServeBBSIndex(c *gin.Context) error {
	s, err := auth.NewBBSIndexState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBBSIndexHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type bbsIndexHTTPHooks struct {
	Load func(*auth.BBSIndexState, auth.BBSIndexSteps) error
}

func (f LegacyFlow) loadBBSIndexHTTP(h *WAPHomepageHTTP, s *auth.BBSIndexState, hooks *bbsIndexHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	load := auth.LoadBBSIndex
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	// Unlike WAPHomepageHTTP.Values, this page never reaches Request.Form.
	var once sync.Once
	var query legacy.Values
	var queryErr error
	queryGet := func(name legacy.Text) (legacy.Text, error) {
		once.Do(func() {
			r, err := h.incoming()
			if err != nil {
				queryErr = err
				return
			}
			if r.URL == nil {
				queryErr = legacy.ErrCLRNullString
				return
			}
			charset := h.options.RequestEncoding
			if charset == "" {
				charset = "utf-8"
			}
			if contentType := r.Header.Get("Content-Type"); contentType != "" {
				_, parameters, err := mime.ParseMediaType(contentType)
				if err != nil {
					queryErr = wapHomepageHTTPPending("bbs/index malformed Content-Type/charset")
					return
				}
				if value, exists := parameters["charset"]; exists {
					charset = value
				}
			}
			values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, charset)
			if err != nil {
				queryErr = err
				return
			}
			for _, item := range values.Query {
				for _, unit := range item.Name {
					if unit > 127 {
						queryErr = wapHomepageHTTPPending("bbs/index non-ASCII query-name comparer")
						return
					}
				}
			}
			query = values.Query
		})
		if queryErr != nil {
			return nil, queryErr
		}
		return query.Get(name.String()), nil
	}
	err := load(s, auth.BBSIndexSteps{QueryGet: queryGet, ServerVariable: h.ServerVariable, Redirect: func(target legacy.Text) error {
		return bbsIndexRedirect(h, target)
	}})
	return bookViewHTTPError(h, err)
}

func bbsIndexRedirect(h *WAPHomepageHTTP, target legacy.Text) error {
	// The new framework fixture proves these two relative targets at this page,
	// including case-preserved request directories. Other pages keep their domain.
	head := strings.SplitN(target.String(), "?", 2)[0]
	if head == "userlist.aspx" || head == "admin_userlist.aspx" {
		path, err := h.Path()
		if err != nil {
			return err
		}
		if strings.EqualFold(path.String(), "/bbs/index.aspx") {
			directory := path.String()[:strings.LastIndex(path.String(), "/")+1]
			target = append(legacy.TextFromString(directory), target...)
		}
	}
	return h.Redirect(target)
}
