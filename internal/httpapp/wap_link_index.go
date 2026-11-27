package httpapp

import (
	"mime"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f WAPHomepageRuntime) ServeWAPLinkIndex(c *gin.Context) error {
	return f.loadLinkIndexHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
}

func linkIndexQuery(h *WAPHomepageHTTP) func(legacy.Text) (legacy.Text, error) {
	var once sync.Once
	var query legacy.Values
	var readErr error
	return func(name legacy.Text) (legacy.Text, error) {
		if name == nil || name.String() != "siteid" && name.String() != "classid" && name.String() != "sid" && name.String() != "action" {
			return nil, auth.ErrWAPLinkPending
		}
		// A dedicated transfer has already installed its target QueryString.
		// Never merge Form or read the public source URL again at that boundary.
		if h != nil && h.linkIndexTargetQuery {
			return h.values.Query.Get(name.String()), nil
		}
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
			encoding := h.options.RequestEncoding
			if encoding == "" {
				encoding = "utf-8"
			}
			if raw := r.Header.Get("Content-Type"); raw != "" {
				_, p, err := mime.ParseMediaType(raw)
				if err != nil {
					readErr = wapHomepageHTTPPending("link/index ContentEncoding")
					return
				}
				if v, ok := p["charset"]; ok {
					encoding = v
				}
			}
			values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, encoding)
			if err != nil {
				readErr = err
				return
			}
			for _, parameter := range values.Query {
				for _, unit := range parameter.Name {
					if unit > 127 {
						readErr = wapHomepageHTTPPending("link/index query-name comparer")
						return
					}
				}
			}
			query = values.Query
		})
		if readErr != nil {
			return nil, readErr
		}
		return query.Get(name.String()), nil
	}
}

func (f LegacyFlow) loadLinkIndexHTTP(h *WAPHomepageHTTP) error {
	err := auth.LoadWAPLinkIndex(&auth.WAPLinkIndexState{LinkPaths: f.WAPLinkPaths}, auth.WAPLinkIndexSteps{QueryGet: linkIndexQuery(h), ServerVariable: h.ServerVariable, Redirect: func(target legacy.Text) error { return linkIndexRedirect(h, target) }})
	return bookViewHTTPError(h, err)
}

func linkIndexRedirect(h *WAPHomepageHTTP, target legacy.Text) error {
	if target != nil {
		head := strings.SplitN(target.String(), "?", 2)[0]
		if head == "userlist.aspx" || head == "admin_userlist.aspx" {
			path, err := h.Path()
			if err != nil {
				return err
			}
			if strings.EqualFold(path.String(), "/link/index.aspx") || h.linkIndexTargetQuery {
				directory := "/link/"
				if strings.EqualFold(path.String(), "/link/index.aspx") {
					directory = path.String()[:strings.LastIndex(path.String(), "/")+1]
				}
				target = append(legacy.TextFromString(directory), target...)
			}
		}
	}
	return h.Redirect(target)
}
