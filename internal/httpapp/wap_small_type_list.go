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

const smallTypeAddNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPSmallTypeList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPSmallTypeListPending
	}
	s, err := auth.NewWAPSmallTypeListState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadSmallTypeListHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapSmallTypeListHTTPHooks struct {
	Load   func(*auth.WAPSmallTypeListState, auth.WAPHomepageSteps, auth.WAPSmallTypeListPageSteps) error
	Render func(*auth.WAPSmallTypeListState, render.WAPSmallTypeListRenderSteps) (bool, error)
}

func (f LegacyFlow) loadSmallTypeListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPSmallTypeListState, hooks *wapSmallTypeListHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPSmallTypeList
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindSmallTypeListPage(ctx, s, h, base, auth.WAPSmallTypeListPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPSmallTypeList
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindSmallTypeListRender(ctx, s, h, base))
		return err
	})
}

func smallTypeHTTPBLL(owner any) (*repository.WAPSmallTypeBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPSmallTypeBLL)
	if !ok {
		return nil, auth.ErrWAPSmallTypeListPending
	}
	return b, nil
}

func (f LegacyFlow) bindSmallTypeListPage(ctx context.Context, s *auth.WAPSmallTypeListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPSmallTypeListPageSteps) auth.WAPSmallTypeListPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.QueryGet == nil {
		p.QueryGet = collections.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collections.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collections.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collections.URLtoWAP
	}
	if p.Trim == nil {
		p.Trim = func(v legacy.Text) (legacy.Text, error) {
			if v == nil {
				return nil, legacy.ErrCLRNullString
			}
			return v.Trim(), nil
		}
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
		if p.UserText == nil {
			p.UserText = auth.WAPUserModelAccessors().UserText
		}
	}
	if p.IsCheckUserManager == nil {
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p.IsCheckUserManager = func(id, level, admin, back legacy.Text) error {
			return auth.IsWAPCheckUserManager(id, level, admin, back, auth.WAPCheckUserManagerSteps{
				IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
				GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) }, ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password,
			})
		}
	}
	if p.IsNumeric == nil {
		p.IsNumeric = legacy.CLRIsNumericZhCN
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
	}
	if p.NewBLL == nil {
		p.NewBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewSmallTypeBLL(ctx, instance) }
	}
	if p.GetList == nil {
		p.GetList = func(owner any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetListVo(size, index, where, fields, order, total, direction)
		}
	}
	if p.Add == nil {
		p.Add = func(owner any, m *auth.WAPSmallTypeModel) (int32, error) {
			if !smallTypeAddNormalFlowVerified {
				return 0, auth.ErrWAPSmallTypeListPending
			}
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.Add(m)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured smalltypelist Exception.ToString: %w", auth.ErrWAPSmallTypeListPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(v legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPSmallTypeListPending
			}
			return auth.ErrorToWAPString(v, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPSmallTypeListPending) || errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, auth.ErrWAPLoginWapPending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindSmallTypeListRender(ctx context.Context, s *auth.WAPSmallTypeListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPSmallTypeListRenderSteps {
	return render.WAPSmallTypeListRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		URLEncode:                 personalURLEncode, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		ShowImg: func(v legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPImage(v, auth.WAPImageSteps{Lower: legacy.CLRLowerZhCN, EndsWith: auth.NewWAPCultureSteps(f.Culture).EndsWith})
		},
	}
}
