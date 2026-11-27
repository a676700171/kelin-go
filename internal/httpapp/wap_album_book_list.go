package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapAlbumBookListHTTPHooks struct {
	Load   func(*auth.WAPAlbumBookListState, auth.WAPHomepageSteps, auth.WAPAlbumBookListPageSteps) error
	Render func(*auth.WAPAlbumBookListState, render.WAPAlbumBookListRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPAlbumBookList(c *gin.Context) error {
	return f.serveWAPAlbumBookListHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
}

func (f WAPHomepageRuntime) serveWAPAlbumBookListHTTP(h *WAPHomepageHTTP) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPAlbumBookListPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s := auth.NewWAPAlbumBookListState(instance)
	return f.dispatchReferenceLayoutTransfer(h, f.loadAlbumBookListHTTP(h, s, nil))
}

func (f LegacyFlow) loadAlbumBookListHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumBookListState, hooks *wapAlbumBookListHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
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
			return wapHomepageHTTPPending("Session Cookie.Value")
		}
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		value, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", value)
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
	p := f.bindAlbumBookListPage(r.Context(), s, h, base)
	load := auth.LoadWAPAlbumBookList
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	write := render.RenderWAPAlbumBookList
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindAlbumBookListRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func albumBookListPending(err error) bool {
	for _, pending := range []error{auth.ErrWAPAlbumBookListPending, auth.ErrWAPAlbumBookViewPending,
		auth.ErrWAPWMLContentPending, auth.ErrWAPReferenceUserInfoPending, auth.ErrWAPMyAlbumPending,
		auth.ErrWAPRequestValuePending, auth.ErrWAPLayoutPaginationPending, auth.ErrWAPReferenceActivityPending, auth.ErrWAPRequireLoginPending,
		repository.ErrWAPBBSListStoragePending, repository.ErrWAPFavoritesStoragePending,
		repository.ErrWAPAdShowStoragePending, repository.ErrWAPClassPathPending, ErrWAPHomepageResponseEnded} {
		if errors.Is(err, pending) {
			return true
		}
	}
	return wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
}

func (f LegacyFlow) bindAlbumBookListPage(ctx context.Context, s *auth.WAPAlbumBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPAlbumBookListPageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	numeric := legacy.CLRIsNumericZhCN
	login := personalLogin(s.WAPLoadBodyState, h)
	if f.ReferencePostTemplate {
		numeric = auth.WAPAlbumListReferenceIsNumeric
		login = func(user, back legacy.Text) error {
			return auth.RequireWAPReferenceLogin(s.WAPLoadBodyState, user, back, auth.WAPReferenceRequireLoginSteps{
				WAPRequireLoginSteps: auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: favoritesURLEncode},
				Normalize:            auth.WAPReferenceBackURLSteps{StartsWith: culture.StartsWith},
			})
		}
	}
	return auth.WAPAlbumBookListPageSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RequestValue: h.RequestValue, URLEncode: favoritesURLEncode,
		Query: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }, IsNumeric: numeric,
		SiteNumber: base.Body.User.UserNumber, SiteText: base.Body.User.UserText,
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			return legacy.WAPSiteDefault(value, index), nil
		},
		IsLogin: login, CheckCurrentPage: auth.WAPCheckCurrentPage,
		PageLink: auth.WAPGetPageLink, Rewrite: f.albumBookRewrite,
		LayoutPageLink: func(in auth.WAPLayoutPaginationInput) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPAlbumBookListPending
			}
			return auth.RenderWAPLayoutPagination(in, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		},
		NewPhotos: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookListBLL(instance, f.ReferencePostTemplate)
		},
		NewClasses: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewClassBLL(ctx, instance) },
		NewAds:     func(instance legacy.Text) (any, error) { return f.WAPBLL.NewAdShowBLL(ctx, instance) },
		ClassPath: func(owner any, site int64, path legacy.Text) ([]*auth.WAPClassModel, error) {
			b, ok := owner.(*repository.WAPClassBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumBookListPending
			}
			list, err := b.GetFromPathList(site, path)
			if err != nil || list == nil {
				return nil, err
			}
			return list.Rows, nil
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*repository.WAPAlbumBookListBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPAlbumBookListPending
			}
			return b.Count(ctx, where)
		},
		List: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumBook, error) {
			b, ok := owner.(*repository.WAPAlbumBookListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumBookListPending
			}
			return b.List(ctx, q)
		},
		AdModel: func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumBookListPending
			}
			return b.GetAlbumModelBySQL(where, f.ReferencePostTemplate)
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured Album Book_List exception: %w", auth.ErrWAPAlbumBookListPending, err)
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPAlbumBookListPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		},
		IsPending: albumBookListPending,
	}
}

func (f LegacyFlow) bindAlbumBookListRender(ctx context.Context, s *auth.WAPAlbumBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPAlbumBookListRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := render.WAPAlbumBookListRenderSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RewriteOpen: f.albumBookRewrite, IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, Lower: legacy.CLRLowerZhCN,
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		DateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), v)
		},
		GeneralDateText: legacy.FormatCLRVisitGeneralDateZhCN,
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
		GetListLayout: func(items []*auth.WAPListLayoutItem, layout legacy.Text, w *auth.WAPWMLContext, function legacy.Text) (legacy.Text, error) {
			return auth.RenderWAPAlbumListLayout(items, layout, w, function, auth.WAPAlbumListLayoutSteps{
				IsNumeric: auth.WAPAlbumListReferenceIsNumeric, IndexOf: culture.IndexOf,
				GetWMLContent: func(ver, id, sid, site legacy.Text) (legacy.Text, error) {
					if f.WAPCache == nil {
						return nil, auth.ErrWAPWMLContentPending
					}
					return f.WAPCache.GetWMLContent(ver, id, sid, site, auth.WAPWMLContentSteps{
						IsNumeric: auth.WAPAlbumListReferenceIsNumeric,
						NewBLL:    func(instance legacy.Text) (any, error) { return f.WAPBLL.NewWMLContentBLL(instance) },
						List: func(owner any, where legacy.Text) (*auth.WAPWMLContentList, error) {
							b, ok := owner.(*repository.WAPWMLContentBLL)
							if !ok || b == nil {
								return nil, auth.ErrWAPWMLContentPending
							}
							return b.List(ctx, where)
						},
					})
				},
			})
		},
	}
	p.WEB = func(column legacy.Text) (legacy.Text, error) {
		if base.Page.WebTemplate == nil {
			return nil, auth.ErrWAPWebTemplatePending
		}
		web := *base.Page.WebTemplate
		if web.Template.IndexOf == nil {
			web.Template.IndexOf = culture.IndexOf
		}
		if web.Template.StartsWith == nil {
			web.Template.StartsWith = culture.StartsWith
		}
		return auth.ShowWAPLiveWEBList(s.WAPLoadBodyState, column, web)
	}
	return p
}
