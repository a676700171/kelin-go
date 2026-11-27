package httpapp

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPToGroupBuy(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPToGroupBuyPending
	}
	s, err := auth.NewWAPToGroupBuyState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadToGroupBuyHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapToGroupBuyHTTPHooks struct {
	Load   func(*auth.WAPToGroupBuyState, auth.WAPHomepageSteps, auth.WAPToGroupBuyPageSteps) error
	Render func(*auth.WAPToGroupBuyState, render.WAPToGroupBuyRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToGroupBuyHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToGroupBuyState, hooks *wapToGroupBuyHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToGroupBuy
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindToGroupBuyPage(ctx, s, h, base, auth.WAPToGroupBuyPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToGroupBuy
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindToGroupBuyRender(ctx, s, h, base))
		return err
	})
}

func groupBuyUserDecimal(owner any, name string) (legacy.Decimal, error) {
	value, err := personalModelValue(owner, name)
	if err != nil {
		return legacy.Decimal{}, err
	}
	d, ok := value.(legacy.Decimal)
	if !ok {
		return legacy.Decimal{}, auth.ErrWAPToGroupBuyPending
	}
	return d, nil
}

func (f LegacyFlow) bindToGroupBuyPage(ctx context.Context, s *auth.WAPToGroupBuyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPToGroupBuyPageSteps) auth.WAPToGroupBuyPageSteps {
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
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.NewSmallTypeBLL == nil {
		p.NewSmallTypeBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewSmallTypeBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPSmallTypeModel, error) {
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
	}
	if p.UserDecimal == nil {
		p.UserDecimal = groupBuyUserDecimal
	}
	if p.UserDate == nil {
		p.UserDate = personalModelDate
	}
	if p.MD5 == nil {
		p.MD5 = legacy.MD5Text
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.CheckIP == nil {
		p.CheckIP = func(interval int64) (bool, error) {
			if f.WAPBLL == nil {
				return false, auth.ErrWAPToGroupBuyPending
			}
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
					return nil, auth.ErrWAPToGroupBuyPending
				},
				UserActionTime: f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed,
			})
		}
	}
	if p.Now == nil {
		p.Now = f.wapMembershipSteps(base.Body.Clock).Now
	}
	if p.FixedText == nil {
		p.FixedText = legacy.FormatCLRMembershipDoubleZhCN
	}
	if p.GeneralDate == nil {
		p.GeneralDate = legacy.FormatCLRVisitGeneralDateZhCN
	}
	if p.OrderDate == nil {
		p.OrderDate = legacy.FormatCLRPostPurchaseDateZhCN
	}
	if p.AddDays == nil {
		p.AddDays = legacy.CLRDateTimeAddWholeDays
	}
	// Date primitives are verified independently; successful payments still
	// require their own user/order storage acceptance.
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(any, legacy.Text) error {
			return fmt.Errorf("%w: complete user/order payment storage acceptance", auth.ErrWAPToGroupBuyPending)
		}
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	return p
}

func (f LegacyFlow) bindToGroupBuyRender(ctx context.Context, s *auth.WAPToGroupBuyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPToGroupBuyRenderSteps {
	shared := f.bindToGroupInfoRender(ctx, &auth.WAPToGroupInfoState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base)
	return render.WAPToGroupBuyRenderSteps{WAPToGroupInfoRenderSteps: shared, UserDecimal: groupBuyUserDecimal, Fixed2: legacy.FormatCLRDecimalFixed2ZhCN}
}
