package httpapp

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeForumReplyService) LoadBookRepliesPage(ctx context.Context, r *http.Request) (result frontend.BookRepliesResult, err error) {
	if r == nil || r.Method != http.MethodGet {
		return result, auth.ErrNativeForumReply
	}
	p, cleanup, err := s.prepare(ctx, r, frontend.BookRepliesPath)
	defer cleanup()
	defer func() {
		if err != nil {
			result = frontend.BookRepliesResult{}
			err = nativeReplyFail(p, err)
		}
	}()
	if err != nil {
		return result, err
	}
	if p.page.access == NativeMemberLoginDenied {
		return nativeReplyCommonDenied(p)
	}
	if err = s.identify(ctx, r, &p); err != nil {
		return result, err
	}
	p.flash, err = nativeReplyFlashLoad(p)
	if err != nil {
		return result, err
	}
	if p.flash != nil && p.flash.Code != "OK" {
		if p.floor != 0 || p.replyID != 0 || p.toUser != 0 {
			return result, auth.ErrNativeForumReply
		}
		p.floor, p.replyID, p.toUser = p.flash.Floor, p.flash.ReplyID, p.flash.ToUserID
		p.replyText, p.replyIDText, p.toUserText = strconv.FormatInt(p.floor, 10), strconv.FormatInt(p.replyID, 10), strconv.FormatInt(p.toUser, 10)
		if err := s.verifyDirectedTarget(ctx, &p); err != nil {
			return result, err
		}
	}
	message := ""
	if p.flash != nil {
		message = p.flash.Message
	}
	if p.flash != nil && p.flash.Code == "PASSWORD" {
		input, e := nativeReplyPasswordLoad(p)
		if e != nil || input == nil {
			return result, auth.ErrNativeForumReply
		}
		if input.Floor != p.floor || input.ReplyID != p.replyID || input.ToUserID != p.toUser {
			return result, auth.ErrNativeForumReply
		}
		result, err = nativeReplyPasswordResult(p, input.State, input.Message)
		if err != nil {
			return result, err
		}
		if err := nativeReplyFlashConsume(p); err != nil {
			return result, err
		}
		return result, nil
	}
	if p.flash != nil && p.flash.TaskCompleted {
		result, err = nativeReplySuccess(p, NativeForumReplyWriteResult{Code: p.flash.Code, Message: p.flash.Message, ContinueURL: p.flash.ContinueURL, RefreshSeconds: p.flash.RefreshSeconds, TaskCompleted: true})
		if err != nil {
			return result, err
		}
		if err := nativeReplyFlashConsume(p); err != nil {
			return result, err
		}
		return result, nil
	}
	if p.flash != nil && p.flash.Code == "OK" {
		return result, fmt.Errorf("%w: ordinary submitted success requires native POST, not a quick GET flash", auth.ErrNativeForumReply)
	}
	result, err = s.render(ctx, r, &p, message, false)
	if err != nil {
		return result, err
	}
	if p.flash != nil {
		result, err = nativeReplyApplyInfo(p, NativeForumReplyWriteResult{Code: p.flash.Code, Message: p.flash.Message, ContinueURL: p.flash.ContinueURL, RefreshSeconds: p.flash.RefreshSeconds}, result)
		if err != nil {
			return result, err
		}
		if err := nativeReplyFlashConsume(p); err != nil {
			return result, err
		}
	}
	return result, nil
}

func nativeReplyCommonDenied(p nativeReplyPage) (frontend.BookRepliesResult, error) {
	site, err := strconv.ParseInt(p.page.context.SiteID, 10, 64)
	if err != nil || site <= 0 {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	back, err := (NativeForumReturnContext{SiteID: site, ClassID: 0, Page: 1, Action: "class"}).URL()
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	view := frontend.BookRepliesView{PageContext: p.page.context, Outcome: frontend.BookViewDenied, Message: p.page.message, OriginalQueryURL: back, ReturnLinks: []frontend.BookListLink{{Key: "list", Label: "\u8fd4\u56de\u5217\u8868", URL: back}}}
	if err := frontend.ValidateBookRepliesView(view); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return frontend.BookRepliesResult{Status: http.StatusForbidden, View: view, SetCookies: p.cookies}, nil
}

func nativeReplyTerminal(p nativeReplyPage, message string) (frontend.BookRepliesResult, error) {
	view := frontend.BookRepliesView{PageContext: p.page.context, Outcome: frontend.BookViewDenied, Message: message, PostID: strconv.FormatInt(p.query.PostID, 10), OriginalQueryURL: p.backURL, ReturnLinks: []frontend.BookListLink{{Key: "topic", Label: "\u8fd4\u56de\u5e16\u5b50", URL: p.detailURL}, {Key: "list", Label: "\u8fd4\u56de\u5217\u8868", URL: p.backURL}}}
	if err := frontend.ValidateBookRepliesView(view); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return frontend.BookRepliesResult{Status: http.StatusForbidden, View: view, SetCookies: p.cookies}, nil
}

func (s NativeForumReplyService) formAllowed(p nativeReplyPage) (bool, error) {
	if p.page.access == NativeMemberLoginDenied || p.page.class == nil || p.post.ID <= 0 || p.policy.Closed || p.post.Check.Int64 == 1 || p.post.Lock.Int64 == 1 || p.post.Lock.Int64 == 2 {
		return false, nil
	}
	if p.page.user != nil {
		return true, nil
	}
	anonymous, err := s.Public.Pages.setting("KL_BBSRE_Anonymous_Open")
	if err != nil {
		return false, err
	}
	return p.policy.Anonymous && anonymous.String() == "1", nil
}

func (s NativeForumReplyService) form(ctx context.Context, p nativeReplyPage, redisplay bool) (*frontend.BookRepliesForm, error) {
	allowed, err := s.formAllowed(p)
	if err != nil || !allowed {
		return nil, err
	}
	anonymous := p.page.user == nil
	if anonymous && p.page.context.SID != "" || !anonymous && p.page.context.SID == "" {
		return nil, auth.ErrNativeForumReply
	}
	token, err := nativeReplyToken(p, true)
	if err != nil {
		return nil, err
	}
	back, err := ParseNativeForumReturnContext(p.backURL, p.query.SiteID)
	if err != nil {
		return nil, err
	}
	form := &frontend.BookRepliesForm{ActionURL: frontend.BookRepliesPath, Title: "\u53d1\u8868\u56de\u590d", SubmitLabel: "\u5feb\u901f\u56de\u590d", ContentLabel: "\u56de\u590d\u5185\u5bb9", FaceLabel: "\u8868\u60c5", SendMessageLabel: "\u901a\u77e5\u697c\u4e3b",
		Anonymous: anonymous, ShowAjax: p.policy.ShowAjaxText != "0", Hidden: map[string]string{"action": "add", "id": strconv.FormatInt(p.query.PostID, 10), "siteid": p.page.context.SiteID, "classid": p.page.context.ClassID, "lpage": strconv.FormatInt(back.Page, 10), "sid": p.page.context.SID, "csrf": token, "reply": p.replyText, "replyid": p.replyIDText, "touserid": p.toUserText}}
	if p.policy.NeedSecret {
		form.SecretLabel = "\u672c\u7248\u6697\u53f7*"
	}
	if p.floor != 0 {
		form.ReplyLabel = "\u56de\u590d" + p.replyText + "\u697c"
		form.SendMessage2Label = "\u901a\u77e5" + p.replyText + "\u697c\u7684\u7528\u6237"
		form.SendMessage2 = true
	}
	form.FaceOptions, err = nativeReplyFaceOptions(p.page.class.BBSFace)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, option := range form.FaceOptions {
		seen[option.Value] = true
	}
	if redisplay {
		content, e := p.read("content")
		if e != nil {
			return nil, e
		}
		form.Content = content.String()
		face, e := p.read("face")
		if e != nil {
			return nil, e
		}
		if seen[face.String()] {
			form.Face = face.String()
		}
		message, e := p.read("sendmsg")
		if e != nil {
			return nil, e
		}
		form.SendMessage = message.String() == "1"
		message, e = p.read("sendmsg2")
		if e != nil {
			return nil, e
		}
		form.SendMessage2 = p.floor != 0 && message.String() == "1"
	} else if p.flash != nil && p.flash.Code != "OK" {
		form.Content = p.flash.Content
		if seen[p.flash.Face] {
			form.Face = p.flash.Face
		}
		form.SendMessage = p.flash.SendMessage
		form.SendMessage2 = p.floor != 0 && p.flash.SendMessage2
	} else {
		configuration := p.page.class.BBSType
		if !strings.Contains(configuration, "_") {
			configuration = "_"
		}
		hints := strings.Split(strings.Split(configuration, "_")[1], "|")
		if s.Random == nil {
			return nil, auth.ErrNativeForumReply
		}
		random, e := s.Random()
		if e != nil {
			return nil, e
		}
		if random == nil {
			return nil, auth.ErrNativeForumReply
		}
		index, e := random.NextRange(0, len(hints)-1)
		if e != nil {
			return nil, e
		}
		form.Content = hints[index]
	}
	return form, nil
}

// Parent calls this exactly once inside the admitted NativeForumDetailService,
// before its response preflight. Do not LoadBookReplies/resolve/Visit a second
// time just to attach the quick form to the already-admitted detail page.
func (s NativeForumReplyService) BindQuickReplyForm(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession, page nativeMemberResolvedPage, post repository.NativeForumDetailPost, view *frontend.BookViewView) error {
	if ctx == nil {
		return auth.ErrNativeForumReply
	}
	p, err := s.detailPage(r, values, session, page, post, view)
	if err != nil {
		return err
	}
	return s.bindPreparedQuickReply(ctx, p, view)
}

func nativeReplyReadURL(p nativeReplyPage, params url.Values) string {
	if params == nil {
		params = url.Values{}
	}
	params.Set("siteid", p.page.context.SiteID)
	params.Set("classid", p.page.context.ClassID)
	params.Set("id", strconv.FormatInt(p.query.PostID, 10))
	params.Set("return", p.backURL)
	if back, err := ParseNativeForumReturnContext(p.backURL, p.query.SiteID); err == nil {
		params.Set("lpage", strconv.FormatInt(back.Page, 10))
	}
	return frontend.BookRepliesPath + "?" + params.Encode()
}

func nativeReplyToolbarParams(page int64, order, filterText string) url.Values {
	params := url.Values{"action": {"class"}, "page": {strconv.FormatInt(page, 10)}, "ot": {order}}
	if filterText != "" {
		params.Set("mainuserid", filterText)
	}
	return params
}

func (s NativeForumReplyService) render(ctx context.Context, r *http.Request, p *nativeReplyPage, message string, redisplay bool) (frontend.BookRepliesResult, error) {
	view := frontend.BookRepliesView{PageContext: p.page.context, OriginalQueryURL: p.backURL, PostID: strconv.FormatInt(p.query.PostID, 10), ReturnLinks: []frontend.BookListLink{{Key: "topic", Label: "\u8fd4\u56de\u5e16\u5b50", URL: p.detailURL}, {Key: "list", Label: "\u8fd4\u56de\u5217\u8868", URL: p.backURL}}}
	finish := func(outcome frontend.BookViewOutcome, status int, text string) (frontend.BookRepliesResult, error) {
		view.Outcome, view.Message = outcome, text
		err := frontend.ValidateBookRepliesView(view)
		return frontend.BookRepliesResult{Status: status, View: view, SetCookies: p.cookies}, err
	}
	if p.page.access == NativeMemberLoginDenied {
		return finish(frontend.BookViewDenied, http.StatusForbidden, p.page.message)
	}
	if p.post.ID <= 0 {
		return finish(frontend.BookViewNotFound, http.StatusNotFound, "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")
	}
	if p.post.Check.Int64 == 1 {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01")
	}
	if p.post.Check.Int64 == 2 && !p.page.filter.Manager04 {
		return finish(frontend.BookViewDenied, http.StatusForbidden, "\u65e0\u6743\u67e5\u770b\u56de\u6536\u7ad9\u5e16\u5b50\u3002")
	}
	if nativeMemberLoginMissing(s.Content) || nativeMemberLoginMissing(s.Presentation) {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	main, err := p.read("mainuserid")
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	countFresh := len(main) != 0
	if numeric, e := legacy.CLRIsNumericZhCN(main); e != nil {
		return frontend.BookRepliesResult{}, e
	} else if numeric {
		n, e := legacy.ParseCLRInt64ZhCN(main)
		if e != nil {
			return frontend.BookRepliesResult{}, e
		}
		p.query.AuthorID = &n
		p.filterText = strconv.FormatInt(n, 10)
	}
	ot, err := p.read("ot")
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	p.query.Descending = ot.String() != "1"
	requested, err := p.read("page")
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	if len(requested) > 0 {
		n, e := legacy.ParseCLRInt64ZhCN(requested)
		if e != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
		}
		p.query.Page = max(1, n)
	}
	size := p.page.class.IsModel
	if size < 1 {
		size = p.page.envelope.Site.MaxPerPageDefault
	}
	if size < 1 || size > math.MaxInt32 {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	p.query.Size = size
	cacheOn, err := s.Public.Pages.setting("KL_OpenCache")
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	var list repository.NativeForumReplyPage
	found := false
	// A nonempty mainuserid must execute original fresh COUNT even if a first
	// page cache exists. Avoid cached total/filter contamination by reading the
	// full scoped filtered page; this extra native cache narrowing is explicit.
	if cacheOn.String() == "1" && p.query.Descending && p.query.Page == 1 && !countFresh {
		list, found, err = s.Cache.get(s.Public.Pages.Application, p.query)
		if err != nil {
			return frontend.BookRepliesResult{}, err
		}
	}
	if !found {
		p.progress.Stage = "full original reply list"
		list, err = s.Storage.ReadReplyPage(ctx, p.query, p.post.Replies.Int64, countFresh)
		if err != nil {
			return frontend.BookRepliesResult{}, err
		}
		if cacheOn.String() == "1" && p.query.Descending && list.Page == 1 && !countFresh {
			if err := s.Cache.add(s.Public.Pages.Application, p.query, list); err != nil {
				return frontend.BookRepliesResult{}, err
			}
		}
	}
	if len(list.Rows) != len(list.Pinned) || list.Size != size || list.Page < 1 || list.Total < 0 {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	view.Outcome, view.Message, view.PostTitle, view.ClassName, view.CustomLayout = frontend.BookViewReady, message, nativeMemberNoticeText(p.post.Title.String), p.page.class.Name, p.page.layout
	view.Sort = frontend.BookRepliesLatest
	if !p.query.Descending {
		view.Sort = frontend.BookRepliesEarliest
	}
	view.FilterAuthorID = p.filterText
	if p.filterText != "" {
		view.FilterAuthorLabel = "\u7528\u6237" + p.filterText
	}
	view.Page, view.Pages, view.Size, view.Total = list.Page, list.Pages, list.Size, list.Total
	view.StoredReplyCount = strconv.FormatInt(p.post.Replies.Int64, 10)
	if p.post.Replies.Int64 != list.Total {
		view.CountMessage = "\u5f53\u524d\u4f5c\u8005\u7b5b\u9009\u7684\u56de\u590d\u6570\u4e0e\u5e16\u5b50\u603b\u56de\u590d\u6570\u4e0d\u540c"
	}
	view.PageSummary = fmt.Sprintf("\u7b2c %d/%d \u9875\uff0c\u5171 %d \u6761", list.Page, list.Pages, list.Total)
	view.ReplySummary = fmt.Sprintf("\u5171 %d \u6761\u56de\u590d", list.Total)
	view.State, view.ReplyMessage = frontend.BookViewRepliesEmpty, "\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01"
	role := "02"
	if p.page.user != nil {
		role = p.page.user.ManagerLevel
	}
	manager, err := auth.IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|03|04|"), legacy.TextFromString(p.page.class.Admin), auth.WAPInputManagerSteps{UserID: func() (legacy.Text, error) { return legacy.TextFromString(nativeForumDetailUserText(p.page)), nil }, User: func() (any, error) { return p.page.user, nil }, ManagerLevel: func(any) (legacy.Text, error) { return legacy.TextFromString(role), nil }, IndexOf: s.Public.Pages.Matching.IndexOf})
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	for i, reply := range list.Rows {
		if reply.SiteID != p.query.SiteID || reply.PostID != p.query.PostID || reply.ClassID.Int64 != p.query.ClassID || reply.Check.Int64 != 0 {
			return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
		}
		date, e := nativeForumDetailDisplayDate(reply.Date.String)
		if e != nil {
			return frontend.BookRepliesResult{}, e
		}
		body, e := s.produceReplyContent(ctx, NativeForumDetailContentInput{Content: legacy.TextFromString(reply.Content.String), PostID: p.query.PostID, Page: 1, Size: 60001, View: "all"}, p.query.SiteID)
		if e != nil {
			return frontend.BookRepliesResult{}, e
		}
		floor := (list.Page-1)*list.Size + int64(i) + 1
		if p.query.Descending {
			floor = list.Total - (list.Page-1)*list.Size - int64(i)
		}
		floorText := strconv.FormatInt(floor, 10)
		if list.Pinned[i] {
			floorText = "\u9876\u697c"
		}
		// The captured original view LEFT JOINs UserVO_View. Avatar and sex/online
		// remain visible even when Version33 disables only ShowNickName_color.
		// Use the same-lease explicit captured UserVO mapping, site-scoped;
		// never bind a same-numbered account from another site to a reply author.
		profile := reply.Profile
		if profile != nil && (profile.SiteID != p.query.SiteID || profile.UserID != reply.AuthorID.Int64) {
			return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
		}
		if profile == nil {
			profile = &auth.UserInfo{SiteID: p.query.SiteID, UserID: reply.AuthorID.Int64, EndTime: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)}
		} else {
			copy := *profile
			profile = &copy
		}
		if auth.NativeForumReplyPart(p.page.envelope.Site.Version, 33) == "1" {
			profile.IDName = ""
		}
		author, e := s.Presentation.Author(ctx, profile, reply.Nickname.String, p.page.context.Lang, p.page.display.Ver.String(), p.page.envelope.RequestTime)
		if e != nil {
			return frontend.BookRepliesResult{}, e
		}
		author.Links = append(author.Links, nativeReplyProfileLink(p.page.context.SiteID, author.ID, s.ProfileReady))
		item := frontend.BookRepliesRow{BookViewReply: frontend.BookViewReply{ID: strconv.FormatInt(reply.ID, 10), Floor: floorText, Date: date, Author: author, Content: &body.Body}, Pinned: list.Pinned[i]}
		if reply.Reward.Int64 > 0 {
			item.Reward = strconv.FormatInt(reply.Reward.Int64, 10)
		}
		params := url.Values{"reply": {strconv.FormatInt(floor, 10)}, "replyid": {item.ID}, "touserid": {author.ID}, "page": {strconv.FormatInt(list.Page, 10)}, "ot": {"0"}}
		if !p.query.Descending {
			params.Set("ot", "1")
		}
		if nativeForumDetailUserText(p.page) == p.post.AuthorID.String && p.post.Bounty.Int64 > 0 && reply.Reward.Int64 == 0 {
			item.Actions = append(item.Actions, nativeForumPending("reward-reply", "\u8d4f\u5206"))
		}
		if manager {
			for _, action := range []struct{ key, label string }{{"send-reply-money", "\u9001\u5e01"}, {"delete-reply", "\u5220\u9664"}, {"review-reply", "\u5ba1\u6838"}} {
				item.Actions = append(item.Actions, nativeForumPending(action.key, action.label))
			}
			label := "\u7f6e\u9876"
			if list.Pinned[i] {
				label = "\u6d88\u9876"
			}
			item.Actions = append(item.Actions, nativeForumPending("pin-reply", label))
		} else if nativeForumDetailUserText(p.page) == author.ID {
			item.Actions = append(item.Actions, nativeForumPending("delete-own-reply", "\u5220\u6211"))
		}
		// Original pin displacement can produce zero/negative directed floors.
		// v4 quote markup admits positive floors only; never expose a write that
		// would insert original content and fail only at the rendering boundary.
		directed := frontend.BookListLink{Key: "reply", Label: "\u56de\u590d", URL: nativeReplyReadURL(*p, params)}
		if reply.AuthorID.Int64 == 0 || floor <= 0 {
			directed = nativeForumPending("reply", "\u56de\u590d")
		}
		item.Actions = append(item.Actions, directed, frontend.BookListLink{Key: "only-author", Label: "\u53ea\u770bTA", URL: nativeReplyReadURL(*p, url.Values{"mainuserid": {author.ID}, "ot": {"0"}})})
		if reply.Down.Int64 > 0 {
			attachment := nativeForumPending("reply-attachments", fmt.Sprintf("\u67e5\u770b%d\u4e2a\u9644\u4ef6", reply.Down.Int64))
			if s.AttachmentReady {
				attachment.URL = "/bbs/book_re_addfileshow.html?" + url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}, "id": {strconv.FormatInt(p.query.PostID, 10)}, "reid": {item.ID}}.Encode()
				attachment.PendingReason = ""
			}
			item.Attachments = &attachment
		}
		view.Rows = append(view.Rows, item)
		view.State, view.ReplyMessage = frontend.BookViewRepliesRecords, ""
	}
	params := url.Values{"action": {"class"}, "ot": {"0"}, "getTotal": {strconv.FormatInt(list.Total, 10)}}
	if !p.query.Descending {
		params.Set("ot", "1")
	}
	if p.filterText != "" {
		params.Set("mainuserid", p.filterText)
	}
	for _, target := range []struct {
		key, label string
		page       int64
	}{{"first", "\u9996\u9875", 1}, {"previous", "\u4e0a\u9875", list.Page - 1}, {"next", "\u4e0b\u9875", list.Page + 1}, {"last", "\u672b\u9875", list.Pages}} {
		if target.page < 1 || target.page > list.Pages || (target.key == "first" || target.key == "previous") && list.Page == 1 || (target.key == "next" || target.key == "last") && list.Page == list.Pages {
			continue
		}
		query := url.Values{}
		for key, values := range params {
			query[key] = append([]string(nil), values...)
		}
		query.Set("page", strconv.FormatInt(target.page, 10))
		view.PageLinks = append(view.PageLinks, frontend.BookListLink{Key: target.key, Label: target.label, URL: nativeReplyReadURL(*p, query)})
	}
	if list.Pages > 1 {
		jumpURL, err := url.Parse(nativeReplyReadURL(*p, params))
		if err != nil {
			return frontend.BookRepliesResult{}, err
		}
		hidden := map[string]string{}
		for key, value := range jumpURL.Query() {
			if len(value) != 1 {
				return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
			}
			hidden[key] = value[0]
		}
		view.PageJump = &frontend.BookRepliesPageJump{ActionURL: frontend.BookRepliesPath, PageLabel: "\u9875\u7801", SubmitLabel: "Go", Hidden: hidden}
	}
	sortKey, sortLabel, sortOrder := "earliest", "\u6309\u6700\u65e9\u56de\u590d", "1"
	if !p.query.Descending {
		sortKey, sortLabel, sortOrder = "latest", "\u6309\u6700\u65b0\u56de\u590d", "0"
	}
	currentOrder := "0"
	if !p.query.Descending {
		currentOrder = "1"
	}
	current := nativeReplyToolbarParams(list.Page, currentOrder, p.filterText)
	sortParams := nativeReplyToolbarParams(list.Page, sortOrder, p.filterText)
	landlord := nativeReplyToolbarParams(list.Page, current.Get("ot"), p.filterText)
	// Original toolbar's landlord-labelled link reuses mainuserid rather than
	// deriving a new author filter. Preserve that behavior for admitted numeric
	// filters; unsupported nonnumeric raw filters remain a documented boundary.
	view.TopToolbar = []frontend.BookListLink{{Key: sortKey, Label: sortLabel, URL: nativeReplyReadURL(*p, sortParams)}, {Key: "landlord", Label: "\u697c\u4e3b\u56de\u590d", URL: nativeReplyReadURL(*p, landlord)}, {Key: "topic", Label: "\u8fd4\u56de\u4e3b\u9898", URL: p.detailURL}, {Key: "refresh", Label: "\u5237\u65b0", URL: nativeReplyReadURL(*p, current)}}
	view.ReplyForm, err = s.form(ctx, *p, redisplay)
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	if view.ReplyForm == nil {
		view.ReplyPendingReason = "\u5f53\u524d\u5e16\u5b50\u6216\u8eab\u4efd\u4e0d\u5141\u8bb8\u56de\u590d"
	}
	view.TopAd, view.BottomAd, view.FooterNote, view.DownNavigation, err = s.Presentation.Chrome(ctx, r, p.page.context, p.page.chrome)
	if err != nil {
		return frontend.BookRepliesResult{}, err
	}
	if view.DownNavigation != nil {
		view.ReturnLinks = nil
	}
	if err := frontend.ValidateBookRepliesView(view); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return frontend.BookRepliesResult{Status: http.StatusOK, View: view, SetCookies: p.cookies}, nil
}

func nativeReplyProfileLink(site, author string, ready bool) frontend.BookListLink {
	link := nativeForumPending("profile", "\u8d44\u6599")
	if ready && author != "0" {
		link.URL = "/bbs/userinfo.html?" + url.Values{"siteid": {site}, "touserid": {author}}.Encode()
		link.PendingReason = ""
	}
	return link
}
