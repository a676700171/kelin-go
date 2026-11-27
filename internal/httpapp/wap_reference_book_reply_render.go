package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindReferenceBookReplyRender(ctx context.Context, frame *auth.WAPReferenceBookReplyState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps, p render.WAPReferenceBookReplyRenderSteps) (render.WAPReferenceBookReplyRenderSteps, error) {
	if frame == nil || frame.Page == nil || frame.Page.WAPLoadBodyState == nil || frame.Page.SIDReadState == nil {
		return p, auth.ErrWAPBookReplyPending
	}
	s := frame.Page
	valid := func(current *auth.WAPBookReplyState) error {
		if current != s || frame.Page != s {
			return auth.ErrWAPBookReplyPending
		}
		return nil
	}
	p.WAPBookReplyRenderSteps = f.bindBookReplyRender(ctx, s, h, base, p.WAPBookReplyRenderSteps)
	p.SynchronizeReplyToken = true
	text := func(value *legacy.Text) func(*auth.WAPBookReplyState) (legacy.Text, error) {
		return func(current *auth.WAPBookReplyState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			return *value, nil
		}
	}
	number := func(value *int64) func(*auth.WAPBookReplyState) (int64, error) {
		return func(current *auth.WAPBookReplyState) (int64, error) {
			if err := valid(current); err != nil {
				return 0, err
			}
			return *value, nil
		}
	}
	if p.ShowAjax == nil {
		p.ShowAjax = text(&frame.ShowAjax)
	}
	if p.REB == nil {
		p.REB = text(&frame.REB)
	}
	if p.ReplyID == nil {
		p.ReplyID = text(&frame.ReplyID)
	}
	if p.ToUserID == nil {
		p.ToUserID = text(&frame.ToUserID)
	}
	if p.MainUserID == nil {
		p.MainUserID = text(&frame.MainUserID)
	}
	if p.MaxContentLength == nil {
		p.MaxContentLength = text(&frame.ContentMaximum)
	}
	if p.MoneyCost == nil {
		p.MoneyCost = text(&frame.MoneyCost)
	}
	if p.Counter == nil {
		p.Counter = number(&frame.Counter)
	}
	if p.PageSize == nil {
		p.PageSize = number(&frame.PageSize)
	}
	if p.CurrentPage == nil {
		p.CurrentPage = number(&frame.CurrentPage)
	}
	if p.GetMoneyPercent == nil {
		p.GetMoneyPercent = number(&frame.GetMoneyPercent)
	}
	if p.GetExprPercent == nil {
		p.GetExprPercent = number(&frame.GetExprPercent)
	}
	if p.SetCounter == nil {
		p.SetCounter = func(current *auth.WAPBookReplyState, n int64) error {
			if err := valid(current); err != nil {
				return err
			}
			frame.Counter = n
			return nil
		}
	}
	if p.NeedSecret == nil {
		p.NeedSecret = func(current *auth.WAPBookReplyState) (bool, error) {
			if err := valid(current); err != nil {
				return false, err
			}
			return frame.NeedSecret, nil
		}
	}
	if p.ReplyText == nil {
		p.ReplyText = auth.ReadWAPReferenceReplyText
	}
	if p.ReplyActionToken == nil {
		p.ReplyActionToken = func(current *auth.WAPBookReplyState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			object := append(append(append(append(append(legacy.Text{}, s.ID...), ':'), s.SiteID...), ':'), s.ClassID...)
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_reply_add"), object, wapReferenceActionTokenSteps(session))
		}
	}
	user := auth.WAPUserModelAccessors()
	if p.UserMoney == nil {
		p.UserMoney = func(current *auth.WAPBookReplyState) (int64, error) {
			if err := valid(current); err != nil {
				return 0, err
			}
			return user.UserNumber(current.User, "money")
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.GetMyID == nil {
		p.GetMyID = func(current *auth.WAPBookReplyState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			id, err := user.UserText(current.User, "idname")
			if err != nil {
				return nil, err
			}
			return auth.GetWAPMyID(id, current.Lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		}
	}
	if p.HeadImage == nil {
		p.HeadImage = func(start, value legacy.Text) (legacy.Text, error) {
			return auth.RenderWAPReferenceHeadImage(start, value, auth.WAPReferenceHeadImageSteps{IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, OrdinalIgnoreCaseStartsWith: referenceHeadOrdinalPrefix})
		}
	}
	if p.ColorNickname == nil {
		p.ColorNickname = func(id, value legacy.Text) (legacy.Text, error) {
			if err := valid(s); err != nil {
				return nil, err
			}
			// This temporary view frame supplies only the shared base identity to
			// the identical pure nickname helper; it never loads a page or data.
			return referenceReplyNickname(&auth.WAPBookViewState{WAPLoadBodyState: s.WAPLoadBodyState}, id, value, func() ([]*auth.WAPUserModel, error) {
				if err := valid(s); err != nil {
					return nil, err
				}
				return frame.Users, nil
			}, auth.WAPLayoutNicknameSteps{
				Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf, GetLang: auth.GetWAPLang,
				Now: func() (legacy.CLRDateTimeValue, error) {
					if f.Now == nil {
						return legacy.CLRDateTimeValue{}, auth.ErrWAPLayoutNicknamePending
					}
					return legacy.CLRBusinessDateTime(f.Now(), 2)
				}, FormatDays: legacy.FormatCLRMembershipDoubleZhCN,
			})
		}
	}
	if p.GetURLQuery == nil {
		p.GetURLQuery = func() (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("reference reply GetUrlQueryString")
			}
			return h.PageURL(s.SiteID)
		}
	}
	if p.URLEncode == nil {
		p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(legacy.URLEncode(value)), nil
		}
	}
	return p, nil
}
