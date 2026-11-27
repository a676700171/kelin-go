package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeMemberMessageService) avatar(value legacy.Text, alt string) (frontend.MemberMessageImage, error) {
	image := frontend.MemberMessageImage{URL: nativeMessageHeadImgURL(value), Alt: alt}
	if e := frontend.MemberMessageValidateImage(image); e != nil {
		return frontend.MemberMessageImage{}, e
	}
	return image, nil
}
func (s NativeMemberMessageService) list(ctx context.Context, p *nativeMessagePage) (frontend.MemberMessageResult, error) {
	// Page_Load's godel switch arm does NOT invoke showclass. Retain the real
	// constructor defaults and render its source null-list page without SQL.
	if p.action == "godel" {
		p.types = "0"
		p.pageText = "1"
	}
	if e := nativeMessageAdmitDisplay(p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if p.types == "2" && p.system != "0" {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	key := legacy.Text{}
	var pagination *frontend.MemberMessagePagination
	paginationFallback := ""
	data := repository.NativeMemberMessagePage{RowsNull: true, Page: 1, Size: 10}
	var sourceError error
	if p.action != "godel" {
		var e error
		key, e = p.read("key")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		pageText, e := p.read("page")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		hint, e := p.read("gettotal")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		system, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.system))
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		beforeRows := func(total, size, page int64) error {
			p.pageText = strconv.FormatInt(page, 10)
			pageURL := nativeMessageURL(*p, frontend.MemberMessageListPath, url.Values{"action": {"class"}, "key": {key.String()}, "gettotal": {strconv.FormatInt(total, 10)}})
			paginationFallback = pageURL
			var e error
			pagination, e = nativeMessagePagination(*p, total, size, page, pageURL)
			return e
		}
		data, sourceError = s.Store.ReadMessagePage(ctx, repository.NativeMemberMessageQuery{Scope: p.scope, Outbox: p.types == "2", System: &system, Key: key, Page: 1, Size: p.page.envelope.Site.MaxPerPageDefault, RawPage: &pageText, RawTotalHint: &hint, BeforeRows: beforeRows})
		if sourceError != nil && !nativeMessageSourceCaught(sourceError) {
			return frontend.MemberMessageResult{}, sourceError
		}
	}
	p.pageText = strconv.FormatInt(data.Page, 10)
	view := nativeMessageBaseView(*p)
	view.Outcome = frontend.MemberMessageReady
	box := "\u6536\u4ef6\u7bb1"
	if p.system == "1" {
		box = "\u7cfb\u7edf"
	} else if p.system == "2" {
		box = "\u6536\u85cf\u5939"
	} else if p.types == "2" {
		box = "\u53d1\u4ef6\u7bb1"
	}
	searchHidden := []frontend.NativeHiddenField{{Name: "action", Value: "class"}, {Name: "siteid", Value: p.page.context.SiteID}, {Name: "classid", Value: p.page.context.ClassID}, {Name: "types", Value: p.types}, {Name: "issystem", Value: p.system}, {Name: "backurl", Value: p.back}, {Name: "sid", Value: p.page.context.SID}}
	// Original search input has no value attribute: the filter stays in link
	// state, but the rendered input remains blank after a search.
	list := &frontend.MemberMessageList{Types: p.types, IsSystem: p.system, BoxTitle: box, Total: strconv.FormatInt(data.Total, 10), Search: &frontend.MemberMessageSearchForm{ActionURL: frontend.MemberMessageListPath, Key: "", Placeholder: "\u641c\u7d22" + strconv.FormatInt(data.Total, 10) + "\u6761\u5185\u4fe1", HiddenFields: searchHidden}}
	for _, item := range []struct{ key, label, types, system string }{{"inbox", "\u6536\u4fe1\u7bb1", "0", "0"}, {"sent", "\u53d1\u4fe1\u7bb1", "2", "0"}, {"saved", "\u6536\u85cf\u5939", "0", "2"}} {
		link := nativeMessageLink(*p, item.key, item.label, frontend.MemberMessageListPath, url.Values{"types": {item.types}, "issystem": {item.system}, "page": {"1"}})
		list.Tabs = append(list.Tabs, frontend.MemberMessageTab{MemberMessageLink: link, Selected: p.types == item.types && p.system == item.system})
	}
	// The source always displays the system row. If no record exists its title
	// remains empty and its date is the page's constructor Now, not a fake row.
	systemDate, e := legacy.CLRBusinessDateTime(p.page.envelope.RequestTime, 0)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	systemTitle := ""
	if data.SystemTitleRead {
		systemTitle = data.SystemTitle.String()
	}
	if data.SystemTimeRead {
		if data.SystemTime == nil {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		systemDate = *data.SystemTime
	}
	date, e := s.showDate(systemDate)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	list.SystemNotice = &frontend.MemberMessageRow{Nickname: "\u7cfb\u7edf\u901a\u77e5", Title: systemTitle, Date: date, Unread: data.SystemUnread > 0, URL: nativeMessageURL(*p, frontend.MemberMessageListPath, url.Values{"types": {"0"}, "issystem": {"1"}, "page": {"1"}}), Avatar: frontend.MemberMessageImage{URL: frontend.MemberMessageAssetPath + "xttz.png", Alt: "\u7cfb\u7edf\u901a\u77e5"}}
	for _, row := range data.Rows {
		m := row.Message
		if m == nil || m.SiteID != p.scope.SiteID || m.ToUserID != p.scope.UserID {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		date, e := s.showDate(m.AddTime)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		head := row.HeadImage
		if p.types == "2" {
			head = legacy.TextFromString(p.page.user.HeadImg)
		}
		avatar, e := s.avatar(head, "")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		id := strconv.FormatInt(m.ID, 10)
		list.Rows = append(list.Rows, frontend.MemberMessageRow{ID: id, Nickname: m.Nickname.String(), Title: m.Title.String(), Date: date, Unread: m.IsNew == 1, Avatar: avatar, URL: nativeMessageURL(*p, frontend.MemberMessageDetailPath, url.Values{"id": {id}, "key": {key.String()}})})
	}
	list.RowsState = frontend.MemberMessageRecords
	if data.RowsNull {
		if len(data.Rows) != 0 {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		list.RowsState = frontend.MemberMessageEmpty
		list.EmptyMessage = "\u6682\u65e0" + box + "\u6d88\u606f\uff01"
	}
	if data.PaginationReady {
		if pagination == nil {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		list.Pagination = pagination
	} else {
		list.PaginationFallbackText = paginationFallback
	}
	send := nativeMessageLink(*p, "send", "\u53d1\u9001\u6d88\u606f", frontend.MemberMessageComposePath, nil)
	clearLabel := "\u6e05\u7a7a" + box
	if p.system == "1" {
		clearLabel = "\u6e05\u7a7a\u7cfb\u7edf\u6d88\u606f"
	}
	clear := nativeMessageLink(*p, "clear", clearLabel, frontend.MemberMessageDeletePath, url.Values{"action": {"delall"}})
	list.SendLink, list.ClearLink = &send, &clear
	view.List = list
	if sourceError != nil {
		errorHTML, e := nativeMessageSourceErrorHTML(sourceError, "", true)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		return nativeMessageDiagnosticResult(p, view, &frontend.MemberMessageDiagnostic{Operation: "list", HTML: errorHTML, Placement: "after-page", RetryForbidden: p.progress.RetryForbidden}, sourceError)
	}
	return nativeMessageRendered(*p, view)
}

func nativeMessageYearExpiry(now time.Time) (time.Time, error) {
	now = now.In(legacy.Shanghai())
	if now.Year() < 1 || now.Year() >= 9999 {
		return time.Time{}, auth.ErrNativeMemberMessage
	}
	day := now.Day()
	last := time.Date(now.Year()+1, now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	if day > last {
		day = last
	}
	return time.Date(now.Year()+1, now.Month(), day, now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location()), nil
}
func (s NativeMemberMessageService) detailCookie(r *http.Request, p *nativeMessagePage) error {
	value, e := p.read("isclose")
	if e != nil {
		return e
	}
	if len(value) == 0 {
		if _, e := r.Cookie("KL_MESSAGE_TIMES"); e != nil && !errors.Is(e, http.ErrNoCookie) {
			return e
		}
		return nil
	}
	now, e := s.clock()
	if e != nil {
		return e
	}
	expiry, e := nativeMessageYearExpiry(now)
	if e != nil {
		return e
	}
	header := (legacy.SIDCookie{Name: "KL_MESSAGE_TIMES", Value: value.String(), Expires: &expiry}).Header()
	if e := nativeMemberLoginCookies([]string{header}); e != nil {
		return e
	}
	p.cookies = append(p.cookies, header)
	return nil
}
func nativeMessageReplyContext(p nativeMessagePage, id int64) nativeMessagePage {
	// Bind the destination compose context, not the source detail context.
	rawID := p.idText
	if rawID == "" {
		rawID = strconv.FormatInt(id, 10)
	}
	p.kind = frontend.MemberMessageComposeKind
	p.idText = ""
	p.id = 0
	p.toIDText = rawID
	p.toID = id
	p.action = "gomod"
	return p
}
func nativeMessageChatOutgoing(message *auth.WAPMessageRecord, userID int64) bool {
	return message != nil && message.ToUserID != userID
}
func (s NativeMemberMessageService) detail(ctx context.Context, r *http.Request, p *nativeMessagePage) (frontend.MemberMessageResult, error) {
	if e := nativeMessageAdmitDisplay(p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if e := s.detailCookie(r, p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	m, e := s.Store.ReadMessage(ctx, p.scope, p.id)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if m == nil {
		return nativeMessageOutcome(*p, frontend.MemberMessageNotFound, "\u4fe1\u606f\u4e0d\u5b58\u5728\uff01")
	}
	if m.UserID != p.scope.UserID && m.ToUserID != p.scope.UserID {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	if nativeMemberLoginMissing(s.Pages.Profiles) || s.ProfileURL == nil {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	peer, e := s.Pages.Profiles.GetUserInfo(ctx, m.UserID, p.scope.SiteID, p.page.envelope.RequestTime)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if peer == nil {
		fallback, e := s.Pages.Profiles.GetUserInfo(ctx, p.scope.SiteID, p.scope.SiteID, p.page.envelope.RequestTime)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if fallback == nil || fallback.SiteID != p.scope.SiteID || fallback.UserID != p.scope.SiteID || !fallback.LatestProfileFieldsRead {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		copy := *fallback
		copy.Nickname = "\u6e38\u5ba2"
		copy.UserID = 0
		peer = &copy
	}
	if peer.SiteID != p.scope.SiteID || peer.UserID != m.UserID && peer.UserID != 0 || !peer.LatestProfileFieldsRead {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	// Current frontend requires positive PeerID. Retain the real source guest0
	// branch but stop before read-mark until its typed display seam is provided.
	if peer.UserID == 0 {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	if m.IsNew == 1 {
		key := "NativeMemberMessages:ReadMark:" + p.page.context.SiteID + ":" + strconv.FormatInt(p.scope.UserID, 10) + ":" + strconv.FormatInt(m.ID, 10)
		pending, _ := p.session.GetString(key)
		if pending != "" {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		if !p.session.SetString(key, "pending") {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		receipt, e := s.Store.MarkMessageRead(ctx, p.scope, m.ID)
		if e := p.receipt(receipt, e); e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if !p.session.SetString(key, "") {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
	}
	system, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.system))
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	rows, e := s.Store.ReadMessageDialogue(ctx, p.scope, m.UserID, system)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	view := nativeMessageBaseView(*p)
	view.Outcome = frontend.MemberMessageReady
	id := p.idText
	detail := &frontend.MemberMessageDetail{ID: id, PeerID: strconv.FormatInt(peer.UserID, 10), PeerNickname: peer.Nickname, Online: peer.IsOnline == "1", BackLink: nativeMessageLink(*p, "back", "\u8fd4\u56de\u4e0a\u7ea7", frontend.MemberMessageListPath, nil), RefreshLink: nativeMessageLink(*p, "refresh", "\u5237\u65b0", frontend.MemberMessageDetailPath, url.Values{"id": {id}})}
	replyPage := nativeMessageReplyContext(*p, m.ID)
	token, e := nativeMessageToken(replyPage, "send", true)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	detail.ReplyForm = &frontend.MemberMessageForm{Reply: true, ActionURL: nativeMessageURL(replyPage, frontend.MemberMessageComposePath, nil), HiddenFields: nativeMessageHidden(replyPage, "gomod", token, frontend.NativeHiddenField{Name: "toid", Value: replyPage.toIDText}, frontend.NativeHiddenField{Name: "title", Value: ""}, frontend.NativeHiddenField{Name: "touseridlist", Value: strconv.FormatInt(m.UserID, 10)})}
	p.progress.Stage = "latest native aggregate message ToWML content"
	detail.ConversationHTML, e = s.chatAggregate(ctx, *p, rows, system)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	detail.RowsState = frontend.MemberMessageRecords
	if rows == nil {
		detail.RowsState = frontend.MemberMessageEmpty
	}
	detail.EmptyMessage = ""
	detail.DeleteLinks = []frontend.MemberMessageLink{nativeMessageLink(*p, "delete-current", "\u5220\u9664\u672c\u6761\u4f1a\u8bdd", frontend.MemberMessageDeletePath, url.Values{"action": {"del"}, "id": {id}}), nativeMessageLink(*p, "delete-page", "\u5220\u9664\u672c\u9875\u4f1a\u8bdd", frontend.MemberMessageDeletePath, url.Values{"action": {"delother"}, "id": {id}})}
	savePage := *p
	savePage.kind = frontend.MemberMessageListKind
	savePage.idText = id
	savePage.id = m.ID
	savePage.toIDText = ""
	savePage.toID = 0
	saveToken, e := nativeMessageToken(savePage, "save", true)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	detail.ViewLinks = []frontend.MemberMessageLink{nativeMessageLink(savePage, "save", "\u8f6c\u79fb\u81f3\u6536\u85cf\u5939", frontend.MemberMessageListPath, url.Values{"action": {"save"}, "id": {id}, "csrf": {saveToken}}), nativeMessageLink(*p, "return-list", "\u8fd4\u56de\u4e0a\u7ea7\u5217\u8868", frontend.MemberMessageListPath, nil)}
	view.Detail = detail
	return nativeMessageRendered(*p, view)
}
