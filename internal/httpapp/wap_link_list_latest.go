package httpapp

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type WAPLinkListLatestHTTPOptions struct {
	LayoutPaths auth.WAPLinkPageLayoutNativePaths
}

func linkListLatestNativePath(value legacy.Text, home bool) bool {
	s := value.String()
	if home && s == "/" {
		return true
	}
	if len(s) < 2 || s[0] != '/' || s[1] == '/' || path.Clean(s) != s || !strings.HasSuffix(s, ".html") {
		return false
	}
	for _, unit := range value {
		if unit < 33 || unit > 126 || strings.ContainsRune("?&#%\\'\"<>:", rune(unit)) {
			return false
		}
	}
	return true
}

// This is an explicit native latest entry; the existing ServeWAPLinkList and
// loadLinkListHTTP keep their old behavior. Providers and lifecycle are real.
func (f WAPHomepageRuntime) ServeWAPLinkListLatest(c *gin.Context, o WAPLinkListLatestHTTPOptions) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	for i, route := range []legacy.Text{f.WAPLinkPaths.ListPagePath(), f.WAPLinkPaths.ViewPagePath(), f.WAPLinkPaths.AddPagePath(), f.WAPLinkPaths.SearchPagePath(), f.WAPLinkPaths.HomePagePath()} {
		if !linkListLatestNativePath(route, i == 4) {
			return fmt.Errorf("%w: native Link latest paths", auth.ErrWAPLinkPending)
		}
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := &auth.WAPLinkListLatestState{WAPLinkListState: auth.NewWAPLinkListState(instance)}
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkListLatestHTTP(h, s, o))
}

func (f LegacyFlow) loadLinkListLatestHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkListLatestState, o WAPLinkListLatestHTTPOptions) error {
	if s == nil || s.WAPLinkListState == nil || h == nil {
		return legacy.ErrCLRNullString
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var cookieValue *string
	if cookie != nil {
		if cookie.Value == nil {
			return auth.ErrWAPLinkPending
		}
		value, e := cookie.Value()
		if e != nil {
			return e
		}
		text := value.String()
		cookieValue = &text
	}
	session, emit, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	if !h.linkReturnSessionLocked || h.referenceSession != session {
		defer session.LockRequest()()
	}
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return e
		}
		h.context.Writer.Header().Add("Set-Cookie", header)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if f.ReferencePostTemplate {
		base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	}
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	page := f.bindLinkListLatestPage(r.Context(), s, h, session, base)
	stage := "lifecycle-or-config"
	page.Observe = func(event *auth.WAPLinkListPageEvent) error {
		stage = event.Stage
		return nil
	}
	if err := auth.LoadWAPLinkListLatest(s, base, page); err != nil {
		return linkListLatestHTTPError(h, "load-"+stage, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	base = f.bindNativeWAPLinkChrome(base)
	ended, err := render.RenderWAPLinkListLatest(s.WAPLinkListState, f.bindLinkListRender(r.Context(), s.WAPLinkListState, h, base), f.bindLinkListLatestRender(r.Context(), s, o))
	if err != nil {
		return linkListLatestHTTPError(h, "render", err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func linkListLatestHTTPError(h *WAPHomepageHTTP, stage string, err error) error {
	err = bookViewHTTPError(h, err)
	if err != nil {
		recordLegacyRequestError(h.context, NativeWAPLinkListPath, stage, err)
	}
	return err
}

func (f LegacyFlow) bindLinkListLatestPage(ctx context.Context, s *auth.WAPLinkListLatestState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps) auth.WAPLinkListLatestPageSteps {
	p := f.bindLinkListPage(ctx, s.WAPLinkListState, h, base)
	p.CheckFunction = func(fun legacy.Text, page int64) error {
		link := "<a href=\"" + branding.URL(f.OfficialDomain) + "\">" + branding.Domain(f.OfficialDomain) + "</a>"
		return auth.CheckWAPLatestLinkSelfFunction(s.WAPLoadBodyState, fun, page, auth.WAPCheckFunctionSteps{
			IndexOf:      auth.NewWAPCultureSteps(f.Culture).IndexOf,
			Registration: func() (legacy.Text, error) { return auth.ReadWAPSelfRegistration(s.WAPLoadBodyState) },
			ShowTip:      base.Body.ShowTip,
			TrialMessage: legacy.TextFromString("<!--listS-->\u62b1\u6b49\uff0c\u514d\u8d39\u7248\u9650\u5236\u4e86\u6b64\u529f\u80fd\uff0c\u89e3\u9664\u9650\u5236\u8bf7\u767b\u5f55\u67ef\u6797\u5b98\u65b9\u7f51\u7ad9\u8d2d\u4e70\u6b63\u7248\u67ef\u6797WAP\u5efa\u7ad9\u7cfb\u7edf:" + link + "<!--listE-->"),
		})
	}
	p.IsNumeric = auth.WAPAlbumListReferenceIsNumeric
	p.Trim = func(v legacy.Text) (legacy.Text, error) {
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		return v.Trim(), nil
	}
	p.ListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
		b, ok := owner.(*repository.WAPLinkBLL)
		if !ok || b == nil {
			return nil, legacy.ErrCLRNullString
		}
		return b.GetListVoLatest(ctx, size, page, where, fields, order, total, direction)
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPLayoutPaginationPending) || errors.Is(err, auth.ErrWAPWMLContentPending) || prior != nil && prior(err)
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPLinkListLatestPageSteps{WAPLinkListPageSteps: p,
		Config: auth.WAPLinkListLatestConfigSteps{RequestValue: h.RequestValue, IsNumeric: auth.WAPAlbumListReferenceIsNumeric,
			SessionRead: func(key legacy.Text) (legacy.Text, bool, error) {
				if session == nil {
					return nil, false, legacy.ErrCLRNullString
				}
				v, ok := session.GetText(key.String())
				return v, ok, nil
			},
			SessionWrite: func(key, value legacy.Text) error {
				if session == nil {
					return legacy.ErrCLRNullString
				}
				if !session.SetText(key.String(), value) {
					return fmt.Errorf("%w: expired latest Link session", auth.ErrWAPLinkPending)
				}
				return nil
			}},
		Rewrite: f.albumBookRewrite,
		NativeHTMLURL: func(url legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, url...), legacy.TextFromString("&amp;page=[lpage]")...), nil
		},
		PageLinkLatest: func(in auth.WAPLayoutPaginationInput) (legacy.Text, error) {
			if f.WAPCache == nil || f.WAPSettings == nil {
				return nil, auth.ErrWAPLayoutPaginationPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.RenderWAPLayoutPagination(in, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		},
	}
}

func (f LegacyFlow) linkListLatestWMLSteps(ctx context.Context) auth.WAPWMLContentSteps {
	return auth.WAPWMLContentSteps{IsNumeric: auth.WAPAlbumListReferenceIsNumeric,
		NewBLL: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPWMLContentPending
			}
			return f.WAPBLL.NewWMLContentBLL(instance)
		},
		List: func(owner any, where legacy.Text) (*auth.WAPWMLContentList, error) {
			b, ok := owner.(*repository.WAPWMLContentBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.List(ctx, where)
		},
	}
}

func (f LegacyFlow) bindLinkListLatestRender(ctx context.Context, s *auth.WAPLinkListLatestState, o WAPLinkListLatestHTTPOptions) render.WAPLinkListLatestRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPLinkListLatestRenderSteps{Config: s.Display, Rewrite: f.albumBookRewrite,
		Pager: func(current *auth.WAPLinkListState, style legacy.Text) (legacy.Text, error) {
			if current != s.WAPLinkListState || s.Display == nil {
				return nil, legacy.ErrCLRNullString
			}
			return current.LinkURL, nil
		},
		GetWMLContent: func(id, site legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPWMLContentPending
			}
			return f.WAPCache.GetWMLContentLatestTemplate(id, site, f.linkListLatestWMLSteps(ctx))
		},
		GetListLayout: func(items []*auth.WAPLinkLatestLayoutItem, layout legacy.Text, w *auth.WAPWMLContext, function legacy.Text) (legacy.Text, error) {
			return auth.RenderWAPLinkPageLayoutNative(items, layout, w, function, o.LayoutPaths, auth.WAPLinkPageLayoutSteps{IsNumeric: auth.WAPAlbumListReferenceIsNumeric, IndexOf: culture.IndexOf, ParseDate: legacy.ParseCLRVisitGeneralDateZhCN,
				Now: func() (legacy.CLRDateTimeValue, error) {
					if f.Now == nil {
						return legacy.CLRDateTimeValue{}, auth.ErrWAPLinkPending
					}
					return legacy.CLRBusinessDateTime(f.Now().In(legacy.Shanghai()), 2)
				},
				GetWMLContent: func(ver, id, sid, site legacy.Text) (legacy.Text, error) {
					if f.WAPCache == nil {
						return nil, auth.ErrWAPWMLContentPending
					}
					return f.WAPCache.GetWMLContent(ver, id, sid, site, f.linkListLatestWMLSteps(ctx))
				},
			})
		},
	}
}
