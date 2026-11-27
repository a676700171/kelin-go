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

type wapAlbumListHTTPHooks struct {
	Load   func(*auth.WAPAlbumListState, auth.WAPHomepageSteps, auth.WAPAlbumListPageSteps) error
	Render func(*auth.WAPAlbumListState, render.WAPAlbumListRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPAlbumList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPAlbumListPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPAlbumListState(instance)
	return f.dispatchReferenceLayoutTransfer(h, f.loadAlbumListHTTP(h, s, nil))
}

func (f LegacyFlow) loadAlbumListHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumListState, hooks *wapAlbumListHTTPHooks) error {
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
	p := f.bindAlbumListPage(r.Context(), s, h, base)
	load := auth.LoadWAPAlbumList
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
	write := render.RenderWAPAlbumList
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindAlbumListRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindAlbumListPage(ctx context.Context, s *auth.WAPAlbumListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPAlbumListPageSteps {
	p := auth.WAPAlbumListPageSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RequestValue: h.RequestValue, URLEncode: favoritesURLEncode,
		IsNumeric: auth.WAPAlbumListReferenceIsNumeric, SiteNumber: base.Body.User.UserNumber,
		CheckCurrentPage: auth.WAPCheckCurrentPage, PageLinkTOP: auth.WAPGetPageLinkShowTOP, PageLink: auth.WAPGetPageLink,
		NewPhotos: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumListBLL(instance, false, f.ReferencePostTemplate)
		},
		NewSubjects: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumListBLL(instance, true, f.ReferencePostTemplate)
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*repository.WAPAlbumListBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPAlbumListPending
			}
			return b.Count(ctx, where)
		},
		List: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumPhoto, error) {
			b, ok := owner.(*repository.WAPAlbumListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumListPending
			}
			return b.List(ctx, q)
		},
		Subject: func(owner any, id int64) (*auth.WAPAlbumListSubject, error) {
			b, ok := owner.(*repository.WAPAlbumListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumListPending
			}
			return b.Subject(ctx, id)
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured first AlbumList exception: %w", auth.ErrWAPAlbumListPending, err)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPAlbumListPending) || errors.Is(err, auth.ErrWAPMyAlbumPending) ||
				errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
				wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
	if f.ReferencePostTemplate {
		p.PageLinkTOP = auth.WAPAlbumListReferencePageLinkTOP
		p.PageLink = auth.WAPReferenceGetPageLink
	}
	return p
}

func (f LegacyFlow) bindAlbumListRender(ctx context.Context, s *auth.WAPAlbumListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPAlbumListRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := render.WAPAlbumListRenderSteps{
		ReferenceTemplate:      f.ReferencePostTemplate,
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		URLEncode:              favoritesURLEncode,
		DateText: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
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
		return auth.ShowWAPLiveWEBList(s.WAPLoadBodyState, column, web)
	}
	return p
}
