package httpapp

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Defaults are the captured Framework zh-CN profile, not host CurrentCulture.
// A caller using another original profile must supply its compatible formats.
type WAPMembershipFormatting struct {
	Int64Text  func(int64) (legacy.Text, error)
	DateText   func(legacy.Text, legacy.CLRDateTimeValue) (legacy.Text, error)
	FixedText  func(float64, legacy.Text) (legacy.Text, error)
	ParseInt64 func(legacy.Text) (int64, error)
}

// Defaults describe the captured Framework zh-CN, not generic CurrentCulture.
type WAPFcountFlagFormatting struct {
	ParseInt64 func(legacy.Text) (int64, error)
	Int64Text  func(int64) (legacy.Text, error)
}

func (f LegacyFlow) homepageFcountFlag(ctx context.Context, site, user, ip legacy.Text) (legacy.Text, error) {
	format := f.WAPFcountFlagFormat
	if format.ParseInt64 == nil {
		format.ParseInt64 = auth.ParseWAPFcountSubMoneyFlagInt64ZhCN
	}
	if format.Int64Text == nil {
		format.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	return f.WAPCache.GetFcountSubMoneyFlag(ctx, site, user, ip, auth.WAPFcountSubMoneyFlagSteps{
		ParseInt64: format.ParseInt64, Int64Text: format.Int64Text,
	})
}

func (f LegacyFlow) wapMembershipSteps(clock func() (time.Time, error)) auth.WAPIDEndTimeSteps {
	format := f.WAPMembershipFormat
	if format.Int64Text == nil {
		format.Int64Text = f.WAPInt64Format
	}
	if format.Int64Text == nil {
		format.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if format.DateText == nil {
		format.DateText = legacy.FormatCLRMembershipDateZhCN
	}
	if format.FixedText == nil {
		format.FixedText = legacy.FormatCLRMembershipDoubleZhCN
	}
	if format.ParseInt64 == nil {
		format.ParseInt64 = legacy.ParseCLRMembershipInt64ZhCN
	}
	return auth.WAPIDEndTimeSteps{
		Int64Text: format.Int64Text, DateText: format.DateText,
		FixedText: format.FixedText, ParseInt64: format.ParseInt64,
		Now: func() (legacy.CLRDateTimeValue, error) {
			if clock != nil {
				now, err := clock()
				if err != nil {
					return legacy.CLRDateTimeValue{}, err
				}
				return legacy.CLRBusinessDateTime(now, 2)
			}
			if f.Now == nil {
				return legacy.CLRDateTimeValue{}, wapHomepageHTTPPending("business DateTime.Now")
			}
			return legacy.CLRBusinessDateTime(f.Now(), 2)
		},
	}
}

func (f LegacyFlow) bindHomepageView(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState) auth.WAPHomepageSteps {
	if p.Completion.Tail.CheckView != nil {
		return p
	}
	view := f.homepageViewSteps(ctx, p)
	p.Completion.Tail.CheckView = func() error { return auth.CheckWAPUserView(s, view) }
	return p
}

// The HTTP caller already owns the acquired session and output transport.
// Password output uses the base view renderer; Visit is owned by its caller.
func (f LegacyFlow) bindHomepageViewHTTP(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPHomepageSteps {
	if p.Completion.Tail.CheckView != nil {
		return p
	}
	view := f.homepageViewSteps(ctx, p)
	message := f.homepageNeedPasswordSteps(p, s, h)
	view.ShowPassword = func(tip, back legacy.Text) error {
		return auth.ShowWAPLiveNeedPassword(s, tip, back, message)
	}
	p.Completion.Tail.CheckView = func() error { return auth.CheckWAPUserView(s, view) }
	return p
}

func (f LegacyFlow) homepageViewSteps(ctx context.Context, p auth.WAPHomepageSteps) auth.WAPCheckUserViewSteps {
	view := auth.WAPCheckUserViewModelSteps(p.Body.User)
	view.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	view.Manager = func(user, level, admin legacy.Text) (bool, error) {
		return auth.IsWAPUserManager(user, level, admin, view.IndexOf)
	}
	view.RolePass = func(user, class legacy.Text) (bool, error) {
		return f.WAPCache.IsUserRightPASS(ctx, user, class)
	}
	format := f.wapMembershipSteps(p.Body.Clock)
	view.Days = func(site, user int64, end time.Time) (int64, error) {
		value, err := legacy.CLRBusinessDateTime(end, 0)
		if err != nil {
			return 0, err
		}
		return auth.ShowWAPIDEndTime(site, user, value, format)
	}
	view.DayText = func(site, user int64, end time.Time, lang legacy.Text) (legacy.Text, error) {
		value, err := legacy.CLRBusinessDateTime(end, 0)
		if err != nil {
			return nil, err
		}
		return auth.ShowWAPIDEndTimeText(site, user, value, lang, format)
	}
	view.MyID = func(id, lang legacy.Text) (legacy.Text, error) {
		return auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: view.IndexOf})
	}
	view.Card = func(site, ids, lang legacy.Text) (legacy.Text, error) {
		return f.WAPCache.GetCardIDNames(ctx, site, ids, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: view.IndexOf})
	}
	view.GetLang, view.ShowTip = p.Body.User.GetLang, p.Body.ShowTip
	view.Query, view.Request = p.Page.Query, p.Body.RequestValue
	view.Lower, view.Numeric, view.Parse = legacy.CLRLowerZhCN, legacy.CLRIsNumericZhCN, legacy.ParseCLRInt64ZhCN
	view.Visit = p.Page.Visit
	view.UpdateSQL = f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).UpdateSQL
	view.Flag = func(site, user, ip legacy.Text) (legacy.Text, error) {
		return f.homepageFcountFlag(ctx, site, user, ip)
	}
	return view
}
