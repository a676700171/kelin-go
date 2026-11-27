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

// Enabled after this batch's two-mode, message-only owned MySQL acceptance.
const privateMessageReadNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPMessageList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMessageListPending
	}
	s, err := auth.NewWAPMessageListState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadMessageListHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPMessageListView(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMessageListViewPending
	}
	s, err := auth.NewWAPMessageListViewState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadMessageListViewHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapMessageListHTTPHooks struct {
	Load   func(*auth.WAPMessageListState, auth.WAPHomepageSteps, auth.WAPMessageListPageSteps) error
	Render func(*auth.WAPMessageListState, render.WAPMessageListRenderSteps) (bool, error)
}
type wapMessageListViewHTTPHooks struct {
	Load   func(*auth.WAPMessageListViewState, auth.WAPHomepageSteps, auth.WAPMessageListViewPageSteps) error
	Render func(*auth.WAPMessageListViewState, render.WAPMessageListViewRenderSteps) (bool, error)
}

func (f LegacyFlow) loadMessageListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPMessageListState, hooks *wapMessageListHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPMessageList
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindMessageListPage(ctx, s, h, base, auth.WAPMessageListPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPMessageList
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) loadMessageListViewHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPMessageListViewState, hooks *wapMessageListViewHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPMessageListView
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindMessageListViewPage(ctx, s, h, base, auth.WAPMessageListViewPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPMessageListView
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})}
		_, err := write(s, p)
		return err
	})
}

func privateMessageBLL(value any) (*repository.WAPPrivateMessageBLL, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := value.(*repository.WAPPrivateMessageBLL)
	if !ok {
		return nil, repository.ErrWAPPrivateMessageStoragePending
	}
	return b, nil
}

func privateMessageGetList(value any, size, index int64, where, fields, order legacy.Text, total, direction int64) (*auth.WAPMessageList, error) {
	b, err := privateMessageBLL(value)
	if err != nil {
		return nil, err
	}
	return b.GetListVo(size, index, where, fields, order, total, direction)
}

func (f LegacyFlow) bindMessageListPage(ctx context.Context, s *auth.WAPMessageListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMessageListPageSteps) auth.WAPMessageListPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.QueryGet == nil {
		p.QueryGet = collection.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collection.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collection.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collection.URLtoWAP
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.NewMessageBLL == nil {
		p.NewMessageBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewPrivateMessageBLL(ctx, instance) }
	}
	if p.Count == nil {
		p.Count = func(value any, where legacy.Text) (int32, error) {
			b, err := privateMessageBLL(value)
			if err != nil {
				return 0, err
			}
			return b.GetListCount(where)
		}
	}
	if p.GetList == nil {
		p.GetList = privateMessageGetList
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
			return nil, fmt.Errorf("%w: uncaptured MessageList Exception.ToString: %w", auth.ErrWAPMessageListPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) || errors.Is(err, repository.ErrWAPBBSListStoragePending) || errors.Is(err, auth.ErrWAPMessageListPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindMessageListViewPage(ctx context.Context, s *auth.WAPMessageListViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMessageListViewPageSteps) auth.WAPMessageListViewPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.QueryGet == nil {
		p.QueryGet = collection.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collection.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collection.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collection.URLtoWAP
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NewMessageBLL == nil {
		p.NewMessageBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewPrivateMessageBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(value any, id int64) (*auth.WAPMessageRecord, error) {
			b, err := privateMessageBLL(value)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.GetList == nil {
		p.GetList = privateMessageGetList
	}
	if p.GetLang == nil {
		p.GetLang = func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(value any, source legacy.Text) error {
			if !privateMessageReadNormalFlowVerified {
				return repository.ErrWAPPrivateMessageStoragePending
			}
			b, err := personalUserBLL(value)
			if err != nil {
				return err
			}
			return b.UpdateSQLPrivateMessageRead(ctx, source)
		}
	}
	return p
}
