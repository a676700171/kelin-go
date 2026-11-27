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

type wapAlbumBookViewHTTPHooks struct {
	Load   func(*auth.WAPAlbumBookViewState, auth.WAPHomepageSteps, auth.WAPAlbumBookViewPageSteps) error
	Render func(*auth.WAPAlbumBookViewState, render.WAPAlbumBookViewRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPAlbumBookView(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.serveWAPAlbumBookViewHTTP(h)
}

func (f WAPHomepageRuntime) serveWAPAlbumBookViewHTTP(h *WAPHomepageHTTP) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPAlbumBookViewPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s := auth.NewWAPAlbumBookViewState(instance)
	return f.dispatchReferenceLayoutTransfer(h, f.loadAlbumBookViewHTTP(h, s, nil))
}

func (f LegacyFlow) loadAlbumBookViewHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumBookViewState, hooks *wapAlbumBookViewHTTPHooks) error {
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
		v, err := cookie.Value()
		if err != nil {
			return err
		}
		text := v.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		v, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", v)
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
	p := f.bindAlbumBookViewPage(r.Context(), s, h, base)
	load := auth.LoadWAPAlbumBookView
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
	write := render.RenderWAPAlbumBookView
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindAlbumBookViewRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) albumBookRewrite() (legacy.Text, error) {
	if f.WAPCache == nil || f.WAPSettings == nil {
		return nil, auth.ErrWAPAlbumBookViewPending
	}
	if err := f.WAPCache.Ensure(); err != nil {
		return nil, err
	}
	return f.WAPSettings.GetAppString(legacy.TextFromString("ISAPI_Rewrite3_Open"))
}

func albumBookOwner(owner any) (*repository.WAPAlbumBookViewBLL, error) {
	b, ok := owner.(*repository.WAPAlbumBookViewBLL)
	if !ok || b == nil {
		return nil, auth.ErrWAPAlbumBookViewPending
	}
	return b, nil
}

func (f LegacyFlow) bindAlbumBookViewPage(ctx context.Context, s *auth.WAPAlbumBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPAlbumBookViewPageSteps {
	p := auth.WAPAlbumBookViewPageSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RequestValue: h.RequestValue, SiteNumber: base.Body.User.UserNumber,
		Query: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }, RewriteOpen: f.albumBookRewrite,
		CheckViewSubMoney: base.Page.Charge, ShowTip: base.Body.ShowTip, Visit: base.Page.Visit,
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, PageLink: auth.WAPGetPageContentLink,
		NewPhotos: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookViewBLL(instance, false, f.ReferencePostTemplate)
		},
		NewReplies: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookViewBLL(instance, true, f.ReferencePostTemplate)
		},
		NewAds: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewAdShowBLL(ctx, instance) },
		Book: func(owner any, id int64) (*auth.WAPAlbumBook, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return nil, err
			}
			return b.Book(ctx, id)
		},
		Click: func(owner any, site, id, kind legacy.Text) error {
			b, err := albumBookOwner(owner)
			if err != nil {
				return err
			}
			return b.Click(ctx, site, id, kind)
		},
		PreNext: func(owner any, start, site, class, id, order legacy.Text) (*legacy.Text, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return nil, err
			}
			return b.PreNext(ctx, start, site, class, id, order, f.albumBookRewrite)
		},
		Replies: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return nil, err
			}
			return b.Replies(ctx, q)
		},
		Ad: func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumBookViewPending
			}
			return b.GetAlbumModelBySQL(where, f.ReferencePostTemplate)
		},
		UpdateSQL: func(source legacy.Text) error {
			b, ok := s.BLL.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return auth.ErrWAPAlbumBookViewPending
			}
			return b.UpdateSQLAlbumHead(ctx, source)
		},
		SetReferenceHead: func(image legacy.Text, user int64) error {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return err
			}
			return c.SetAlbumHead(ctx, image, user)
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured first Album Book_View exception: %w", auth.ErrWAPAlbumBookViewPending, err)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPAlbumBookViewPending) || errors.Is(err, auth.ErrWAPReferenceUserInfoPending) ||
				errors.Is(err, repository.ErrWAPAdShowStoragePending) || errors.Is(err, repository.ErrWAPUserPersonalWritePending) ||
				errors.Is(err, repository.ErrWAPBBSReplyStoragePending) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
				errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
	if f.ReferencePostTemplate {
		p.PageLink = auth.WAPReferenceGetPageContentLink
	}
	return p
}

func (f LegacyFlow) bindAlbumBookViewRender(ctx context.Context, s *auth.WAPAlbumBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPAlbumBookViewRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := render.WAPAlbumBookViewRenderSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RewriteOpen: f.albumBookRewrite, IndexOf: culture.IndexOf,
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		URLEncode:              favoritesURLEncode,
		DateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), v)
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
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
		return auth.ShowWAPLiveWEBView(s.WAPLoadBodyState, column, web)
	}
	return p
}
