package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Normal publication needs its own real isolated acceptance, not reply proof.
const bookAddNormalFlowVerified = false

// Explicit local development access is not a compatibility acceptance result.
func (f LegacyFlow) bookAddNormalAllowed(h *WAPHomepageHTTP) bool {
	if bookAddNormalFlowVerified {
		return true
	}
	if !f.AllowUnverifiedLocalBookAdd {
		return false
	}
	r, err := h.incoming()
	if err != nil {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

func newBookAddAdmission(main *repository.WAPUserBLL, normalAllowed bool) repository.WAPBBSAddAdmission {
	return func(ctx context.Context, saved *repository.WAPBLLConnection, held *sql.Conn, model *auth.WAPBBSModel) error {
		if !normalAllowed {
			return fmt.Errorf("%w: normal post continuation acceptance", auth.ErrWAPBookAddPending)
		}
		if model == nil || saved == nil {
			return legacy.ErrCLRNullString
		}
		// The original reward and optional banklog are independent commands.
		// A missing banklog adapter must be rejected before committing the post.
		if model.SendMoney > 0 {
			return fmt.Errorf("%w: reward banklog storage", auth.ErrWAPBookAddPending)
		}
		return main.CheckBookAddRewardProfileOn(ctx, saved, held)
	}
}

func (f LegacyFlow) bindBookAddSubmit(ctx context.Context, s *auth.WAPBookAddState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession, p auth.WAPBookAddSubmitSteps) auth.WAPBookAddSubmitSteps {
	page := f.bindBookAddPage(ctx, s, h, base, auth.WAPBookAddPageSteps{})
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
	}
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.ArrayPart == nil {
		p.ArrayPart = page.ArrayPart
	}
	if p.SiteDefault == nil {
		p.SiteDefault = page.SiteDefault
	}
	if p.IsNumeric == nil {
		p.IsNumeric = page.IsNumeric
	}
	if p.IndexOf == nil {
		p.IndexOf = page.IndexOf
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.IsCheckManager == nil {
		p.IsCheckManager = page.IsCheckManager
	}
	if p.MyID == nil {
		p.MyID = page.MyID
	}
	if p.CardIDNames == nil {
		p.CardIDNames = page.CardIDNames
	}
	if p.Now == nil {
		p.Now = func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPBookAddPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 0)
		}
	}
	if p.Session == nil {
		p.Session = func() (any, error) { return session, nil }
	}
	if p.SessionGet == nil {
		p.SessionGet = func(owner any, key legacy.Text) (any, error) {
			value, ok := owner.(*ASPNETSession)
			if !ok || value == nil {
				return nil, legacy.ErrCLRNullString
			}
			if key.String() != "content" {
				return nil, auth.ErrWAPBookAddPending
			}
			text, exists := value.GetText("content")
			if !exists {
				return nil, nil
			}
			return text, nil
		}
	}
	if p.SessionSet == nil {
		p.SessionSet = func(owner any, key, text legacy.Text) error {
			value, ok := owner.(*ASPNETSession)
			if !ok || value == nil {
				return legacy.ErrCLRNullString
			}
			if key.String() != "content" || !value.SetText("content", text) {
				return auth.ErrWAPBookAddPending
			}
			return nil
		}
	}
	guard := f.WAPCache.ReplyGuardSteps(ctx)
	if p.DailyCount == nil {
		p.DailyCount = func(site, user, count, kind legacy.Text) (bool, error) {
			return auth.CheckWAPUserBBSCount(site, user, count, kind, guard)
		}
	}
	if p.LockUser == nil {
		p.LockUser = func(site, user, class legacy.Text) (int64, error) {
			return auth.IsWAPLockUser(site, user, class, guard)
		}
	}
	if p.NewBBSBLL == nil {
		p.NewBBSBLL = func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewBBSListBLL(ctx, instance)
		}
	}
	if p.Add == nil {
		p.Add = func(owner any, model *auth.WAPBBSModel) (int64, error) {
			normalAllowed := f.bookAddNormalAllowed(h)
			if !normalAllowed {
				return 0, fmt.Errorf("%w: normal publication acceptance", auth.ErrWAPBookAddPending)
			}
			bll, ok := owner.(*repository.WAPBBSListBLL)
			if !ok {
				return 0, repository.ErrWAPBBSAddStoragePending
			}
			var main *repository.WAPUserBLL
			if s != nil && s.WAPLoadBodyState != nil {
				main, _ = s.BLL.(*repository.WAPUserBLL)
			}
			return bll.AddAdmitted(model, newBookAddAdmission(main, normalAllowed))
		}
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) (int64, error) {
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return 0, repository.ErrWAPBBSAddStoragePending
			}
			return bll.UpdateWAPBookAddReward(ctx, source)
		}
	}
	if p.GetShowImg == nil {
		p.GetShowImg = func(title, size, module legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPTitleImage(title, size, module, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRLowerZhCN)
		}
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	if p.ClearBBS == nil {
		p.ClearBBS = func(key legacy.Text) error { return f.WAPCache.ClearText(auth.SIDCacheBBS, key) }
	}
	if p.ClearTemp == nil {
		p.ClearTemp = func(key legacy.Text) error { return f.WAPCache.ClearText(auth.SIDCacheTemp, key) }
	}
	if p.ExceptionString == nil {
		p.ExceptionString = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original post exception: %T", auth.ErrWAPBookAddPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBookAddPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || errors.Is(err, auth.ErrWAPReplyGuardPending) ||
			errors.Is(err, repository.ErrWAPBBSAddStoragePending) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
