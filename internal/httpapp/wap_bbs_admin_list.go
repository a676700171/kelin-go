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

func (f WAPHomepageRuntime) ServeWAPBBSAdminList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPBBSAdminListPending
	}
	s, err := auth.NewWAPBBSAdminListState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBBSAdminListHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBBSAdminListHTTPHooks struct {
	Load   func(*auth.WAPBBSAdminListState, auth.WAPHomepageSteps, auth.WAPBBSAdminListPageSteps) error
	Render func(*auth.WAPBBSAdminListState, render.WAPBBSAdminListRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBBSAdminListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBBSAdminListState, hooks *wapBBSAdminListHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBBSAdminList
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBBSAdminListPage(ctx, s, h, base, auth.WAPBBSAdminListPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBBSAdminList
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindBBSAdminListRender(ctx, s, h, base))
		return err
	})
}

func (f LegacyFlow) bindBBSAdminListPage(ctx context.Context, s *auth.WAPBBSAdminListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBBSAdminListPageSteps) auth.WAPBBSAdminListPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	read := f.bindBookListNew(ctx, &auth.WAPBookListState{WAPLoadBodyState: frame}, h, base, auth.WAPBookListNewSteps{})
	manager := f.bindBookLockPage(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, auth.WAPBookLockPageSteps{
		RequestValue: p.RequestValue,
		ShowTip:      p.ShowTip,
	})
	function := f.bindBookListClass(ctx, &auth.WAPBookListState{WAPLoadBodyState: frame}, h, base, auth.WAPBookListClassSteps{ShowTip: p.ShowTip})
	if p.RequestValue == nil {
		p.RequestValue = read.RequestValue
	}
	if p.Query == nil {
		p.Query = read.Query
	}
	if p.CheckManager == nil {
		p.CheckManager = manager.CheckManager
	}
	if p.ShowTip == nil {
		p.ShowTip = manager.ShowTip
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.NewBLL == nil {
		p.NewBLL = read.NewBBS
	}
	if p.GetListCount == nil {
		p.GetListCount = read.Count
	}
	if p.GetListVo == nil {
		p.GetListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			bll, ok := owner.(*repository.WAPBBSListBLL)
			if !ok {
				return nil, repository.ErrWAPBBSListStoragePending
			}
			rows, err := bll.GetAdminListVo(size, page, where, fields, order, total, direction)
			if rows == nil || err != nil {
				return nil, err
			}
			return &auth.WAPBBSList{Rows: rows}, nil
		}
	}
	if p.CheckFunction == nil {
		p.CheckFunction = function.CheckFunction
	}
	if p.SetClassText == nil {
		p.SetClassText = func(model *auth.WAPClassModel, name string, value legacy.Text) error {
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
				return auth.ErrWAPBBSAdminListPending
			}
			return nil
		}
	}
	if p.SetClassNumber == nil {
		p.SetClassNumber = func(model *auth.WAPClassModel, name string, value int64) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if base.Class.ObserveSet != nil {
				if err := base.Class.ObserveSet(model, name, value); err != nil {
					return err
				}
			}
			if name != "classid" {
				return auth.ErrWAPBBSAdminListPending
			}
			model.ClassID = value
			return nil
		}
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if owner == nil {
				return legacy.ErrCLRNullString
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBBSAdminListWritePending
			}
			_, err := bll.UpdateWAPBBSAdminListSQL(ctx, source)
			return err
		}
	}
	if p.SetTotal == nil {
		p.SetTotal = func(site, class legacy.Text, total int64) error {
			if f.WAPCache == nil {
				return auth.ErrWAPClassTotalPending
			}
			return f.WAPBLL.SetWAPClassTotal(ctx, f.WAPCache.InstanceName, site, class, total)
		}
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.URLEncode == nil {
		p.URLEncode = personalURLEncode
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
			return nil, fmt.Errorf("%w: uncaptured admin_userlistWAP Exception.ToString: %w", auth.ErrWAPBBSAdminListPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBBSAdminListPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPBBSAdminListPending) || errors.Is(err, repository.ErrWAPBBSAdminListWritePending) || errors.Is(err, auth.ErrWAPClassTotalPending) || errors.Is(err, auth.ErrWAPCheckFunctionPending) ||
			read.IsPending != nil && read.IsPending(err) || manager.IsPending != nil && manager.IsPending(err) ||
			prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindBBSAdminListRender(ctx context.Context, s *auth.WAPBBSAdminListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPBBSAdminListRenderSteps {
	return render.WAPBBSAdminListRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		URLEncode:                 personalURLEncode,
	}
}
