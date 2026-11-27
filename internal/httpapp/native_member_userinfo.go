package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberUserInfoStore interface {
	ReadSummary(context.Context, int64, int64, legacy.Text) (repository.NativeMemberUserInfoSummary, error)
	VisitZoneCount(context.Context, int64, int64) (int64, error)
	SaveVisitZone(context.Context, int64, int64, int64, int64, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
	TodayZoneCount(context.Context, int64) (int64, error)
	ReadZoneFlag(context.Context, int64, int64, legacy.Text) (legacy.Text, error)
	IncrementZone(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	WriteZoneFlag(context.Context, int64, int64, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
	ReadClan(context.Context, int64) ([][2]legacy.Text, error)
	ReadFriendRemark(context.Context, int64, int64, int64) (legacy.Text, error)
	AdvanceAction4(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	CompletedActionCount(context.Context, int64, int64) (int64, error)
	RewardActions(context.Context, int64, int64, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	SaveActionBankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
	ReadBackground(context.Context, int64, int64) (legacy.Text, error)
}

type NativeMemberUserInfoPresentationInput struct {
	Page                                                          frontend.PageContext
	Site                                                          *auth.SiteInfo
	Viewer, Target                                                *auth.UserInfo
	Identity                                                      *auth.NativeMemberIdentity
	Session                                                       *ASPNETSession
	Summary                                                       repository.NativeMemberUserInfoSummary
	Clan                                                          [][2]legacy.Text
	Background, FriendRemark, Permissions, ViewerText, TargetText legacy.Text
	TodayCount                                                    int64
	BackURL                                                       string
	Now                                                           func() time.Time
}

// The actual producer must use registered native targets and the real
// tokenless latest guestbook handler ABI. Pending cannot fabricate a token.
type NativeMemberUserInfoPresentationProvider interface {
	PresentNativeMemberUserInfo(context.Context, NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoData, bool, error)
}

type NativeMemberUserInfoService struct {
	Base         NativeMemberProfileViewService
	Store        NativeMemberUserInfoStore
	Visits       *NativeMemberVisitExecutor
	Presentation NativeMemberUserInfoPresentationProvider
	// Set only with the separately reviewed frontend empty-backurl tip ABI.
	RewardEmptyBackURLSupported bool
}

type NativeMemberUserInfoOperationError struct {
	Stage          string
	CommonEffects  *NativeMemberCommonResult
	Receipts       []repository.NativeMemberUserInfoReceipt
	Visit          *NativeMemberVisitResult
	RetryForbidden bool
	Cause          error
}

func (e *NativeMemberUserInfoOperationError) Error() string {
	return "native member space failed at " + e.Stage
}
func (e *NativeMemberUserInfoOperationError) Unwrap() error { return e.Cause }

var _ frontend.MemberUserInfoPageService = NativeMemberUserInfoService{}
var _ NativeMemberUserInfoStore = repository.NativeMemberUserInfoRepository{}

func nativeUserInfoReceiptReturned(receipt repository.NativeMemberUserInfoReceipt) bool {
	return receipt.Attempted && receipt.Committed && receipt.ReadBackVerified
}

// This executes the real original ordered chain, not a WAP/ASPX bridge or an
// already-ready DTO. Each command has its own autocommit receipt. A failure
// retains the committed prefix and never retries or rolls it back.
func (s NativeMemberUserInfoService) LoadMemberUserInfoPage(ctx context.Context, r *http.Request) (result frontend.MemberUserInfoResult, err error) {
	progress := &NativeMemberUserInfoOperationError{Stage: "request"}
	release := func() {}
	defer func() {
		defer release()
		if err == nil && result.RedirectURL == "" {
			progress.Stage = "native userinfo presentation"
			err = frontend.ValidateMemberUserInfoView(result.View)
		}
		if err != nil {
			progress.Cause = err
			if progress.CommonEffects != nil {
				progress.RetryForbidden = progress.RetryForbidden || progress.CommonEffects.RetryForbidden
				for _, receipt := range progress.CommonEffects.Receipts {
					progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
				}
			}
			for _, receipt := range progress.Receipts {
				progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
			}
			if progress.Visit != nil {
				progress.RetryForbidden = progress.RetryForbidden || progress.Visit.RetryForbidden
				for _, receipt := range progress.Visit.Receipts {
					progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
				}
			}
			err = progress
			result = frontend.MemberUserInfoResult{}
		}
	}()
	if nativeMemberLoginMissing(s.Store) || s.Visits == nil {
		return result, repository.ErrNativeMemberUserInfo
	}
	f, unlock, err := s.Base.open(ctx, r, frontend.MemberUserInfoPath)
	release = unlock
	if err != nil {
		return result, err
	}
	progress.CommonEffects = &f.page.effects
	view := frontend.MemberUserInfoView{PageContext: f.page.context, Outcome: frontend.MemberUserInfoPending, CustomLayout: f.page.layout, Home: frontend.BookListLink{Key: "home", Label: "home", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {f.page.context.SiteID}}.Encode()}, ErrorReturn: frontend.BookListLink{Key: "source", Label: "return", URL: f.back}}
	result.Status, result.SetCookies, result.View = http.StatusOK, slices.Clone(f.cookies), view
	finish := func(outcome frontend.MemberUserInfoOutcome, status int) (frontend.MemberUserInfoResult, error) {
		view.Outcome = outcome
		result.Status, result.View = status, view
		return result, nil
	}
	if f.page.access != NativeMemberLoginAllowed {
		return finish(frontend.MemberUserInfoDenied, http.StatusForbidden)
	}
	progress.Stage = "original target lookup"
	targetText, err := legacy.NativeMemberRequestValue(f.values, "touserid", f.page.filter)
	if err != nil {
		return result, err
	}
	if !auth.NativeMemberProfileSourceNumeric(targetText) {
		targetText = legacy.TextFromString("0")
	}
	targetID, err := legacy.ParseCLRInt64ZhCN(targetText)
	if err != nil {
		return result, err
	}
	target, err := s.Base.Pages.Profiles.GetUserInfo(ctx, targetID, f.page.envelope.Site.SiteID, s.Base.Now())
	if err != nil {
		return result, err
	}
	if target == nil {
		return finish(frontend.MemberUserInfoMissing, http.StatusNotFound)
	}
	if target.UserID != targetID || target.UserID <= 0 || target.SiteID != f.page.envelope.Site.SiteID || !target.LatestProfileFieldsRead {
		return result, repository.ErrNativeMemberUserInfo
	}
	if target.LockUser == 1 {
		return finish(frontend.MemberUserInfoLocked, http.StatusForbidden)
	}
	targetCopy := *target
	target = &targetCopy
	viewerText := legacy.TextFromString("0")
	viewerID := int64(0)
	var viewer *auth.UserInfo
	if f.page.envelope.Identity.Member != nil {
		identity := f.page.envelope.Identity.Member
		viewerText = slices.Clone(identity.PasswordIdentity().UserIDText)
		record := identity.Record()
		viewerID = record.UserID
		if f.page.user == nil || f.page.user.UserID != viewerID || f.page.user.SiteID != record.SiteID || record.SiteID != target.SiteID || !f.page.user.LatestProfileFieldsRead {
			return result, repository.ErrNativeMemberUserInfo
		}
		copy := *f.page.user
		viewer = &copy
	}
	progress.Stage = "original IDName"
	permissions, err := auth.GetWAPIDName(legacy.TextFromString(f.page.context.SiteID), targetText, legacy.TextFromString(target.ManagerLevel), legacy.TextFromString(f.page.context.Lang), func(_ legacy.Text, user legacy.Text) (bool, error) {
		return s.Base.Storage.IsClassAdmin(ctx, target.SiteID, user)
	})
	if err != nil {
		return result, err
	}
	progress.Stage = "original ordered summary reads"
	summary, err := s.Store.ReadSummary(ctx, target.SiteID, target.UserID, targetText)
	if err != nil {
		return result, err
	}
	appendCommand := func(receipt repository.NativeMemberUserInfoReceipt, e error) error {
		progress.Receipts = append(progress.Receipts, receipt)
		if e != nil {
			return e
		}
		if !nativeUserInfoReceiptReturned(receipt) {
			return repository.ErrNativeMemberUserInfo
		}
		return nil
	}
	if !slices.Equal(viewerText, targetText) {
		progress.Stage = "original visit-zone count"
		count, e := s.Store.VisitZoneCount(ctx, viewerID, targetID)
		if e != nil {
			return result, e
		}
		progress.Stage = "original visit-zone update or insert"
		receipt, e := s.Store.SaveVisitZone(ctx, target.SiteID, viewerID, targetID, count, slices.Clone(f.page.nickname), legacy.TextFromString(target.Nickname))
		if e = appendCommand(receipt, e); e != nil {
			return result, e
		}
	}
	progress.Stage = "original today-zone count"
	today, err := s.Store.TodayZoneCount(ctx, targetID)
	if err != nil {
		return result, err
	}
	progress.Stage = "original fcount dedup flag"
	ip := legacy.TextFromString(f.page.ip)
	flag, err := s.Store.ReadZoneFlag(ctx, target.SiteID, viewerID, ip)
	if err != nil {
		return result, err
	}
	if s.Base.Pages.Matching.IndexOf == nil {
		return result, repository.ErrNativeMemberUserInfo
	}
	marker := legacy.TextFromString("ZONE" + targetText.String())
	index, err := s.Base.Pages.Matching.IndexOf(flag, marker)
	if err != nil {
		return result, err
	}
	if index < 0 {
		progress.Stage = "original target ZoneCount increment"
		receipt, e := s.Store.IncrementZone(ctx, target.SiteID, targetID)
		if e = appendCommand(receipt, e); e != nil {
			return result, e
		}
		next := append(append(slices.Clone(flag), marker...), ',')
		progress.Stage = "original fcount flag update"
		receipt, e = s.Store.WriteZoneFlag(ctx, target.SiteID, viewerID, ip, next)
		if e = appendCommand(receipt, e); e != nil {
			return result, e
		}
	}
	progress.Stage = "original unscoped clan read"
	clan, err := s.Store.ReadClan(ctx, targetID)
	if err != nil {
		return result, err
	}
	remark := legacy.Text{}
	if viewerID != 0 {
		progress.Stage = "original two-read friend remark"
		remark, err = s.Store.ReadFriendRemark(ctx, target.SiteID, viewerID, targetID)
		if err != nil {
			return result, err
		}
	}
	progress.Stage = "original VisiteCount"
	nickname := legacy.TextFromString(target.Nickname)
	if len(nickname) > 20 {
		nickname = nickname[:20]
	}
	action := legacy.TextFromString("\u6d4f\u89c8<a href=\"/bbs/userinfo.aspx?siteid=" + f.page.context.SiteID + "&amp;classid=" + f.page.context.ClassID + "&amp;touserid=" + targetText.String() + "\">" + nickname.String() + "\u7a7a\u95f4</a>")
	// Latest UBB_Expand.wml._title has no initializer/constructor assignment;
	// website PageWap and this Page_Load never assign it. Keep the real null.
	frame, err := s.Base.Pages.VisitFrame(ctx, r, f.values, f.session, f.page, action, nil)
	if err != nil {
		return result, err
	}
	visit, err := s.Visits.ExecuteVisit(ctx, frame)
	progress.Visit = &visit
	if err != nil {
		return result, err
	}
	if !visit.Returned {
		return result, ErrNativeMemberVisitUnconfirmed
	}
	progress.Stage = "original Action_user_doit(4) cached viewer decision"
	plan, err := auth.PlanNativeMemberUserInfoAction(f.page.envelope.Site, viewer, viewerText, s.Base.Now())
	if err != nil {
		return result, err
	}
	if plan.NeedsProgress {
		progress.Stage = "original action4 progress"
		receipt, e := s.Store.AdvanceAction4(ctx, target.SiteID, viewerID)
		if e = appendCommand(receipt, e); e != nil {
			return result, e
		}
		if plan.NeedsCompletedCount {
			progress.Stage = "original completed action count"
			count, e := s.Store.CompletedActionCount(ctx, target.SiteID, viewerID)
			if e != nil {
				return result, e
			}
			if plan.MatchesCompleted(count) {
				money, e := legacy.ParseCLRInt64ZhCN(plan.Money)
				if e != nil {
					return result, e
				}
				experience, e := legacy.ParseCLRInt64ZhCN(plan.Experience)
				if e != nil {
					return result, e
				}
				progress.Stage = "original action reward"
				receipt, e = s.Store.RewardActions(ctx, target.SiteID, viewerID, money, experience)
				if e = appendCommand(receipt, e); e != nil {
					return result, e
				}
				date, e := legacy.CLRBusinessDateTime(s.Base.Now().In(legacy.Shanghai()), 2)
				if e != nil {
					return result, e
				}
				dateText, e := legacy.FormatCLRVisitGeneralDateZhCN(date)
				if e != nil {
					return result, e
				}
				progress.Stage = "original action bank log"
				receipt, e = s.Store.SaveActionBankLog(ctx, target.SiteID, viewerID, plan.Money, slices.Clone(f.page.nickname), legacy.TextFromString("\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]"), ip)
				if e = appendCommand(receipt, e); e != nil {
					return result, e
				}
				// Original tip terminates before background/ASPX reads. The
				// frozen renderer cannot express its empty-backurl branch.
				if !s.RewardEmptyBackURLSupported {
					return finish(frontend.MemberUserInfoPending, http.StatusServiceUnavailable)
				}
				view.Outcome = frontend.MemberUserInfoRewardNotice
				view.ErrorReturn = frontend.BookListLink{}
				view.RewardNotice = &frontend.MemberUserInfoRewardReceipt{ViewerUserID: strconv.FormatInt(viewerID, 10), TaskCount: strconv.FormatInt(count, 10), MoneyName: f.page.envelope.Site.SiteMoneyName, Money: plan.Money.String(), Experience: plan.Experience.String(), Completed: true, ReadBackVerified: true, SourceReturnEmpty: true}
				result.View = view
				return result, nil
			}
		}
	}
	progress.Stage = "original ASPX GetBGimage read"
	background, err := s.Store.ReadBackground(ctx, target.SiteID, targetID)
	if err != nil {
		return result, err
	}
	if nativeMemberLoginMissing(s.Presentation) {
		return finish(frontend.MemberUserInfoPending, http.StatusServiceUnavailable)
	}
	input := NativeMemberUserInfoPresentationInput{Page: f.page.context, Site: f.page.envelope.Site, Viewer: viewer, Target: target, Identity: f.page.envelope.Identity.Member, Session: f.session, Summary: summary, Clan: clan, Background: background, FriendRemark: remark, Permissions: permissions, ViewerText: viewerText, TargetText: targetText, TodayCount: today, BackURL: f.back, Now: s.Base.Now}
	progress.Stage = "actual registered UserInfo presentation"
	data, pending, err := s.Presentation.PresentNativeMemberUserInfo(ctx, input)
	if err != nil {
		return result, err
	}
	if pending {
		return finish(frontend.MemberUserInfoPending, http.StatusServiceUnavailable)
	}
	if data == nil || data.UserID != strconv.FormatInt(targetID, 10) {
		return result, repository.ErrNativeMemberUserInfo
	}
	view.Outcome, view.Data = frontend.MemberUserInfoReady, data
	view.Admission = nativeMemberUserInfoAdmission(viewerID, targetID, viewerText, targetText)
	result.View = view
	return result, nil
}
