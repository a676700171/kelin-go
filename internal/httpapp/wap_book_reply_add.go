package httpapp

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Full fidelity and the separately accepted normal-flow rollout are distinct.
// Neither non-nil callbacks nor a narrow native error capture proves a flow.
type bookReplyAddCapabilities struct {
	NormalFlowProven          bool
	ExceptionBoundaryProven   bool
	VisitProven               bool
	ShowClassProven           bool
	ContinuationStorageProven bool
}

// Accepted real normal chain: .tools/reply-normal-joint-9d9eaee31fb54b57bca552492d706223.
// Failed-INSERT identity and complete CLR exception equivalence remain pending.
const bookReplyNormalFlowVerified = true

type bookReplyAddProfileChecks struct {
	Reply func(context.Context, *repository.WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error
	Main  func(context.Context, *repository.WAPUserBLL, bool) error
}

func newBookReplyAddAdmission(savedMain *repository.WAPUserBLL, proof bookReplyAddCapabilities, check bookReplyAddProfileChecks) repository.WAPBBSReplyAddAdmission {
	return func(ctx context.Context, savedReply *repository.WAPBLLConnection, command int32, source legacy.Text, captured []*auth.WAPBBSReplyParameter) error {
		full := proof.ExceptionBoundaryProven && proof.VisitProven && proof.ShowClassProven && proof.ContinuationStorageProven
		if !proof.NormalFlowProven && !full {
			return fmt.Errorf("%w: incomplete reply Add continuation capabilities", auth.ErrWAPBookReplyPending)
		}
		if check.Reply == nil || check.Main == nil {
			return fmt.Errorf("%w: saved reply/MainBLL admission profiles", auth.ErrWAPBookReplyPending)
		}
		if err := check.Reply(ctx, savedReply, command, source, captured); err != nil {
			return err
		}
		// Checking message capability is conservative, not an early evaluation of
		// the original message branch's future getters, clock or SQL construction.
		return check.Main(ctx, savedMain, true)
	}
}

func bookReplyShowClassStepsForAdd(p auth.WAPBookReplyAddSteps) auth.WAPBookReplyShowClassSteps {
	return auth.WAPBookReplyShowClassSteps{
		RequestValue: p.RequestValue, ClassText: p.ClassText,
		ClassNumber: p.ClassNumber, BookNumber: p.BookNumber,
		SiteNumber: p.SiteNumber, ErrorToString: p.ErrorToString,
	}
}

// Bind lazy saved-owner edges. Normal-flow rollout still requires pre-INSERT
// storage admission; uncaptured exception domains remain explicit failures.
func (f LegacyFlow) bindBookReplyAdd(ctx context.Context, s *auth.WAPBookReplyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession, p auth.WAPBookReplyAddSteps) auth.WAPBookReplyAddSteps {
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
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
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.Now == nil {
		p.Now = func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPBookReplyPending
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
				return nil, auth.ErrWAPBookReplyPending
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
				return auth.ErrWAPBookReplyPending
			}
			return nil
		}
	}
	if p.IsLogin == nil {
		p.IsLogin = func(user, back legacy.Text) error {
			if s == nil {
				return legacy.ErrCLRNullString
			}
			return auth.RequireWAPLogin(s.WAPLoadBodyState, user, back, auth.WAPRequireLoginSteps{
				Response: h.Response,
				URLEncode: func(value legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString(legacy.URLEncode(value)), nil
				},
			})
		}
	}
	if p.NeedPassword == nil {
		p.NeedPassword = func() error {
			if s == nil {
				return legacy.ErrCLRNullString
			}
			flag := func(site, user, ip legacy.Text) (legacy.Text, error) {
				return f.homepageFcountFlag(ctx, site, user, ip)
			}
			return f.wapPageAdminPassword(ctx, s.WAPLoadBodyState, h, base, p.RequestValue, flag, p.IndexOf)()
		}
	}
	if p.IPTime == nil {
		elapsed := f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed
		p.IPTime = func(interval int64) (bool, error) {
			return auth.IsWAPCheckIPTime(interval, auth.WAPCheckIPTimeSteps{
				MainBLL: func() (any, error) {
					if s == nil {
						return nil, legacy.ErrCLRNullString
					}
					return s.BLL, nil
				},
				Text: func(name string) (legacy.Text, error) {
					if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
						return nil, legacy.ErrCLRNullString
					}
					switch name {
					case "siteid":
						return s.SiteID, nil
					case "userid":
						return s.UserID, nil
					case "IP":
						return s.IP, nil
					}
					return nil, auth.ErrWAPReplyGuardPending
				},
				UserActionTime: elapsed,
			})
		}
	}
	guard := f.WAPCache.ReplyGuardSteps(ctx)
	if p.HasReplyToday == nil {
		p.HasReplyToday = func(site, user, book legacy.Text) (bool, error) {
			return auth.IsWAPHasReplyToday(site, user, book, guard)
		}
	}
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
	if p.NewReplyBLL == nil {
		p.NewReplyBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewBBSReplyBLL(ctx, instance) }
	}
	if p.Add == nil {
		p.Add = func(owner any, model *auth.WAPBBSReplyModel) (int64, error) {
			bll, ok := owner.(*repository.WAPBBSReplyBLL)
			if !ok {
				return 0, auth.ErrWAPBBSReplyAddPending
			}
			var main *repository.WAPUserBLL
			if s != nil && s.WAPLoadBodyState != nil {
				main, _ = s.BLL.(*repository.WAPUserBLL)
			}
			return bll.AddAdmitted(model, newBookReplyAddAdmission(main, bookReplyAddCapabilities{NormalFlowProven: bookReplyNormalFlowVerified}, bookReplyAddProfileChecks{
				Reply: func(ctx context.Context, saved *repository.WAPBLLConnection, command int32, source legacy.Text, captured []*auth.WAPBBSReplyParameter) error {
					return saved.CheckBBSReplyAddProfile(ctx, command, source, captured)
				},
				Main: func(ctx context.Context, saved *repository.WAPUserBLL, includeMessage bool) error {
					return saved.CheckBookReplyWriteProfile(ctx, includeMessage)
				},
			}))
		}
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) (int64, error) {
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return 0, repository.ErrWAPBookReplyWritePending
			}
			return bll.UpdateWAPBookReplySQL(ctx, source)
		}
	}
	if p.ClearCache == nil {
		p.ClearCache = func(key legacy.Text) error { return f.WAPCache.ClearText(auth.SIDCacheBBSRe, key) }
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBookReplyPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	if p.ShowClass == nil {
		show := f.bindBookReplyShowClass(ctx, h, base, bookReplyShowClassStepsForAdd(p))
		p.ShowClass = func(frame *auth.WAPBookReplyState) error { return auth.LoadWAPBookReplyShowClass(frame, show) }
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || errors.Is(err, auth.ErrWAPReplyGuardPending) ||
			errors.Is(err, repository.ErrWAPBookReplyWritePending) || errors.Is(err, repository.ErrWAPBBSReplyStoragePending) ||
			wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return bindBookReplyNativeException(p)
}
