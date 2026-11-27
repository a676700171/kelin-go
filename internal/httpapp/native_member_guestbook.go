package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeMemberGuestbookPath = "/bbs/userguessbook.html"

type NativeMemberGuestbookStore interface {
	TodayCount(context.Context, int64, int64) (int64, error)
	IPSeconds(context.Context, int64, int64, legacy.Text) (int64, error)
	Lock(context.Context, int64, int64, legacy.Text) (int64, error)
	Insert(context.Context, auth.NativeMemberGuestbook) (repository.NativeMemberUserInfoReceipt, error)
	Notify(context.Context, int64, legacy.Text, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
	Count(context.Context, int64, legacy.Text) (int64, error)
	List(context.Context, int64, legacy.Text, int64, int64, int64, int32) ([]auth.NativeMemberGuestbook, error)
	AdvanceAction5(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	CompletedActionCount(context.Context, int64, int64) (int64, error)
	RewardActions(context.Context, int64, int64, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	SaveActionBankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
}

// Only this safe projection is supplied to the separately owned renderer.
// Stored models, raw exceptions and mutation receipts are never HTML input.
type NativeMemberGuestbookView struct {
	Page                                                                frontend.PageContext
	CustomLayout                                                        *frontend.NativePageLayout
	Outcome, Info, PublicError, PendingReason                           string
	Version, LPage, Order, TargetUserIDText, Face                       string
	IPTimeText, ZoneLimitText                                           string
	ModerationNotice, SourceNoncePending                                bool
	SourceNonce, ContentInputName, ContentPostFieldName, PagerInputName string
	OrderActions                                                        []frontend.BookListLink
	FacePicker                                                          frontend.BookListLink
	Total, PageSize, CurrentPage, Index                                 int64
	ListAttempted, ListReached, SourceListNil                           bool
	Items                                                               []frontend.BookViewContent
	Entries                                                             []NativeMemberGuestbookEntry
	PendingSlots                                                        []NativeMemberUserInfoPendingSlot
	Pager                                                               *auth.NativeMemberGuestbookPager
	Form                                                                *frontend.MemberUserInfoGuestbookForm
	Reward                                                              *frontend.MemberUserInfoRewardReceipt
	RewardBackURL                                                       string
	Parent, MyFile                                                      frontend.BookListLink
	TextTail                                                            *frontend.MemberProfileViewTextTail
}
type NativeMemberGuestbookEntry struct {
	Number        int64
	Alternate     bool
	Content       *frontend.BookViewContent
	PendingReason string
	Reply         frontend.BookListLink
	Delete        *frontend.BookListLink
}
type NativeMemberGuestbookDiagnostic struct {
	Stage string
	Cause error
}
type NativeMemberGuestbookResult struct {
	View                                  NativeMemberGuestbookView
	Status                                int
	RedirectURL, SourceLoginBackURL       string
	SetCookies                            []string
	Receipts                              []repository.NativeMemberUserInfoReceipt
	Visit                                 *NativeMemberVisitResult
	CommonEffects                         *NativeMemberCommonResult
	Diagnostics                           []NativeMemberGuestbookDiagnostic
	SessionContentWritten, RetryForbidden bool
}
type NativeMemberGuestbookOperationError struct {
	Stage    string
	Progress NativeMemberGuestbookResult
	Cause    error
}

func (e *NativeMemberGuestbookOperationError) Error() string {
	return "native guestbook failed at " + e.Stage
}
func (e *NativeMemberGuestbookOperationError) Unwrap() error { return e.Cause }

type NativeMemberGuestbookService struct {
	Base              NativeMemberProfileViewService
	Store             NativeMemberGuestbookStore
	Visits            *NativeMemberVisitExecutor
	Routes            map[string]bool
	ZoneLimit, IPTime legacy.Text
}

var _ NativeMemberGuestbookStore = repository.NativeMemberGuestbookRepository{}

func NewNativeMemberGuestbookService(base NativeMemberProfileViewService, store NativeMemberGuestbookStore, visits *NativeMemberVisitExecutor, routes map[string]bool) (NativeMemberGuestbookService, error) {
	out := NativeMemberGuestbookService{Base: base, Store: store, Visits: visits, Routes: routes}
	if nativeMemberLoginMissing(store) || visits == nil || base.Sessions == nil || base.Now == nil || base.Pages.Settings == nil || base.Pages.Matching.IndexOf == nil {
		return out, auth.ErrNativeMemberGuestbook
	}
	var err error
	out.IPTime, err = base.Pages.setting("KL_CheckIPTime")
	if err != nil {
		return out, err
	}
	out.ZoneLimit, err = base.Pages.setting("KL_CheckZoneReCount")
	return out, err
}

func nativeMemberGuestbookForm(page frontend.PageContext, target string) *frontend.MemberUserInfoGuestbookForm {
	return &frontend.MemberUserInfoGuestbookForm{ActionURL: NativeMemberGuestbookPath, HiddenFields: []frontend.NativeHiddenField{{Name: "action", Value: "add"}, {Name: "touserid", Value: target}, {Name: "siteid", Value: page.SiteID}, {Name: "classid", Value: page.ClassID}, {Name: "sid", Value: page.SID}}}
}
func nativeMemberGuestbookPageForm(page frontend.PageContext, target, face string) *frontend.MemberUserInfoGuestbookForm {
	form := nativeMemberGuestbookForm(page, target)
	fields := form.HiddenFields
	form.HiddenFields = append(append(append([]frontend.NativeHiddenField{}, fields[:3]...), frontend.NativeHiddenField{Name: "face", Value: face}), fields[3:]...)
	return form
}
func nativeMemberGuestbookPrincipal(page nativeMemberResolvedPage) (legacy.Text, int64) {
	if page.envelope.Identity.Member == nil {
		return legacy.TextFromString("0"), 0
	}
	identity := page.envelope.Identity.Member
	return slices.Clone(identity.PasswordIdentity().UserIDText), identity.Record().UserID
}
func nativeMemberGuestbookRetry(out *NativeMemberGuestbookResult) {
	out.RetryForbidden = out.RetryForbidden || out.SessionContentWritten
	for _, receipt := range out.Receipts {
		out.RetryForbidden = out.RetryForbidden || receipt.Attempted
	}
	if out.CommonEffects != nil {
		out.RetryForbidden = out.RetryForbidden || out.CommonEffects.RetryForbidden
		for _, receipt := range out.CommonEffects.Receipts {
			out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		}
	}
	if out.Visit != nil {
		out.RetryForbidden = out.RetryForbidden || out.Visit.RetryForbidden
		for _, receipt := range out.Visit.Receipts {
			out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		}
	}
}
func nativeMemberGuestbookAppend(out *NativeMemberGuestbookResult, receipt repository.NativeMemberUserInfoReceipt, err error) error {
	out.Receipts = append(out.Receipts, receipt)
	if err != nil {
		return err
	}
	if !nativeUserInfoReceiptReturned(receipt) {
		return repository.ErrNativeMemberUserInfo
	}
	return nil
}

func (s NativeMemberGuestbookService) login(f nativeProfileViewFrame, viewer, back legacy.Text, out *NativeMemberGuestbookResult) (bool, error) {
	if !slices.Equal(viewer, legacy.TextFromString("0")) {
		return false, nil
	}
	if back == nil {
		return false, auth.ErrNativeMemberGuestbook
	}
	out.SourceLoginBackURL = back.String()
	if !s.Routes[frontend.GeneralLoginPath] {
		out.View.Outcome = "PENDING"
		out.View.PendingReason = "original IsLogin reached an unbound native general-login registrar"
		out.Status = http.StatusServiceUnavailable
		return true, nil
	}
	raw := frontend.GeneralLoginPath + "?siteid=" + legacy.URLEncode(legacy.TextFromString(f.page.context.SiteID)) + "&classid=" + legacy.URLEncode(legacy.TextFromString(f.page.context.ClassID)) + "&backurl=" + legacy.URLEncode(back.Replace("&amp;", "&"))
	redirect, err := frontend.NativePageURL(raw)
	if err != nil {
		return false, err
	}
	out.RedirectURL = redirect
	out.View.Outcome = "REDIRECT"
	out.Status = http.StatusFound
	return true, nil
}

func (s NativeMemberGuestbookService) write(ctx context.Context, f nativeProfileViewFrame, viewer, target, content, face legacy.Text, user int64, out *NativeMemberGuestbookResult) (stage string, err error) {
	stage = "original raw Session content"
	if !f.session.SetText("content", slices.Clone(content)) {
		return stage, auth.ErrNativeMemberGuestbook
	}
	out.SessionContentWritten = true
	level := ""
	if f.page.user != nil {
		level = f.page.user.ManagerLevel
	}
	stage = "original sid/face/from-user markup"
	text, err := auth.NativeMemberGuestbookContent(content, face, legacy.TextFromString(f.page.context.SiteID), viewer, f.page.nickname, auth.NativeMemberGuestbookManager(viewer, level), s.Base.Pages.Matching.IndexOf, s.Base.Now())
	if err != nil {
		return stage, err
	}
	stage = "original guestbook model site parse"
	siteID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(f.page.context.SiteID))
	if err != nil {
		return stage, err
	}
	stage = "original guestbook model target parse"
	targetID, err := legacy.ParseCLRInt64ZhCN(target)
	if err != nil {
		return stage, err
	}
	stage = "original guestbook model viewer parse"
	viewerID, err := legacy.ParseCLRInt64ZhCN(viewer)
	if err != nil || viewerID != user {
		return stage, errors.Join(auth.ErrNativeMemberGuestbook, err)
	}
	model := auth.NativeMemberGuestbook{SiteID: siteID, UserID: targetID, FromUserID: viewerID, FromNickname: slices.Clone(f.page.nickname), Content: text, AddTime: s.Base.Now(), IsCheck: f.page.envelope.Site.IsCheck}
	stage = "original typed guestbook Add"
	receipt, err := s.Store.Insert(ctx, model)
	if err = nativeMemberGuestbookAppend(out, receipt, err); err != nil {
		return stage, err
	}
	if !slices.Equal(viewer, target) {
		stage = "original literal-nonself system notification"
		receipt, err = s.Store.Notify(ctx, siteID, legacy.TextFromString(f.page.context.SiteID), target, slices.Clone(f.page.nickname))
		if err = nativeMemberGuestbookAppend(out, receipt, err); err != nil {
			return stage, err
		}
	}
	out.View.Info = "OK"
	out.View.ModerationNotice = f.page.envelope.Site.IsCheck == 1
	return stage, nil
}

func (s NativeMemberGuestbookService) add(ctx context.Context, r *http.Request, f nativeProfileViewFrame, viewer, target legacy.Text, user int64, out *NativeMemberGuestbookResult) (terminated bool, stage string, err error) {
	stage = "original first IsLogin/GetUrlQueryString"
	back, err := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(r.URL.Path), f.values, legacy.TextFromString(f.page.context.SiteID), s.Base.Pages.Matching.IndexOf)
	if err != nil {
		return false, stage, err
	}
	stopped, err := s.login(f, viewer, back, out)
	if stopped || err != nil {
		return stopped, stage, err
	}
	stage = "original add content"
	content, err := legacy.NativeMemberRequestValue(f.values, "content", f.page.filter)
	if err != nil {
		return false, stage, err
	}
	rawBack := f.values.Form.Get("backurl")
	stage = "original add face"
	face, err := legacy.NativeMemberRequestValue(f.values, "face", f.page.filter)
	if err != nil {
		return false, stage, err
	}
	stage = "original second IsLogin/raw Form backurl"
	stopped, err = s.login(f, viewer, rawBack, out)
	if stopped || err != nil {
		return stopped, stage, err
	}
	limit := slices.Clone(s.ZoneLimit)
	if !auth.NativeMemberProfileSourceNumeric(limit) {
		limit = legacy.TextFromString("20")
	}
	out.View.ZoneLimitText = limit.String()
	stage = "original today-count site parse"
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(f.page.context.SiteID))
	if err != nil {
		return false, stage, err
	}
	stage = "original today-count viewer parse"
	parsedUser, err := legacy.ParseCLRInt64ZhCN(viewer)
	if err != nil || parsedUser != user {
		return false, stage, errors.Join(auth.ErrNativeMemberGuestbook, err)
	}
	stage = "original today sender count before guards"
	count, err := s.Store.TodayCount(ctx, site, user)
	if err != nil {
		return false, stage, err
	}
	if len(content.Trim()) < 2 {
		out.View.Info = "NULL"
	} else {
		stage = "original MAX limit parse"
		maximum, e := legacy.ParseCLRInt64ZhCN(limit)
		if e != nil {
			return false, stage, e
		}
		if count > maximum {
			out.View.Info = "MAX"
		} else if previous, ok := f.session.GetText("content"); ok && slices.Equal(content, previous) {
			out.View.Info = "REPEAT"
		} else {
			stage = "original IP time parse"
			wait, e := legacy.ParseCLRInt64ZhCN(s.IPTime)
			if e != nil {
				return false, stage, e
			}
			waiting := false
			if wait != 0 {
				stage = "original unordered IP-seconds read"
				seconds, e := s.Store.IPSeconds(ctx, site, user, legacy.TextFromString(f.page.ip))
				if e != nil {
					return false, stage, e
				}
				waiting = wait > seconds
			}
			if waiting {
				out.View.Info = "WAITING"
			} else {
				stage = "original user-lock read"
				lock, e := s.Store.Lock(ctx, site, user, legacy.TextFromString(f.page.context.ClassID))
				if e != nil {
					return false, stage, e
				}
				if lock > -1 {
					out.View.Info = "LOCK"
				} else {
					writeStage, e := s.write(ctx, f, viewer, target, content, face, user, out)
					if e != nil {
						out.Diagnostics = append(out.Diagnostics, NativeMemberGuestbookDiagnostic{Stage: writeStage, Cause: e})
						out.View.PublicError = "native guestbook write failed"
					}
				}
			}
		}
	}
	// Latest add() ALWAYS reaches this suffix, including all INFO guards and
	// caught write/notification errors. No success-only token reset exists.
	stage = "original unconditional VisiteCount"
	action := legacy.TextFromString("\u5728<a href=\"/bbs/userinfo.aspx?siteid=" + f.page.context.SiteID + "&amp;classid=" + f.page.context.ClassID + "&amp;touserid=" + target.String() + "\">\u4e2a\u4eba\u7a7a\u95f4</a>\u7559\u8a00\u4e86\u3002")
	frame, err := s.Base.Pages.VisitFrame(ctx, r, f.values, f.session, f.page, action, nil)
	if err != nil {
		return false, stage, err
	}
	visit, err := s.Visits.ExecuteVisit(ctx, frame)
	out.Visit = &visit
	if err != nil {
		return false, stage, err
	}
	if !visit.Returned {
		return false, stage, ErrNativeMemberVisitUnconfirmed
	}
	stage = "original cached Action_user_doit(5)"
	plan, err := auth.PlanNativeMemberUserInfoAction(f.page.envelope.Site, f.page.user, viewer, s.Base.Now())
	if err != nil {
		return false, stage, err
	}
	if !plan.NeedsProgress {
		return false, stage, nil
	}
	stage = "original action5 progress"
	receipt, err := s.Store.AdvanceAction5(ctx, site, user)
	if err = nativeMemberGuestbookAppend(out, receipt, err); err != nil {
		return false, stage, err
	}
	if !plan.NeedsCompletedCount {
		return false, stage, nil
	}
	stage = "original completed action count"
	completed, err := s.Store.CompletedActionCount(ctx, site, user)
	if err != nil {
		return false, stage, err
	}
	if !plan.MatchesCompleted(completed) {
		return false, stage, nil
	}
	stage = "original reward scalar parse"
	money, err := legacy.ParseCLRInt64ZhCN(plan.Money)
	if err != nil {
		return false, stage, err
	}
	experience, err := legacy.ParseCLRInt64ZhCN(plan.Experience)
	if err != nil {
		return false, stage, err
	}
	stage = "original action5 reward"
	receipt, err = s.Store.RewardActions(ctx, site, user, money, experience)
	if err = nativeMemberGuestbookAppend(out, receipt, err); err != nil {
		return false, stage, err
	}
	date, err := legacy.CLRBusinessDateTime(s.Base.Now().In(legacy.Shanghai()), 2)
	if err != nil {
		return false, stage, err
	}
	dateText, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if err != nil {
		return false, stage, err
	}
	stage = "original action5 bank log"
	receipt, err = s.Store.SaveActionBankLog(ctx, site, user, plan.Money, slices.Clone(f.page.nickname), legacy.TextFromString("\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]"), legacy.TextFromString(f.page.ip))
	if err = nativeMemberGuestbookAppend(out, receipt, err); err != nil {
		return false, stage, err
	}
	out.View.Outcome = "REWARD_NOTICE"
	out.View.RewardBackURL = ""
	out.View.Reward = &frontend.MemberUserInfoRewardReceipt{ViewerUserID: strconv.FormatInt(user, 10), TaskCount: strconv.FormatInt(completed, 10), MoneyName: f.page.envelope.Site.SiteMoneyName, Money: plan.Money.String(), Experience: plan.Experience.String(), Completed: true, ReadBackVerified: true}
	return true, stage, nil
}

func (s NativeMemberGuestbookService) show(ctx context.Context, f nativeProfileViewFrame, target legacy.Text, out *NativeMemberGuestbookResult) (stage string, err error) {
	view := &out.View
	stage = "original showclass page-size Convert.ToInt32"
	view.PageSize = f.page.envelope.Site.MaxPerPageDefault
	if view.PageSize < -2147483648 || view.PageSize > 2147483647 {
		return stage, legacy.ErrCLROverflow
	}
	stage = "original showclass getTotal"
	total, err := legacy.NativeMemberRequestValue(f.values, "getTotal", f.page.filter)
	if err != nil {
		return stage, err
	}
	if len(total) > 0 && total.String() != "0" {
		view.Total, err = legacy.ParseCLRInt64ZhCN(total)
		if err != nil {
			return stage, err
		}
		if view.Total < -2147483648 || view.Total > 2147483647 {
			return stage, legacy.ErrCLROverflow
		}
	} else {
		stage = "original showclass Count"
		view.Total, err = s.Store.Count(ctx, f.page.envelope.Site.SiteID, target)
		if err != nil {
			return stage, err
		}
	}
	stage = "original showclass page parse"
	page, err := legacy.NativeMemberRequestValue(f.values, "page", f.page.filter)
	if err != nil {
		return stage, err
	}
	if len(page) > 0 {
		view.CurrentPage, err = legacy.ParseCLRInt64ZhCN(page)
		if err != nil {
			return stage, err
		}
	}
	stage = "original CheckCurrpage"
	view.CurrentPage, err = auth.WAPCheckCurrentPage(view.Total, view.PageSize, view.CurrentPage)
	if err != nil {
		return stage, err
	}
	view.Index = view.PageSize * (view.CurrentPage - 1)
	sourceLink := legacy.TextFromString("/bbs/userGuessBook.aspx?action=class&amp;siteid=" + f.page.context.SiteID + "&amp;classid=" + f.page.context.ClassID + "&amp;touserid=" + target.String() + "&amp;ot=" + view.Order + "&amp;getTotal=" + strconv.FormatInt(view.Total, 10))
	stage = "original latest seven-argument pager"
	pageType, err := s.Base.Pages.setting("KL_Default_PageType")
	if err != nil {
		return stage, err
	}
	pager, err := auth.NativeMemberGuestbookPageLinks(f.page.display.Ver, f.page.display.Lang, view.Total, view.PageSize, view.CurrentPage, sourceLink, pageType, s.Base.Pages.Matching.IndexOf)
	view.Pager = &pager
	if err != nil {
		return stage, err
	}
	stage = "original showclass List"
	direction := int32(1)
	if view.Order == "1" {
		direction = 0
	}
	view.ListAttempted = true
	rows, err := s.Store.List(ctx, f.page.envelope.Site.SiteID, target, view.PageSize, view.CurrentPage, view.Total, direction)
	if err != nil {
		return stage, err
	}
	view.ListReached = true
	view.SourceListNil = rows == nil
	// Frontend script admission never prevents the already reached source
	// List. Rich/ToWML unsupported input is a presentation pending slot only.
	presenter := NativeMemberUserInfoPresenter{Routes: s.Routes, Matching: s.Base.Pages.Matching}
	input := NativeMemberUserInfoPresentationInput{Page: f.page.context}
	if rows != nil {
		view.Items = []frontend.BookViewContent{}
	}
	for _, row := range rows {
		source := row.Content.String()
		if e := nativeForumDetailContentGuard(legacy.TextFromString(source)); e != nil {
			view.PendingSlots = append(view.PendingSlots, NativeMemberUserInfoPendingSlot{"guestbook-content", "dynamic/protected ToWML content is not admitted"})
			view.Items = nil
			break
		}
		html, e := nativeForumContentUBB(source)
		if e != nil {
			view.PendingSlots = append(view.PendingSlots, NativeMemberUserInfoPendingSlot{"guestbook-content", "native UBB transform is not admitted"})
			view.Items = nil
			break
		}
		html = strings.ReplaceAll(strings.ReplaceAll(html, "\r\n", "\n"), "\n", "<br/>")
		item, slots, e := presenter.rich(ctx, input, "guestbook-content", html)
		if e != nil {
			view.PendingSlots = append(view.PendingSlots, NativeMemberUserInfoPendingSlot{"guestbook-content", "native rich-content validator did not admit source markup"})
			view.Items = nil
			break
		}
		view.Items = append(view.Items, item)
		view.PendingSlots = append(view.PendingSlots, slots...)
	}
	view.Outcome = "READY_SOURCE"
	if len(view.PendingSlots) > 0 {
		view.Outcome = "PENDING"
		view.PendingReason = "guestbook source list reached but rich-content presentation is pending"
	}
	viewer, _ := nativeMemberGuestbookPrincipal(f.page)
	manager := false
	if f.page.user != nil {
		manager = auth.NativeMemberGuestbookManager(viewer, f.page.user.ManagerLevel)
	}
	if rows != nil {
		view.Entries = []NativeMemberGuestbookEntry{}
	}
	for i, row := range rows {
		offset := view.PageSize*(view.CurrentPage-1) + int64(i)
		number := view.Total - offset
		if view.Order == "1" {
			number = offset + 1
		}
		args := map[string]string{"action": "go", "touserid": target.String(), "page": strconv.FormatInt(view.CurrentPage, 10), "reid": strconv.FormatInt(row.ID, 10), "ot": view.Order}
		entry := NativeMemberGuestbookEntry{Number: number, Alternate: i%2 != 0, Reply: presenter.link(f.page.context, "guestbook-reply", "/bbs/userguessbook_re.html", args)}
		if slices.Equal(viewer, legacy.TextFromString(strconv.FormatInt(row.UserID, 10))) || manager {
			link := presenter.link(f.page.context, "guestbook-delete", "/bbs/userguessbook_del.html", args)
			entry.Delete = &link
		}
		if len(view.Items) == len(rows) {
			content := view.Items[i]
			entry.Content = &content
		} else {
			entry.PendingReason = "guestbook source content presentation is pending"
		}
		view.Entries = append(view.Entries, entry)
	}
	return stage, nil
}

func (s NativeMemberGuestbookService) LoadNativeMemberGuestbook(ctx context.Context, r *http.Request) (out NativeMemberGuestbookResult, err error) {
	stage := "request"
	release := func() {}
	defer func() {
		defer release()
		nativeMemberGuestbookRetry(&out)
		if err != nil {
			err = &NativeMemberGuestbookOperationError{Stage: stage, Progress: out, Cause: err}
			out = NativeMemberGuestbookResult{}
		}
	}()
	if nativeMemberLoginMissing(s.Store) || s.Visits == nil || s.ZoneLimit == nil || s.IPTime == nil {
		return out, auth.ErrNativeMemberGuestbook
	}
	f, unlock, err := s.Base.openRaw(ctx, r, NativeMemberGuestbookPath)
	release = unlock
	if err != nil {
		return out, err
	}
	out = NativeMemberGuestbookResult{Status: http.StatusOK, SetCookies: slices.Clone(f.cookies), CommonEffects: &f.page.effects, View: NativeMemberGuestbookView{Page: f.page.context, CustomLayout: f.page.layout, Version: f.page.display.Ver.String(), Outcome: "PENDING", PageSize: 10, CurrentPage: 1, SourceListNil: true, IPTimeText: s.IPTime.String(), ZoneLimitText: s.ZoneLimit.String()}}
	if f.page.access != NativeMemberLoginAllowed {
		out.View.Outcome = "DENIED"
		out.Status = http.StatusForbidden
		return out, nil
	}
	stage = "original Form-only action"
	action := f.values.Form.Get("action")
	for _, entry := range []struct {
		name string
		dest *string
	}{{"lpage", &out.View.LPage}, {"ot", &out.View.Order}, {"touserid", &out.View.TargetUserIDText}, {"face", &out.View.Face}} {
		stage = "original Page_Load " + entry.name
		value, e := legacy.NativeMemberRequestValue(f.values, entry.name, f.page.filter)
		if e != nil {
			return out, e
		}
		*entry.dest = value.String()
	}
	if len(legacy.TextFromString(out.View.Face).Trim()) == 0 {
		out.View.Face = "face"
	}
	target := legacy.TextFromString(out.View.TargetUserIDText)
	if s.Routes[NativeMemberGuestbookPath] {
		out.View.Form = nativeMemberGuestbookPageForm(f.page.context, target.String(), out.View.Face)
	}
	presenter := NativeMemberUserInfoPresenter{Routes: s.Routes}
	out.View.Parent = presenter.link(f.page.context, "parent", frontend.MemberUserInfoPath, map[string]string{"touserid": target.String()})
	out.View.MyFile = presenter.link(f.page.context, "myfile", frontend.MyFilePath, nil)
	stage = "native guestbook resolved source nonce"
	if err = nativeMemberGuestbookConsumeNonce(&out.View, f.page.sourceNonce); err != nil {
		return out, err
	}
	if f.page.display.Ver.String() == "1" {
		out.View.TextTail = nativeProfileSourceTextTail()
	}
	if action.String() == "add" {
		viewer, user := nativeMemberGuestbookPrincipal(f.page)
		terminated, at, e := s.add(ctx, r, f, viewer, target, user, &out)
		stage = at
		if e != nil {
			return out, e
		}
		if terminated {
			return out, nil
		}
	}
	stage, err = s.show(ctx, f, target, &out)
	if err != nil {
		out.Diagnostics = append(out.Diagnostics, NativeMemberGuestbookDiagnostic{Stage: stage, Cause: err})
		out.View.PublicError = "native guestbook list failed"
		out.View.Outcome = "SOURCE_ERROR"
		out.View.Items = nil
		err = nil
	}
	for _, diagnostic := range out.Diagnostics {
		if errors.Is(diagnostic.Cause, repository.ErrNativeMemberGuestbookPending) || errors.Is(diagnostic.Cause, repository.ErrNativeMemberUANumericPending) {
			out.View.Outcome = "PENDING"
			out.View.PendingReason = "original guestbook storage domain is not admitted"
			break
		}
	}
	s.nativeMemberGuestbookNonceControls(f, &out.View)
	return out, nil
}
