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

func (f WAPHomepageRuntime) ServeWAPToGroupView(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPToGroupViewPending
	}
	s, err := auth.NewWAPToGroupViewState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadToGroupViewHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapToGroupViewHTTPHooks struct {
	Load   func(*auth.WAPToGroupViewState, auth.WAPHomepageSteps, auth.WAPToGroupViewPageSteps) error
	Render func(*auth.WAPToGroupViewState, render.WAPToGroupViewRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToGroupViewHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToGroupViewState, hooks *wapToGroupViewHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToGroupView
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindToGroupViewPage(ctx, s, h, base, auth.WAPToGroupViewPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToGroupView
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindToGroupViewRender(ctx, s, h, base))
		return err
	})
}

func toGroupViewClassBLL(owner any) (*repository.WAPClassBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPClassBLL)
	if !ok {
		return nil, auth.ErrWAPToGroupViewClassPending
	}
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b, nil
}

func (f LegacyFlow) bindToGroupViewPage(ctx context.Context, s *auth.WAPToGroupViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPToGroupViewPageSteps) auth.WAPToGroupViewPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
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
	if p.NewClassBLL == nil {
		p.NewClassBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewClassBLL(ctx, instance) }
	}
	if p.GetListCount == nil {
		p.GetListCount = func(owner any, where legacy.Text) (int32, error) {
			b, err := toGroupViewClassBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.ToGroupViewGetListCount(where)
		}
	}
	if p.GetListVo == nil {
		p.GetListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPClassList, error) {
			b, err := toGroupViewClassBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.ToGroupViewGetListVo(size, page, where, fields, order, total, direction)
		}
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.CheckCurrentPage == nil {
		p.CheckCurrentPage = auth.WAPCheckCurrentPage
	}
	if p.LinkTOP == nil {
		p.LinkTOP = auth.WAPGetPageLinkShowTOP
	}
	if p.Link == nil {
		p.Link = auth.WAPGetPageLink
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured toGroupView Exception.ToString: %w", auth.ErrWAPToGroupViewPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPToGroupViewPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPToGroupViewPending) || errors.Is(err, auth.ErrWAPToGroupViewClassPending) || errors.Is(err, auth.ErrWAPSmallTypeListPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindToGroupViewRender(ctx context.Context, s *auth.WAPToGroupViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPToGroupViewRenderSteps {
	return render.WAPToGroupViewRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		Int64Text:                 legacy.FormatCLRMembershipInt64ZhCN,
		ShowImg: func(value legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPImage(value, auth.WAPImageSteps{Lower: legacy.CLRLowerZhCN, EndsWith: auth.NewWAPCultureSteps(f.Culture).EndsWith})
		},
	}
}
