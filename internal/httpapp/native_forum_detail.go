package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

type NativeForumDetailStore interface {
	ReadPost(context.Context, repository.NativeForumPostQuery) (*repository.NativeForumPostSnapshot, error)
	ReadReplies(context.Context, repository.NativeForumReplyQuery) (repository.NativeForumReplies, error)
	RecordView(context.Context, repository.NativeForumViewAuthorization, repository.NativeForumPostSnapshot) (repository.NativeForumViewResult, error)
}

type NativeForumDetailNeighbors interface {
	ReadNeighbors(context.Context, repository.NativeForumPostQuery) (repository.NativeForumNeighbors, error)
}

type NativeForumDetailActionReader interface {
	ReadActionState(context.Context, int64, int64) (repository.NativeForumDetailActionState, error)
}

type NativeForumDetailContentInput struct {
	Content            legacy.Text
	PostID, Page, Size int64
	View, ViewLeave    string
}

type NativeForumDetailContentResult struct {
	Body        frontend.BookViewContent
	Page, Pages int64
}

type NativeForumDetailContentLoader interface {
	Produce(context.Context, NativeForumDetailContentInput) (NativeForumDetailContentResult, error)
}

type NativeForumDetailService struct {
	Public              NativeForumPublicService
	Storage             NativeForumDetailStore
	Content             NativeForumDetailContentLoader
	ReplyOrderConfirmed bool
	Actions             NativeForumDetailActionReader
	ReplyBinder         NativeForumDetailReplyBinder
}

type NativeForumDetailError struct {
	Stage          string
	Common         *NativeForumPublicError
	View           *repository.NativeForumViewResult
	Visit          *NativeMemberVisitResult
	RetryForbidden bool
	Cause          error
}

func (e *NativeForumDetailError) Error() string { return "native forum detail failed at " + e.Stage }
func (e *NativeForumDetailError) Unwrap() error { return e.Cause }

var _ frontend.BookViewPageService = NativeForumDetailService{}
var _ NativeForumDetailStore = repository.NativeForumDetailRepository{}

func nativeForumDetailRole(page nativeMemberResolvedPage, matching auth.WAPCultureSteps) (bool, error) {
	admin := legacy.Text{}
	if page.class != nil {
		admin = legacy.TextFromString(page.class.Admin)
	}
	return auth.IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|03|04|"), admin, auth.WAPInputManagerSteps{
		UserID: func() (legacy.Text, error) { return legacy.TextFromString(nativeForumDetailUserText(page)), nil },
		User:   func() (any, error) { return page.user, nil },
		ManagerLevel: func(any) (legacy.Text, error) {
			if page.user == nil {
				return nil, legacy.ErrCLRNullString
			}
			return legacy.TextFromString(page.user.ManagerLevel), nil
		}, IndexOf: matching.IndexOf,
	})
}

func nativeForumDetailUserText(page nativeMemberResolvedPage) string {
	if page.user == nil {
		return "0"
	}
	return page.envelope.Identity.Member.PasswordIdentity().UserIDText.String()
}

func nativeForumDetailMetadata(post repository.NativeForumDetailPost) []frontend.BookViewField {
	var fields []frontend.BookViewField
	add := func(key, label string, value int64) {
		fields = append(fields, frontend.BookViewField{Key: key, Label: label, Text: strconv.FormatInt(value, 10)})
	}
	if post.Topic.Int64 != 0 {
		add("topic", "\u4e13\u9898", post.Topic.Int64)
	}
	// The newest template pairs totals with their zero-valued remaining/paid amounts.
	if post.Bounty.Int64 > 0 {
		add("bounty", "\u60ac\u8d4f", post.Bounty.Int64)
		add("bounty-paid", "\u5df2\u8d4f", post.AwardedBounty.Int64)
	}
	if post.Gift.Int64 > 0 {
		add("gift", "\u603b\u793c\u91d1", post.Gift.Int64)
		add("gift-sent", "\u5df2\u6d3e", post.Gift.Int64-post.RemainingGift.Int64)
		add("gift-left", "\u5269\u4f59\u793c\u91d1", post.RemainingGift.Int64)
		rule := strings.Split(post.FreeRule.String, "_")
		if len(rule) >= 2 {
			floors, amounts := strings.Split(rule[0], "|"), strings.Split(rule[1], "|")
			if len(floors) == 1 {
				fields = append(fields, frontend.BookViewField{Key: "gift-rule", Label: "\u65b9\u5f0f", Text: "\u6bcf\u4eba\u6bcf\u65e5\u4e00\u6b21\u6d3e\u793c:" + nativeMemberNoticeText(amounts[0])})
			} else if len(amounts) >= len(floors) {
				for i, floor := range floors {
					fields = append(fields, frontend.BookViewField{Key: "gift-rule-" + strconv.Itoa(i), Label: "\u65b9\u5f0f", Text: "\u697c\u5c42:" + nativeMemberNoticeText(floor) + " \u6d3e\u793c:" + nativeMemberNoticeText(amounts[i])})
				}
			} else {
				fields = append(fields, frontend.BookViewField{Key: "gift-rule-pending", Label: "\u65b9\u5f0f", Text: "\u6d3e\u793c\u914d\u7f6e\u4e0d\u5b8c\u6574\uff0c\u6682\u4e0d\u53ef\u786e\u8ba4"})
			}
		} else {
			fields = append(fields, frontend.BookViewField{Key: "gift-rule-pending", Label: "\u65b9\u5f0f", Text: "\u6d3e\u793c\u914d\u7f6e\u4e0d\u5b8c\u6574\uff0c\u6682\u4e0d\u53ef\u786e\u8ba4"})
		}
	}
	if post.Reward.Int64 > 0 {
		add("reward", "\u5956\u52b1", post.Reward.Int64)
	}
	return fields
}

func nativeForumDetailPendingFragment(message string) *frontend.BookListFragment {
	return &frontend.BookListFragment{Template: "{{.Values.message}}", Values: map[string]string{"message": message}}
}

func nativeForumDetailAccess(page nativeMemberResolvedPage, post repository.NativeForumDetailPost, admin bool) auth.NativeForumDetailAccessInput {
	in := auth.NativeForumDetailAccessInput{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID,
		PostFound: true, PostSiteID: post.SiteID, PostClassID: post.ClassID,
		CheckState: post.Check.Int64, LockState: post.Lock.Int64, ViewType: post.ViewType.Int64, ViewMoney: post.ViewMoney.Int64,
		UserIDText: nativeForumDetailUserText(page), AuthorID: post.AuthorID.String,
		SiteVersion: legacy.TextFromString(page.envelope.Site.Version), Content: legacy.TextFromString(post.Content.String),
		IsAdmin: admin, CanManageRecycle: page.filter.Manager04, CanManageReply: page.filter.Manager04,
	}
	if page.user != nil {
		in.UserID, in.Money, in.Experience, in.RMB = page.user.UserID, page.user.Money, page.user.Expr, page.user.RMB
	}
	if !post.Content.Valid {
		in.Content = nil
	}
	return in
}

func nativeForumDetailRestriction(plan auth.NativeForumDetailAccessPlan) (frontend.BookViewOutcome, int, string) {
	if plan.Locked {
		return frontend.BookViewLocked, http.StatusForbidden, "\u8be5\u5e16\u5b50\u5df2\u9501\u5b9a\u3002"
	}
	switch plan.Restriction {
	case auth.NativeForumDetailMissing:
		return frontend.BookViewNotFound, http.StatusNotFound, "\u5e16\u5b50\u4e0d\u5b58\u5728\u6216\u5df2\u5220\u9664\u3002"
	case auth.NativeForumDetailReview:
		return frontend.BookViewDenied, http.StatusForbidden, "\u5e16\u5b50\u6b63\u5728\u5ba1\u6838\u4e2d\u3002"
	case auth.NativeForumDetailLogin:
		return frontend.BookViewDenied, http.StatusUnauthorized, "\u8bf7\u5148\u767b\u5f55\u540e\u67e5\u770b\u3002"
	case auth.NativeForumDetailMoney:
		return frontend.BookViewDenied, http.StatusForbidden, fmt.Sprintf("\u67e5\u770b\u9700\u8981 %d \u91d1\u5e01\u3002", plan.Threshold)
	case auth.NativeForumDetailExperience:
		return frontend.BookViewDenied, http.StatusForbidden, fmt.Sprintf("\u67e5\u770b\u9700\u8981 %d \u7ecf\u9a8c\u3002", plan.Threshold)
	default:
		return frontend.BookViewDenied, http.StatusForbidden, "\u6682\u65e0\u6743\u9650\u67e5\u770b\u8be5\u5e16\u5b50\u3002"
	}
}

func nativeForumDetailBack(r *http.Request, page nativeMemberResolvedPage, id, listPage int64) (NativeForumReturnContext, error) {
	if values, ok := r.URL.Query()["return"]; ok {
		if len(values) != 1 {
			return NativeForumReturnContext{}, ErrNativeForumNavigation
		}
		return ParseNativeForumReturnContext(values[0], page.envelope.Site.SiteID)
	}
	return NativeForumReturnContext{SiteID: page.envelope.Site.SiteID, ClassID: id, Page: listPage, Action: "class"}, nil
}

func (s NativeForumDetailService) LoadBookViewPage(ctx context.Context, r *http.Request) (result frontend.BookViewResult, err error) {
	page, values, session, cookies, cleanup, err := s.Public.prepare(ctx, r, frontend.BookViewPath, NativeMemberLayoutView)
	defer cleanup()
	progress := &NativeForumDetailError{Stage: "common admission", Common: nativeForumError("detail common admission", err, page)}
	progress.RetryForbidden = progress.Common.RetryForbidden
	defer func() {
		if err != nil {
			progress.Cause = err
			result = frontend.BookViewResult{}
			err = progress
		}
	}()
	if err != nil {
		return result, err
	}
	read := func(key string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, key, page.filter)
	}
	view := frontend.BookViewView{PageContext: page.context, ReturnLinks: []frontend.BookListLink{{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}}.Encode()}}}
	finish := func(outcome frontend.BookViewOutcome, status int, message string) (frontend.BookViewResult, error) {
		view.Outcome, view.Message = outcome, message
		if err := frontend.ValidateBookViewView(view); err != nil {
			return frontend.BookViewResult{}, err
		}
		return frontend.BookViewResult{Status: status, View: view, SetCookies: cookies}, nil
	}
	if page.access == NativeMemberLoginDenied {
		return finish(frontend.BookViewDenied, http.StatusForbidden, page.message)
	}
	if nativeMemberLoginMissing(s.Storage) || nativeMemberLoginMissing(s.Content) {
		return result, ErrNativeForumPublicPending
	}
	postText, err := read("id")
	if err != nil {
		return result, err
	}
	postID, err := legacy.ParseCLRInt64ZhCN(postText)
	if err != nil || postID <= 0 {
		return result, ErrNativeForumNavigation
	}
	classID, err := strconv.ParseInt(page.context.ClassID, 10, 64)
	if err != nil {
		return result, err
	}
	lpage, err := read("lpage")
	if err != nil {
		return result, err
	}
	back, err := nativeForumDetailBack(r, page, classID, nativeForumNumber(lpage, 1, 1000))
	if err != nil {
		return result, err
	}
	backURL, err := back.URL()
	if err != nil {
		return result, err
	}
	back.SID = page.context.SID
	view.ReturnLinks = []frontend.BookListLink{{Key: "query", Label: "\u8fd4\u56de\u5217\u8868", URL: backURL},
		{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}}.Encode()}}
	classPath, classSettings, classCharge := "", "", ""
	if page.class != nil {
		classPath, classSettings, classCharge = page.class.TypePath, page.class.SmallImg, page.class.SubMoney
	}
	if classPath == "bbs/index.html" || classPath == "bbs/book_list.html" {
		classPath = "bbs/index.aspx"
	}
	vpage, err := read("vpage")
	if err != nil {
		return result, err
	}
	anonymous, err := s.Public.Pages.setting("KL_BBSRE_Anonymous_Open")
	if err != nil {
		return result, err
	}
	memberSize, userID := int64(0), int64(0)
	if page.user != nil {
		memberSize, userID = page.user.MaxPerPageContent, page.user.UserID
	}
	entry, err := auth.PlanNativeForumDetailEntry(auth.NativeForumDetailEntryInput{SiteID: page.envelope.Site.SiteID, ClassID: classID, UserID: userID,
		ClassPath: legacy.TextFromString(classPath), ClassSettings: legacy.TextFromString(classSettings), SiteVersion: legacy.TextFromString(page.envelope.Site.Version),
		AnonymousReplyOpen: anonymous.String() == "1", ListPage: lpage, ContentPage: vpage, MemberContentSize: memberSize, SiteContentSize: page.envelope.Site.MaxPerPageContent})
	if err != nil {
		return result, err
	}
	if !entry.Allowed {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u680f\u76ee\u5df2\u5173\u95ed\u6216\u4e0d\u662f\u8bba\u575b\u680f\u76ee\u3002")
	}
	// A class-wide charge is a separate command family. Never skip it or
	// interpret an unconfirmed purchase marker as completed payment.
	chargeNumeric, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(classCharge))
	if err != nil {
		return result, err
	}
	if chargeNumeric && classCharge != "0" {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u680f\u76ee\u67e5\u770b\u6263\u8d39\u670d\u52a1\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\u3002")
	}
	if s.Public.Authority == nil {
		return result, ErrNativeForumPublicPending
	}
	claims, err := s.Public.Authority.Active(licensing.HostDomain(r.Host), page.envelope.Site.SiteID, page.envelope.RequestTime)
	if err != nil || !claims.HasFeature("bbs") {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u5f53\u524d\u7ad9\u70b9\u672a\u5f00\u901a\u8bba\u575b\u529f\u80fd\u3002")
	}
	for _, key := range []string{"state", "buy", "needpassword", "go"} {
		value, err := read(key)
		if err != nil {
			return result, err
		}
		if len(value) != 0 {
			return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u6b64\u64cd\u4f5c\u7684\u539f\u751f\u4e1a\u52a1\u670d\u52a1\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\u3002")
		}
	}
	progress.Stage = "post read"
	snapshot, err := s.Storage.ReadPost(ctx, repository.NativeForumPostQuery{SiteID: page.envelope.Site.SiteID, PostID: postID})
	if err != nil {
		return result, err
	}
	if snapshot == nil {
		return finish(frontend.BookViewNotFound, http.StatusNotFound, "\u5e16\u5b50\u4e0d\u5b58\u5728\u6216\u5df2\u5220\u9664\u3002")
	}
	post := snapshot.Post
	if post.SiteID != page.envelope.Site.SiteID || post.ID != postID {
		return result, repository.ErrNativeForumDetail
	}
	if post.ClassID <= 0 {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u5e16\u5b50\u7684\u771f\u5b9e\u680f\u76ee\u4e0d\u53ef\u7528\u3002")
	}
	if post.Check.Int64 == 1 {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u5e16\u5b50\u6b63\u5728\u5ba1\u6838\u4e2d\u3002")
	}
	if post.ClassID != classID {
		back.SID = page.context.SID
		target, err := NativeForumDetailURL(postID, post.ClassID, back)
		if err != nil {
			return result, err
		}
		return frontend.BookViewResult{Status: http.StatusFound, RedirectURL: target, SetCookies: cookies}, nil
	}
	if page.class == nil {
		return result, ErrNativeMemberPageSource
	}
	admin, err := nativeForumDetailRole(page, s.Public.Pages.Matching)
	if err != nil {
		return result, err
	}
	in := nativeForumDetailAccess(page, post, admin)
	author := in.UserIDText == in.AuthorID
	if post.Lock.Int64 == 1 {
		view.LockReason = nativeMemberNoticeText(post.WhyLocked.String)
		return finish(frontend.BookViewLocked, http.StatusForbidden, "\u8be5\u5e16\u5b50\u5df2\u9501\u5b9a\u3002")
	}
	if post.Check.Int64 == 2 && !in.CanManageRecycle {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u65e0\u6743\u67e5\u770b\u56de\u6536\u7ad9\u5e16\u5b50\u3002")
	}
	if post.Check.Int64 == 2 {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u56de\u6536\u7ad9\u7ba1\u7406\u5458\u5bc6\u7801\u786e\u8ba4\u670d\u52a1\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\u3002")
	}
	if !admin && !author && (in.ViewType == 2 || in.ViewType == 3 || in.ViewType == 6 || in.ViewType == 7) {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u624b\u673a\u3001\u56de\u590d\u6216\u4ed8\u8d39\u51c6\u5165\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\uff0c\u6b63\u6587\u4e0d\u4f1a\u63d0\u524d\u516c\u5f00\u3002")
	}
	plan, err := auth.PlanNativeForumDetailAccess(in)
	if err != nil {
		return result, err
	}
	if !plan.PageAllowed || !plan.ShowContent {
		outcome, status, message := nativeForumDetailRestriction(plan)
		if plan.Locked {
			view.LockReason = nativeMemberNoticeText(post.WhyLocked.String)
		}
		return finish(outcome, status, message)
	}
	// The latest page has an Action_user_doit(3) tail independent of Visit.
	// An absent field/provider is not proof of an old-day no-op. Same-day
	// progress/reward must be migrated as one complete command family.
	if page.user != nil {
		if nativeMemberLoginMissing(s.Actions) {
			return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u6d4f\u89c8\u4efb\u52a1\u8fdb\u5ea6\u670d\u52a1\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\u3002")
		}
		progress.Stage = "action state admission"
		state, err := s.Actions.ReadActionState(ctx, post.SiteID, page.user.UserID)
		if err != nil {
			return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u6d4f\u89c8\u4efb\u52a1\u72b6\u6001\u4e0d\u53ef\u786e\u8ba4\uff0c\u5c1a\u672a\u5199\u5165\u9605\u6570\u3002")
		}
		if state.SiteID != post.SiteID || state.UserID != page.user.UserID {
			return result, ErrNativeMemberPageSource
		}
		effects, err := auth.PlanNativeForumDetailEffects(auth.NativeForumDetailEffectsInput{SiteID: post.SiteID, UserIDText: legacy.TextFromString(in.UserIDText), ActionNumber: 3,
			ActionTime: state.ActionTime, ActionState: legacy.TextFromString(state.ActionState), ActionStateRead: true, Now: page.envelope.RequestTime, SiteVersion: in.SiteVersion})
		if err != nil {
			return result, err
		}
		if !effects.NoOp {
			return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u5f53\u65e5\u6d4f\u89c8\u4efb\u52a1\u8fdb\u5ea6\u4e0e\u5956\u52b1\u670d\u52a1\u5c1a\u672a\u5b8c\u6574\u63a5\u5165\u3002")
		}
	}
	if post.MarkSixBetID.Int64 != 0 {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u6295\u6ce8\u6b63\u6587\u6570\u636e\u670d\u52a1\u5c1a\u672a\u63a5\u5165\u3002")
	}
	contentView, err := read("view")
	if err != nil {
		return result, err
	}
	viewLeave, err := read("viewLeave")
	if err != nil {
		return result, err
	}
	progress.Stage = "detail display date"
	storedDate := post.Date.String
	if !post.Date.Valid {
		storedDate = ""
	}
	displayDate, err := nativeForumDetailDisplayDate(storedDate)
	if err != nil {
		return result, err
	}
	progress.Stage = "content conversion"
	content, err := s.Content.Produce(ctx, NativeForumDetailContentInput{Content: in.Content, PostID: postID, Page: entry.ContentPage, Size: entry.ContentSize, View: contentView.String(), ViewLeave: viewLeave.String()})
	if errors.Is(err, ErrNativeForumPublicPending) {
		return finish(frontend.BookViewPending, http.StatusServiceUnavailable, "\u6b63\u6587\u5305\u542b\u5c1a\u672a\u8fc1\u79fb\u7684\u5bcc\u5185\u5bb9\u6216\u4fdd\u62a4\u529f\u80fd\u3002")
	}
	if err != nil {
		return result, err
	}
	view.Outcome, view.ID, view.Title, view.Date, view.Views = frontend.BookViewReady, strconv.FormatInt(post.ID, 10), nativeMemberNoticeText(post.Title.String), displayDate, strconv.FormatInt(post.Views.Int64, 10)
	view.ClassName = page.class.Name
	view.CustomLayout = page.layout
	view.Body = &content.Body
	view.Metadata = nativeForumDetailMetadata(post)
	view.TopAd = nativeForumDetailPendingFragment("\u9876\u90e8\u5e7f\u544a\u914d\u7f6e\u670d\u52a1\u5c1a\u672a\u63a5\u5165")
	view.BottomAd = nativeForumDetailPendingFragment("\u5e95\u90e8\u5e7f\u544a\u914d\u7f6e\u670d\u52a1\u5c1a\u672a\u63a5\u5165")
	// Custom down navigation replaces return links. Until it has a provider,
	// retain the real query return and explain the missing configuration below it.
	view.FooterNote = nativeForumDetailPendingFragment("\u539f\u7ad9\u5e95\u90e8\u5bfc\u822a\u53ca\u9875\u5c3e\u914d\u7f6e\u670d\u52a1\u5c1a\u672a\u63a5\u5165\uff0c\u5df2\u4fdd\u7559\u539f\u67e5\u8be2\u8fd4\u56de\u5165\u53e3")
	for _, target := range []struct {
		key, label string
		page       int64
	}{{"content-prev", "\u4e0a\u9875", content.Page - 1}, {"content-next", "\u4e0b\u9875", content.Page + 1}} {
		if target.page < 1 || target.page > content.Pages {
			continue
		}
		params := url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "id": {view.ID}, "lpage": {strconv.FormatInt(back.Page, 10)}, "return": {backURL}, "vpage": {strconv.FormatInt(target.page, 10)}}
		if page.context.SID != "" {
			params.Set("sid", page.context.SID)
		}
		view.BodyLinks = append(view.BodyLinks, frontend.BookListLink{Key: target.key, Label: target.label, URL: frontend.BookViewPath + "?" + params.Encode()})
	}
	progress.Stage = "author read"
	authorID, parseErr := strconv.ParseInt(post.AuthorID.String, 10, 64)
	if parseErr == nil && authorID > 0 {
		profile, err := s.Public.Pages.Profiles.GetUserInfo(ctx, authorID, post.SiteID, page.envelope.RequestTime)
		if err != nil {
			return result, err
		}
		if profile != nil && profile.UserID == authorID && profile.SiteID == post.SiteID {
			view.Author = &frontend.BookViewAuthor{ID: strconv.FormatInt(profile.UserID, 10), Nickname: profile.Nickname, Signature: nativeMemberNoticeText(profile.Remark), Links: []frontend.BookListLink{nativeForumPending("author-profile", "\u8d44\u6599"), nativeForumPending("author-follow", "\u5173\u6ce8")}}
			if profile.City != "" {
				view.Author.Fields = []frontend.BookViewField{{Key: "city", Label: "\u5730\u533a", Text: profile.City}}
			}
			if profile.IDName != "" {
				// IDName packs icon/color/expiry options. The native typed
				// five-argument nickname presentation seam is not bound yet.
				view.Author.Fields = append(view.Author.Fields, frontend.BookViewField{Key: "identity", Label: "\u8eab\u4efd", Text: "\u8eab\u4efd\u56fe\u6807\u8f6c\u6362\u5c1a\u672a\u63a5\u5165"})
			}
			if profile.IsOnline != "" {
				view.Author.Fields = append(view.Author.Fields, frontend.BookViewField{Key: "online", Label: "\u5728\u7ebf", Text: profile.IsOnline})
			}
			view.Author.Fields = append(view.Author.Fields,
				frontend.BookViewField{Key: "avatar-pending", Label: "\u5934\u50cf", Text: "\u5934\u50cf\u8d44\u6e90\u8f6c\u6362\u5c1a\u672a\u63a5\u5165"},
				frontend.BookViewField{Key: "color-pending", Label: "\u6635\u79f0\u989c\u8272", Text: "\u539f\u7ad9\u6635\u79f0\u989c\u8272\u8f6c\u6362\u5c1a\u672a\u63a5\u5165"},
				frontend.BookViewField{Key: "icons-pending", Label: "\u7b49\u7ea7\u56fe\u6807", Text: "\u539f\u7ad9\u7b49\u7ea7\u4e0e\u65f6\u957f\u56fe\u6807\u8f6c\u6362\u5c1a\u672a\u63a5\u5165"})
		}
	}
	if view.Author == nil {
		view.AuthorPendingReason = "\u4f5c\u8005\u8d44\u6599\u4e0d\u5b58\u5728\u6216\u5c1a\u672a\u53ef\u7528"
	}
	view.Actions = []frontend.BookListLink{nativeForumPending("support", fmt.Sprintf("\u9001\u82b1(%d)", post.Support.Int64)), nativeForumPending("oppose", fmt.Sprintf("\u6254\u86cb(%d)", post.Oppose.Int64)), nativeForumPending("favorite", "\u6536\u85cf"), nativeForumPending("report", "\u4e3e\u62a5"), nativeForumPending("manage", "\u7ba1\u7406")}
	view.PreviousNext = []frontend.BookListLink{nativeForumPending("post-prev", "\u4e0a\u4e00\u5e16"), nativeForumPending("post-next", "\u4e0b\u4e00\u5e16")}
	if neighbors, ok := s.Storage.(NativeForumDetailNeighbors); ok && back.SubType == "" {
		progress.Stage = "actual neighboring posts"
		adjacent, err := neighbors.ReadNeighbors(ctx, repository.NativeForumPostQuery{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID})
		if err != nil {
			return result, err
		}
		view.PreviousNext = nil
		for _, neighbor := range []struct {
			post       *repository.NativeForumDetailPost
			key, label string
		}{{adjacent.Previous, "post-prev", "\u4e0a\u4e00\u5e16"}, {adjacent.Next, "post-next", "\u4e0b\u4e00\u5e16"}} {
			if neighbor.post == nil {
				continue
			}
			target, err := NativeForumDetailURL(neighbor.post.ID, neighbor.post.ClassID, back)
			if err != nil {
				return result, err
			}
			view.PreviousNext = append(view.PreviousNext, frontend.BookListLink{Key: neighbor.key, Label: neighbor.label + ":" + nativeMemberNoticeText(neighbor.post.Title.String), URL: target})
		}
	}
	if post.Down.Int64 > 0 {
		view.BodyLinks = append(view.BodyLinks, nativeForumPending("attachments", "\u9644\u4ef6"))
	}
	if post.Vote.Int64 > 0 {
		view.Metadata = append(view.Metadata, frontend.BookViewField{Key: "vote-pending", Label: "\u6295\u7968", Text: "\u771f\u5b9e\u6295\u7968\u670d\u52a1\u5c1a\u672a\u63a5\u5165"})
	}
	view.ReplyPendingReason = "\u53d1\u8868\u56de\u590d\u670d\u52a1\u5c1a\u672a\u8fc1\u79fb"
	view.ReplyTools = []frontend.BookListLink{nativeForumPending("reply-more", fmt.Sprintf("\u66f4\u591a\u56de\u5e16(%d)", post.Replies.Int64)), nativeForumPending("reply-author", "\u53ea\u770b\u697c\u4e3b\u56de\u590d")}
	view.ReplyState, view.ReplyMessage = frontend.BookViewRepliesPending, "\u6700\u65b0\u56de\u590d\u67e5\u8be2\u6392\u5e8f\u5c1a\u672a\u786e\u8ba4"
	if s.ReplyOrderConfirmed {
		progress.Stage = "latest replies"
		top, err := s.Storage.ReadReplies(ctx, repository.NativeForumReplyQuery{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID, Page: 1, Size: 5, Pinned: true})
		if err != nil {
			return result, err
		}
		replies, err := s.Storage.ReadReplies(ctx, repository.NativeForumReplyQuery{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID, Page: 1, Size: 5, Descending: true})
		if err != nil {
			return result, err
		}
		view.ReplyState, view.ReplyMessage = frontend.BookViewRepliesEmpty, "\u6682\u65e0\u56de\u590d"
		rows := append(append([]repository.NativeForumDetailReply(nil), top.Replies...), replies.Replies...)
		normalIndex := int64(0)
		for _, reply := range rows[:min(len(rows), 5)] {
			storedDate := reply.Date.String
			if !reply.Date.Valid {
				storedDate = ""
			}
			displayDate, err := nativeForumDetailDisplayDate(storedDate)
			if err != nil {
				view.Replies = nil
				view.ReplyState, view.ReplyMessage = frontend.BookViewRepliesPending, "\u56de\u590d\u65e5\u671f\u4e0d\u53ef\u786e\u8ba4\uff0c\u6682\u4e0d\u5c55\u793a\u56de\u590d"
				break
			}
			body, err := s.Content.Produce(ctx, NativeForumDetailContentInput{Content: legacy.TextFromString(reply.Content.String), PostID: post.ID, Page: 1, Size: entry.ContentSize, View: "all"})
			if err != nil {
				view.Replies = nil
				view.ReplyState, view.ReplyMessage = frontend.BookViewRepliesPending, "\u56de\u590d\u5305\u542b\u5c1a\u672a\u8fc1\u79fb\u7684\u5bcc\u5185\u5bb9"
				break
			}
			floor := "\u9876\u697c"
			if reply.Top.Int64 != 1 {
				floor = strconv.FormatInt(post.Replies.Int64-normalIndex, 10)
				normalIndex++
			}
			item := frontend.BookViewReply{ID: strconv.FormatInt(reply.ID, 10), Floor: floor, Date: displayDate, Author: frontend.BookViewAuthor{ID: strconv.FormatInt(reply.AuthorID.Int64, 10), Nickname: reply.Nickname.String}, Content: &body.Body, Actions: []frontend.BookListLink{nativeForumPending("reply", "\u56de\u590d"), nativeForumPending("only-author", "\u53ea\u770bTA")}}
			if reply.Reward.Valid && reply.Reward.Int64 != 0 {
				item.Reward = strconv.FormatInt(reply.Reward.Int64, 10)
			}
			if reply.Down.Valid && reply.Down.Int64 > 0 {
				link := nativeForumPending("reply-attachments", fmt.Sprintf("\u67e5\u770b%d\u4e2a\u9644\u4ef6", reply.Down.Int64))
				item.Attachments = &link
			}
			view.Replies = append(view.Replies, item)
			view.ReplyState, view.ReplyMessage = frontend.BookViewRepliesRecords, ""
		}
		view.ReplySummary = fmt.Sprintf("\u5171 %d \u6761\u56de\u590d", replies.Total+top.Total)
	}
	if s.ReplyBinder != nil {
		if err := s.ReplyBinder.BindForumDetailReplies(ctx, r, values, session, page, post, &view); err != nil {
			return result, err
		}
	}
	progress.Stage = "response preflight"
	if err := frontend.ValidateBookViewView(view); err != nil {
		return result, err
	}
	progress.Stage = "view counter"
	count, err := s.Storage.RecordView(ctx, repository.NativeForumViewAuthorization{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID, AdmissionConfirmed: true, ResponsePreflightConfirmed: true, Increment: entry.ContentPage == 1, DeltaText: entry.AddClick.String()}, *snapshot)
	progress.View = &count
	progress.RetryForbidden = progress.RetryForbidden || count.RetryForbidden || count.Receipt.Attempted
	if err != nil || !count.Receipt.Confirmed {
		return result, errors.Join(repository.ErrNativeForumDetail, err)
	}
	view.Views = strconv.FormatInt(count.Post.Post.Views.Int64, 10)
	if err := frontend.ValidateBookViewView(view); err != nil {
		return result, err
	}
	progress.Stage = "Visit"
	frame, err := s.Public.Pages.VisitFrame(ctx, r, values, session, page, legacy.TextFromString("\u6d4f\u89c8\u5e16\u5b50:"+view.Title), legacy.TextFromString(view.Title))
	if err != nil {
		return result, err
	}
	visit, err := s.Public.Visits.ExecuteVisit(ctx, frame)
	progress.Visit = &visit
	progress.RetryForbidden = progress.RetryForbidden || visit.RetryForbidden
	if err != nil || !nativeMemberVisitReturned(visit, false) {
		return result, errors.Join(ErrNativeMemberVisitUnconfirmed, err)
	}
	return frontend.BookViewResult{Status: http.StatusOK, View: view, SetCookies: cookies}, nil
}

// Retain only confirmed local search/list context; private SID is separate.
func nativeForumBindPostTarget(post repository.NativeForumPublicPost, back NativeForumReturnContext, view *frontend.BookListPost) error {
	target, err := NativeForumDetailURL(post.ID, post.ClassID, back)
	if err != nil {
		return err
	}
	view.Title.URL, view.Title.PendingReason = target, ""
	return nil
}
