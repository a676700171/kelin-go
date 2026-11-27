package httpapp

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeArticleGoodActionPath = "/article/good.html"

// Register the native equivalent of the original article AJAX Page. The
// original uses QueryString on GET and POST and has no PageWap/session gate.
func RegisterNativeArticleGood(routes gin.IRoutes, f WAPHomepageRuntime) auth.WAPLinkPageLayoutNativePaths {
	handler := func(c *gin.Context) {
		if err := f.ServeWAPArticleAjaxNative(c); err != nil {
			recordLegacyRequestError(c, NativeArticleGoodActionPath, "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	routes.GET(NativeArticleGoodActionPath, handler)
	routes.POST(NativeArticleGoodActionPath, handler)
	return auth.WAPLinkPageLayoutNativePaths{ArticleGoodAction: legacy.TextFromString(NativeArticleGoodActionPath)}
}

func (f WAPHomepageRuntime) ServeWAPArticleAjaxNative(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPArticleAjaxPending
	}
	instance, e := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if e != nil {
		return e
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.loadArticleAjaxNativeHTTP(h, &auth.WAPArticleAjaxState{Instance: instance, Book: &auth.WAPArticleAjaxModel{}}, auth.WAPArticleAjaxSteps{})
}

func (f LegacyFlow) loadArticleAjaxNativeHTTP(h *WAPHomepageHTTP, s *auth.WAPArticleAjaxState, p auth.WAPArticleAjaxSteps) error {
	r, e := h.incoming()
	if e != nil {
		return e
	}
	ctx := r.Context()
	if p.Query == nil {
		p.Query = referenceAjaxQuery(h)
	}
	if p.Write == nil {
		p.Write = h.Write
	}
	if p.WriteNumber == nil {
		p.WriteNumber = func(n int64) error { return h.Write(legacy.TextFromString(strconv.FormatInt(n, 10))) }
	}
	if p.NewArticle == nil {
		p.NewArticle = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewArticleAjaxBLL(instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPArticleAjaxModel, error) {
			b, ok := owner.(*repository.WAPArticleAjaxBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetModel(ctx, id)
		}
	}
	if p.IncrementGood == nil {
		p.IncrementGood = func(owner any, site, id legacy.Text) error {
			b, ok := owner.(*repository.WAPArticleAjaxBLL)
			if !ok || b == nil {
				return legacy.ErrCLRNullString
			}
			return b.IncrementGood(ctx, site, id)
		}
	}
	if e := auth.LoadWAPArticleAjax(s, p); e != nil {
		return bookViewHTTPError(h, e)
	}
	return h.Complete()
}
