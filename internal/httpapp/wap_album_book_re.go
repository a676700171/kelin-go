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

type wapAlbumBookReHTTPHooks struct {
	Load   func(*auth.WAPAlbumBookReState, auth.WAPHomepageSteps, auth.WAPAlbumBookRePageSteps) error
	Render func(*auth.WAPAlbumBookReState, render.WAPAlbumBookReRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPAlbumBookRe(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPAlbumBookRePending
	}
	x := legacy.TextFromString
	instance, err := f.WAPSettings.GetAppString(x("InstanceName"))
	if err != nil {
		return err
	}
	interval, err := f.WAPSettings.GetAppString(x("KL_CheckIPTime"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPAlbumBookReState(instance, interval)
	return f.dispatchReferenceLayoutTransfer(h, f.loadAlbumBookReHTTP(h, s, nil))
}

func (f LegacyFlow) loadAlbumBookReHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumBookReState, hooks *wapAlbumBookReHTTPHooks) error {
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
	p := f.bindAlbumBookRePage(r.Context(), s, h, session, base)
	load := auth.LoadWAPAlbumBookRe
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
	write := render.RenderWAPAlbumBookRe
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindAlbumBookReRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindAlbumBookRePage(ctx context.Context, s *auth.WAPAlbumBookReState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps) auth.WAPAlbumBookRePageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := auth.WAPAlbumBookRePageSteps{
		ReferenceTemplate: f.ReferencePostTemplate, RequestValue: h.RequestValue, SiteNumber: base.Body.User.UserNumber,
		FormAction: func() (legacy.Text, error) {
			v, err := h.Values()
			if err != nil {
				return nil, err
			}
			return v.Form.Get("action"), nil
		},
		NewPhotos: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookViewBLL(instance, false, f.ReferencePostTemplate)
		},
		NewReplies: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookViewBLL(instance, true, f.ReferencePostTemplate)
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return 0, err
			}
			return b.CommentCount(ctx, where)
		},
		List: func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return nil, err
			}
			return b.CommentList(ctx, q)
		},
		Counter: func(owner any, site, id, kind legacy.Text) error {
			b, err := albumBookOwner(owner)
			if err != nil {
				return err
			}
			return b.CommentCounter(ctx, site, id, kind)
		},
		Insert: func(owner any, item *auth.WAPAlbumReply) (int32, error) {
			b, err := albumBookOwner(owner)
			if err != nil {
				return 0, err
			}
			return b.AddComment(ctx, item)
		},
		CheckCurrentPage: auth.WAPCheckCurrentPage, PageLink: auth.WAPGetPageLink, Redirect: h.Redirect,
		SessionGet: func(key legacy.Text) (any, error) {
			if session == nil || key.String() != "content" {
				return nil, auth.ErrWAPAlbumBookRePending
			}
			v, exists := session.GetText("content")
			if !exists {
				return nil, nil
			}
			return v, nil
		},
		SessionSet: func(key, value legacy.Text) error {
			if session == nil || key.String() != "content" || !session.SetText("content", value) {
				return auth.ErrWAPAlbumBookRePending
			}
			return nil
		},
		CheckIPTime: func(interval int64) (bool, error) {
			elapsed := f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed
			return auth.IsWAPCheckIPTime(interval, auth.WAPCheckIPTimeSteps{
				MainBLL: func() (any, error) { return s.BLL, nil },
				Text: func(name string) (legacy.Text, error) {
					switch name {
					case "siteid":
						return s.SiteID, nil
					case "userid":
						return s.UserID, nil
					case "IP":
						return s.IP, nil
					}
					return nil, auth.ErrWAPReplyGuardPending
				}, UserActionTime: elapsed,
			})
		},
		IndexOf: culture.IndexOf, Now: f.referenceGuestbookNow, Visit: base.Page.Visit,
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured first Album Book_Re exception: %w", auth.ErrWAPAlbumBookRePending, err)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPAlbumBookRePending) || errors.Is(err, auth.ErrWAPAlbumBookViewPending) ||
				errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, auth.ErrWAPLayoutPaginationPending) ||
				errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, repository.ErrWAPBBSReplyStoragePending) ||
				errors.Is(err, repository.ErrWAPUserPersonalWritePending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
				wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
	if f.ReferencePostTemplate {
		p.PageLink = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil || f.WAPSettings == nil {
				return nil, auth.ErrWAPLayoutPaginationPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.RenderWAPLayoutPagination(auth.WAPLayoutPaginationInput{
				Version: ver, Language: lang, Total: total, PageSize: size, CurrentPage: page, URL: url, Style: legacy.TextFromString("1"),
			}, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		}
	}
	return p
}

func (f LegacyFlow) bindAlbumBookReRender(ctx context.Context, s *auth.WAPAlbumBookReState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPAlbumBookReRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p := render.WAPAlbumBookReRenderSteps{
		ReferenceTemplate: f.ReferencePostTemplate, IndexOf: culture.IndexOf, SiteNumber: base.Body.User.UserNumber,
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
