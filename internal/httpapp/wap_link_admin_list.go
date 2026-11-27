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

func (f WAPHomepageRuntime) ServeWAPLinkAdminList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkAdminListState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAdminListHTTP(h, s))
}

func (f LegacyFlow) loadLinkAdminListHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAdminListState) error {
	if h == nil || s == nil {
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
	if err := auth.LoadWAPLinkAdminList(s, base, f.bindLinkAdminListPage(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
	chrome := f.bindMobileAdminRender(r.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
	ended, err := render.RenderWAPLinkAdminList(s, render.WAPLinkAdminListRenderSteps{
		Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang,
		GetVS: chrome.VS, Convert: chrome.Convert, URLEncode: personalURLEncode,
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
	})
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindLinkAdminListPage(ctx context.Context, s *auth.WAPLinkAdminListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkAdminListPageSteps {
	// Only the existing Link function/error bindings are shared. Admin storage
	// and its full three-argument manager flow have their own dispatch below.
	public := f.bindLinkListPage(ctx, &auth.WAPLinkListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base)
	return auth.WAPLinkAdminListPageSteps{
		RequestValue: h.RequestValue, Query: func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		Manager: func(allow, admin, back legacy.Text) error {
			culture := auth.NewWAPCultureSteps(f.Culture)
			return auth.CheckWAPInputManagerAction(allow, admin, back, auth.WAPInputManagerActionFromState(s.WAPLoadBodyState, auth.WAPInputManagerActionSteps{
				WAPInputManagerSteps: auth.WAPInputManagerSteps{
					IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
					RequestURL: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("URL")) },
				},
				IsLogin: personalLogin(s.WAPLoadBodyState, h),
				GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) },
				ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: f.personalPassword(ctx, s.WAPLoadBodyState, h, base),
			}))
		},
		NewLink: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewLinkBLL(instance)
		},
		GetListCount: func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.GetAdminListCount(ctx, where)
		},
		ListVo: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetAdminListVo(ctx, size, page, where, fields, order, total, direction)
		},
		UpdateSQL: func(owner any, source legacy.Text) error {
			if owner == nil {
				return legacy.ErrCLRNullString
			}
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPLinkAdminListWritePending
			}
			_, err := b.UpdateWAPLinkAdminListSQL(ctx, source)
			return err
		},
		SetTotal: func(site, class legacy.Text, total int64) error {
			if f.WAPCache == nil || f.WAPBLL == nil {
				return auth.ErrWAPClassTotalPending
			}
			return f.WAPBLL.SetWAPClassTotal(ctx, f.WAPCache.InstanceName, site, class, total)
		},
		SetClassText: func(model *auth.WAPClassModel, name string, value legacy.Text) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if base.Class.ObserveSet != nil {
				if err := base.Class.ObserveSet(model, name, value); err != nil {
					return err
				}
			}
			switch name {
			case "classname":
				model.Name = value
			case "position":
				model.Position = value
			case "siteimg":
				model.SiteImg = value
			default:
				return auth.ErrWAPLinkPending
			}
			return nil
		},
		SetClassNumber: func(model *auth.WAPClassModel, name string, value int64) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if base.Class.ObserveSet != nil {
				if err := base.Class.ObserveSet(model, name, value); err != nil {
					return err
				}
			}
			if name != "classid" {
				return auth.ErrWAPLinkPending
			}
			model.ClassID = value
			return nil
		},
		SiteNumber: base.Body.User.UserNumber, Trim: auth.TrimWAPLinkListText,
		ParseInt64: legacy.ParseCLRInt64ZhCN, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		ConvertInt32: auth.ConvertWAPLinkListInt32, CheckCurrentPage: auth.WAPCheckCurrentPage,
		LinkTOP: auth.WAPGetPageLinkShowTOP, Link: auth.WAPGetPageLink, URLEncode: personalURLEncode,
		CheckFunction: public.CheckFunction, ErrorToString: public.ErrorToString,
		IsPending:  func(err error) bool { return errors.Is(err, auth.ErrWAPClassTotalPending) || linkListPagePending(err) },
		IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured Link admin_userlistWAP Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}
