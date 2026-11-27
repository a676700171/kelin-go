package httpapp

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f WAPHomepageRuntime) ServeWAPReferenceView(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{UnifiedPageStyle: f.UnifiedPageStyle})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	p := auth.WAPReferenceViewSteps{
		Collection: func() (legacy.Values, error) {
			values, err := h.Values()
			if r.Method == "POST" {
				return values.Form, err
			}
			return values.Query, err
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		},
		NewBook: func() (any, error) {
			instance, err := f.WAPCache.InstanceName()
			if err != nil {
				return nil, err
			}
			return f.WAPBLL.NewBBSListBLL(r.Context(), instance)
		},
		GetBook: func(owner any, id int64) (*auth.WAPBBSModel, error) {
			bll, ok := owner.(*repository.WAPBBSListBLL)
			if !ok || bll == nil {
				return nil, auth.ErrWAPReferenceViewPending
			}
			model, err := bll.GetReferenceModel(id)
			if err != nil || model == nil {
				return nil, err
			}
			return model.Model, nil
		},
		ApplicationGet: func(key legacy.Text) (any, error) {
			value, _, err := f.WAPApplication.Get(key)
			return value, err
		},
		ApplicationSet: func(key legacy.Text, value any) error { return f.WAPApplication.Set(key, value) },
		NewPageModels: func() (any, error) {
			instance, err := f.WAPCache.InstanceName()
			if err != nil {
				return nil, err
			}
			return f.WAPBLL.NewReferencePageModelBLL(instance)
		},
		GetPageModels: func(owner any, site int64) ([]*auth.WAPReferencePageModel, error) {
			bll, ok := owner.(*repository.WAPReferencePageModelBLL)
			if !ok || bll == nil {
				return nil, auth.ErrWAPReferenceViewPending
			}
			return bll.GetListVo(r.Context(), site)
		},
		AutoVersion: func() (legacy.Text, error) {
			return f.referenceWrapperVersion(h)
		},
	}
	target, body, err := auth.ResolveWAPReferenceView(r.Method, p)
	if err != nil {
		return err
	}
	if target == nil {
		if err := h.Write(body); err != nil {
			return err
		}
		return h.End()
	}
	return transferWAPReferenceView(h, target, f.serveWAPBookViewHTTP)
}

// Transfer retains Request.Path/RawUrl and Form, replacing only QueryString.
// Only the implemented original target may execute; unknown custom templates
// remain Pending, never redirected or silently substituted.
func transferWAPReferenceView(h *WAPHomepageHTTP, target legacy.Text, serve func(*WAPHomepageHTTP) error) error {
	parsed, err := url.Parse(target.String())
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawPath != "" || parsed.Fragment != "" || !strings.EqualFold(parsed.Path, "/bbs/book_view.aspx") {
		return auth.ErrWAPReferenceViewPending
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	query, err := legacy.ParseRequestValues(parsed.RawQuery, nil, h.encoding)
	if err != nil {
		return err
	}
	h.values = legacy.RequestValues{Form: values.Form, Query: query.Query}
	if serve == nil {
		return auth.ErrWAPReferenceViewPending
	}
	return serve(h)
}
