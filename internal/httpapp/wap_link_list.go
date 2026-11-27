package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f WAPHomepageRuntime) ServeWAPLinkList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkListState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkListHTTP(h, s))
}

func (f LegacyFlow) loadLinkListHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkListState) error {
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
	if err := auth.LoadWAPLinkList(s, base, f.bindLinkListPage(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	ended, err := render.RenderWAPLinkList(s, f.bindLinkListRender(r.Context(), s, h, base))
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func linkListPagePending(err error) bool {
	for _, p := range []error{auth.ErrWAPLinkPending, auth.ErrWAPCheckFunctionPending, auth.ErrWAPRequestValuePending,
		auth.ErrWAPAdShowDatasetPending, repository.ErrWAPAdShowStoragePending, auth.ErrWAPLoadBodyPending} {
		if errors.Is(err, p) {
			return true
		}
	}
	return wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
}

func (f LegacyFlow) bindLinkListPage(ctx context.Context, s *auth.WAPLinkListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkListPageSteps {
	return auth.WAPLinkListPageSteps{
		RequestValue: h.RequestValue, ArrayPart: auth.WAPLinkListArrayPart, Trim: auth.TrimWAPLinkListText,
		SiteNumber: base.Body.User.UserNumber, ParseInt64: legacy.ParseCLRInt64ZhCN, ParseInt32: auth.ParseWAPLinkListInt32,
		ConvertInt32: auth.ConvertWAPLinkListInt32, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		CheckCurrent: auth.WAPCheckCurrentPage, PageTOP: auth.WAPGetPageLinkShowTOP, PageLink: auth.WAPGetPageLink,
		UrlEncode: favoritesURLEncode, IsNumeric: legacy.CLRIsNumericZhCN, IsPending: linkListPagePending,
		IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		NewLink: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return f.WAPBLL.NewLinkBLL(instance)
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.GetListCount(ctx, where)
		},
		ListVo: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetListVo(ctx, size, page, where, fields, order, total, direction)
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
		CheckFunction: func(fun legacy.Text, page int64) error {
			link := "<a href=\"" + branding.URL(f.OfficialDomain) + "\">" + branding.Domain(f.OfficialDomain) + "</a>"
			return auth.CheckWAPSelfFunction(s.WAPLoadBodyState, fun, page, auth.WAPCheckFunctionSteps{
				IndexOf:      auth.NewWAPCultureSteps(f.Culture).IndexOf,
				Registration: func() (legacy.Text, error) { return auth.ReadWAPSelfRegistration(s.WAPLoadBodyState) },
				GetLang:      func(message legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(message, s.Lang) },
				ShowTip:      base.Body.ShowTip,
				TrialMessage: legacy.TextFromString("\u8bf7\u767b\u5f55\u5b98\u65b9\u7f51\u7ad9\u83b7\u53d6\u6b63\u5f0f\u6388\u6743:" + link + "|" + link + "|" + link),
			})
		},
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured Link Book_List Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		},
	}
}

func (f LegacyFlow) bindLinkListRender(ctx context.Context, s *auth.WAPLinkListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPLinkListRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	chrome := f.bindBookAdminRender(ctx, &auth.WAPBookAdminState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookAdminRenderSteps{})
	return render.WAPLinkListRenderSteps{
		Response: chrome.Response, Top: chrome.Top, Down: chrome.Down, Convert: chrome.Convert, GetVS: chrome.GetVS,
		Clear: chrome.Clear, End: chrome.End, IndexOf: culture.IndexOf, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		WEB: func(column legacy.Text) (legacy.Text, error) {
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
		},
	}
}
