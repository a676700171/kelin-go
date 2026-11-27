package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPToGroupInfo(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPToGroupInfoPending
	}
	s, err := auth.NewWAPToGroupInfoState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadToGroupInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapToGroupInfoHTTPHooks struct {
	Load   func(*auth.WAPToGroupInfoState, auth.WAPHomepageSteps, auth.WAPToGroupInfoPageSteps) error
	Render func(*auth.WAPToGroupInfoState, render.WAPToGroupInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToGroupInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToGroupInfoState, hooks *wapToGroupInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToGroupInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindToGroupInfoPage(ctx, s, h, auth.WAPToGroupInfoPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToGroupInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindToGroupInfoRender(ctx, s, h, base))
		return err
	})
}

func (f LegacyFlow) bindToGroupInfoPage(ctx context.Context, s *auth.WAPToGroupInfoState, h *WAPHomepageHTTP, p auth.WAPToGroupInfoPageSteps) auth.WAPToGroupInfoPageSteps {
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.Query == nil {
		p.Query = collections.QueryGet
	}
	if p.Form == nil {
		p.Form = collections.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collections.URLDecode
	}
	if p.URLToWAP == nil {
		p.URLToWAP = collections.URLtoWAP
	}
	if p.NewSmallTypeBLL == nil {
		p.NewSmallTypeBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewSmallTypeBLL(ctx, instance) }
	}
	if p.GetSmallTypes == nil {
		p.GetSmallTypes = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetListVo(size, page, where, fields, order, total, direction)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured toGroupInfo Exception.ToString: %w", auth.ErrWAPToGroupInfoPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPToGroupInfoPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPToGroupInfoPending) || errors.Is(err, auth.ErrWAPSmallTypeListPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindToGroupInfoRender(ctx context.Context, s *auth.WAPToGroupInfoState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPToGroupInfoRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPToGroupInfoRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		URLEncode:                 personalURLEncode, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		UserText: base.Body.User.UserText, UserNumber: base.Body.User.UserNumber, UserDate: personalModelDate,
		MyID: func(value, lang legacy.Text) (legacy.Text, error) {
			return auth.GetWAPMyID(value, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		},
		Manager: func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
		},
		IDEndTime: func(site, user int64, value legacy.CLRDateTimeValue, lang legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPIDEndTimeText(site, user, value, lang, f.wapMembershipSteps(base.Body.Clock))
		},
		ShowImg: func(value legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPImage(value, auth.WAPImageSteps{Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith})
		},
	}
}
