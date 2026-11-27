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

func (f WAPHomepageRuntime) ServeWAPLinkView(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkViewState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkViewHTTP(h, s))
}

func (f LegacyFlow) loadLinkViewHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkViewState) error {
	if s == nil || h == nil {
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
		value, err := cookie.Value()
		if err != nil {
			return err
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
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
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
	if err := auth.LoadWAPLinkView(s, base, f.bindLinkViewPage(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		// This F page uses F showTop/showDown, not the reference timer/header.
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	ended, err := render.RenderWAPLinkView(s, f.bindLinkViewRender(r.Context(), s, h, base))
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindLinkViewPage(ctx context.Context, s *auth.WAPLinkViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkViewSteps {
	return auth.WAPLinkViewSteps{
		RequestValue: h.RequestValue,
		FormGet: func(key legacy.Text) (legacy.Text, error) {
			if key == nil {
				return nil, legacy.ErrCLRNullString
			}
			values, err := h.Values()
			if err != nil {
				return nil, err
			}
			return values.Form.Get(key.String()), nil
		},
		IsNumeric: legacy.CLRIsNumericZhCN, Query: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }, Charge: base.Page.Charge,
		ArrayPart: func(v legacy.Text, slot int64) (legacy.Text, error) {
			return auth.WAPLinkListArrayPart(v, '|', int(slot))
		}, Trim: auth.TrimWAPLinkListText, Lower: legacy.CLRLowerZhCN,
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		},
		IndexOf: linkReturnCultureIndexOf(auth.NewWAPCultureSteps(f.Culture).IndexOf),
		NewLink: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewLinkBLL(instance)
		},
		GetModel: func(owner any, id int64) (*auth.WAPLinkModel, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetModel(ctx, id)
		},
		UpdateSQL: func(source legacy.Text) error {
			b, ok := s.BLL.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return auth.ErrWAPLinkPending
			}
			_, err := b.UpdateSQLLinkView(ctx, source)
			return err
		},
		NewAd: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewAdShowBLL(ctx, instance)
		},
		AdModel: func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetLinkModelBySQL(where)
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ShowTip: base.Body.ShowTip, Redirect: h.Redirect, Visit: base.Page.Visit,
		IsPending: linkListPagePending, IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured Book_View Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}

func (f LegacyFlow) bindLinkViewRender(ctx context.Context, s *auth.WAPLinkViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPLinkViewRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	chrome := f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
	message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
	return render.WAPLinkViewRenderSteps{
		WAPBookLockRenderSteps: chrome.WAPBookLockRenderSteps, VS: chrome.VS, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		TopObject: message.Top, DownObject: message.Down, ObjectResponse: message.Response,
		ArrayPart: func(v legacy.Text, slot int64) (legacy.Text, error) {
			return auth.WAPLinkListArrayPart(v, '|', int(slot))
		}, IndexOf: culture.IndexOf,
		Manager: func() (bool, error) {
			if base.Body.User.UserText == nil {
				return false, auth.ErrWAPLinkPending
			}
			userID := s.UserID
			level, err := base.Body.User.UserText(s.User, "managerlvl")
			if err != nil {
				return false, err
			}
			if s.Class == nil {
				return false, legacy.ErrCLRNullString
			}
			return auth.IsWAPUserManager(userID, level, s.Class.Admin, culture.IndexOf)
		},
	}
}
