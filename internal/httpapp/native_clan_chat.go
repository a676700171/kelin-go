package httpapp

import (
	"context"
	"net/http"
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeClanChatInitial(view frontend.ClanPageView, read func(string) (legacy.Text, error), private bool) (resolved frontend.ClanPageView, action, kind, nickname legacy.Text, err error) {
	resolved = view
	action, err = read("action")
	if err != nil {
		return
	}
	id, e := read("id")
	if e != nil {
		err = e
		return
	}
	kind, err = read("type")
	if err != nil {
		return
	}
	target, e := read("touserid")
	if e != nil {
		err = e
		return
	}
	if private {
		nickname, err = read("tonickname")
		if err != nil {
			return
		}
	}
	kind, err = auth.NativeClanNumeric(kind, "0")
	if err != nil {
		return
	}
	id, err = auth.NativeClanNumeric(id, "0")
	if err != nil {
		return
	}
	target, err = auth.NativeClanNumeric(target, "0")
	if err != nil {
		return
	}
	id, err = read("id")
	if err != nil {
		return
	}
	id, err = auth.NativeClanNumeric(id, "0")
	if err != nil {
		return
	}
	resolved.ID, resolved.ToUserID = id.String(), target.String()
	return
}

func (s *NativeClanService) submitChat(ctx context.Context, r *http.Request, view *frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), lease *repository.NativeClanLease, clan *int64, target int64, targetNickname string, private bool, receipts *[]repository.NativeClanReceipt) error {
	content, err := read("content")
	if err != nil {
		return err
	}
	previous, _ := session.GetText("content")
	identity := nativeClanPasswordIdentity(page)
	if identity == nil {
		return repository.ErrNativeClan
	}
	site := page.envelope.Site.SiteID
	info, err := auth.SubmitNativeClanChat(content, previous, auth.NativeClanChatSubmitSteps{
		Waiting: func() (bool, error) {
			setting, e := s.Pages.setting("KL_CheckIPTime")
			if e != nil {
				return false, e
			}
			view.WaitingSeconds = setting.String()
			threshold, e := legacy.ParseCLRInt64ZhCN(setting)
			if e != nil {
				return false, e
			}
			if threshold == 0 {
				return false, nil
			}
			seconds, e := lease.ActionSeconds(site, identity.UserID, page.ip)
			return threshold > seconds, e
		},
		Write: func(value legacy.Text) error {
			if e := nativeClanContinuationToken(session, page, *view, "add", values); e != nil {
				return e
			}
			if e := nativeClanConsumeToken(session, page, *view, "add"); e != nil {
				return e
			}
			kind := int64(5)
			if private {
				kind = 3
				if view.ToUserID == "0" {
					targetNickname = "\u5927\u5bb6"
				}
			}
			receipt, e := lease.AddPKMessage(site, identity.UserID, target, kind, page.nickname.String(), targetNickname, value.String(), clan, true)
			*receipts = append(*receipts, receipt)
			return e
		},
		SetContent: func(value legacy.Text) error {
			if !session.SetText("content", value) {
				return repository.ErrNativeClan
			}
			return nil
		},
		Visit: func() error {
			action := "\u5728\u5bb6\u65cf\u804a\u5929\u5ba4\u53d1\u8a00\u3002"
			if view.Kind == frontend.ClanArenaChat {
				action = "\u5728\u5bb6\u65cf\u4e89\u9738\u573a\u53d1\u8a00\u3002"
			}
			return s.remainingVisit(ctx, r, page, session, values, action)
		},
	})
	if err != nil {
		return err
	}
	view.Info, view.InfoConfirmed = info, true
	if info == "OK" {
		if !repository.NativeClanReceiptsVerified(*receipts) {
			return repository.ErrNativeClan
		}
		view.MutationCommitted = true
	}
	return nil
}

func (s *NativeClanService) conversationPage(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	back := s.link("/clan/main.html", view.PageContext, nil).URL
	identity := nativeClanPasswordIdentity(page)
	// clan/chat_list IsLogin is its very first producer operation; arena chat
	// reaches it only after its duplicate id/filter reads.
	if view.Kind == frontend.ClanChat && (identity == nil || identity.UserID == 0) {
		step.Terminal, step.BackURL = nativeClanAdminLogin, back
		return step, nil
	}
	view, action, kind, _, err := nativeClanChatInitial(view, read, false)
	if err != nil {
		return step, err
	}
	step.View = view
	if identity == nil || identity.UserID == 0 {
		step.Terminal, step.BackURL = nativeClanAdminLogin, back
		return step, nil
	}
	lease, err := open(true)
	if err != nil {
		return step, err
	}
	site := page.envelope.Site.SiteID
	clan := int64(0)
	title := "\u4e89\u9738\u4fe1\u606f"
	admin := false
	if view.Kind == frontend.ClanChat {
		number, e := legacy.ParseCLRInt32(legacy.TextFromString(view.ID))
		if e != nil {
			return step, e
		}
		clan = int64(number)
		book, e := lease.Clan(clan)
		if e != nil {
			return step, e
		}
		if book == nil {
			return nativeClanAdminTipStep(step, "\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
		}
		if book.SiteID != site {
			return nativeClanAdminTipStep(step, "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
		}
		admin, e = auth.NativeClanManager(page.user, book.CreateID, legacy.TextFromString(book.Administrators), s.Pages.Matching.IndexOf)
		if e != nil {
			return step, e
		}
		count, e := lease.CountMember(site, identity.UserID, clan)
		if e != nil {
			return step, e
		}
		if count == 0 {
			return nativeClanAdminTipStep(step, "\u975e\u672c\u5bb6\u65cf\u6210\u5458\u4e0d\u80fd\u8fdb\u5165\u54e6\uff5e", s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}).URL), nil
		}
		title = book.Name + "\u804a\u5929\u5ba4"
	}
	// ArenaChat posts before its rob/config chain; ClanChat posts after it.
	if view.Kind == frontend.ClanArenaChat && action.String() == "add" {
		if err = s.submitChat(ctx, r, &view, page, session, values, read, lease, nil, 0, "\u7cfb\u7edf\u6d88\u606f", false, receipts); err != nil {
			return step, err
		}
	}
	rob, err := s.chatRob(ctx, r, view, page, session, values, read, lease, receipts)
	if err != nil {
		return step, err
	}
	if view.Kind == frontend.ClanChat && action.String() == "add" {
		if err = s.submitChat(ctx, r, &view, page, session, values, read, lease, &clan, 0, "\u5927\u5bb6", false, receipts); err != nil {
			return step, err
		}
	}
	total, current, size, pager, e := s.pagination(view, page, class, read, func() (int64, error) { return lease.CountPKMessages(site, clan) }, nativeClanPath(view.Kind), url.Values{"id": {view.ID}, "type": {kind.String()}})
	view.PageNumber = nativeClanInt(current)
	var rows []repository.NativeClanPKMessage
	if e == nil {
		rows, e = lease.PKMessages(site, clan, current, size, total, false)
	}
	if e != nil {
		exception, capture := s.remainingCaughtException(ctx, r, e)
		if capture != nil {
			return step, capture
		}
		view.Error = nativeClanText(exception)
	}
	messages, err := s.pkMessageRows(rows, view, size*(current-1), admin)
	if err != nil {
		return step, err
	}
	csrf, err := nativeClanToken(session, page, view, "add", true)
	if err != nil {
		return step, err
	}
	refresh := nativeClanPath(view.Kind)
	if view.Kind == frontend.ClanArenaChat {
		refresh = "/clan/user_pk_list.html"
	}
	chat := &frontend.ClanConversationPage{Title: title, ChatRob: nativeClanText(rob), Rows: messages, ListNull: rows == nil, IsAdmin: admin, ShowReturn: view.ID != "0", Pagination: nativeClanText(pager), Form: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Refresh: s.link(refresh, view.PageContext, url.Values{"id": {view.ID}}), Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/clan/main.html", view.PageContext, url.Values{"id": {view.ID}})}
	if view.Kind == frontend.ClanChat {
		view.Chat = chat
	} else {
		view.ArenaChat = chat
	}
	step.View = view
	return step, nil
}

func (s *NativeClanService) privateChatPage(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	back := s.link("/clan/main.html", view.PageContext, nil).URL
	identity := nativeClanPasswordIdentity(page)
	if identity == nil || identity.UserID == 0 {
		step.Terminal, step.BackURL = nativeClanAdminLogin, back
		return step, nil
	}
	view, action, _, nickname, err := nativeClanChatInitial(view, read, true)
	if err != nil {
		return step, err
	}
	step.View = view
	number, err := legacy.ParseCLRInt32(legacy.TextFromString(view.ID))
	if err != nil {
		return step, err
	}
	clan := int64(number)
	lease, err := open(action.String() == "add")
	if err != nil {
		return step, err
	}
	site := page.envelope.Site.SiteID
	book, err := lease.Clan(clan)
	if err != nil {
		return step, err
	}
	if book == nil {
		return nativeClanAdminTipStep(step, "\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
	}
	if book.SiteID != site {
		return nativeClanAdminTipStep(step, "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
	}
	count, err := lease.CountMember(site, identity.UserID, clan)
	if err != nil {
		return step, err
	}
	if count == 0 {
		return nativeClanAdminTipStep(step, "\u975e\u672c\u5bb6\u65cf\u6210\u5458\u4e0d\u80fd\u8fdb\u5165\u54e6\uff5e", s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}).URL), nil
	}
	if action.String() == "add" {
		target, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ToUserID))
		if e != nil {
			return step, e
		}
		if err = s.submitChat(ctx, r, &view, page, session, values, read, lease, &clan, target, nickname.String(), true, receipts); err != nil {
			return step, err
		}
		if view.Info == "OK" && view.ToUserID == "0" {
			nickname = legacy.TextFromString("\u5927\u5bb6")
		}
	}
	csrf, err := nativeClanToken(session, page, view, "add", true)
	if err != nil {
		return step, err
	}
	targetQuery := url.Values{"id": {"0"}, "touserid": {view.ToUserID}}
	chat := &frontend.ClanPrivateChatPage{ToUserID: view.ToUserID, ToNickname: nickname.String(), TargetName: nativeClanText(nickname.String()), ShowReturn: view.ID != "0", Form: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Target: s.link("/clan/myinfo.html", view.PageContext, targetQuery), BackChat: s.link("/clan/chat_list.html", view.PageContext, url.Values{"id": {view.ID}}), Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/clan/main.html", view.PageContext, url.Values{"id": {view.ID}})}
	if view.Info == "OK" {
		chat.TimerSeconds = "3"
		chat.TimerTarget = chat.BackChat
	}
	view.PrivateChat = chat
	step.View = view
	return step, nil
}

func (s *NativeClanService) deleteChatPage(r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	action, err := read("action")
	if err != nil {
		return step, err
	}
	id, err := read("id")
	if err != nil {
		return step, err
	}
	delid, err := read("delid")
	if err != nil {
		return step, err
	}
	current, err := read("page")
	if err != nil {
		return step, err
	}
	id, err = auth.NativeClanNumeric(id, "0")
	if err != nil {
		return step, err
	}
	view.ID, view.PageNumber = id.String(), current.String()
	step.View = view
	number, err := legacy.ParseCLRInt32(id)
	if err != nil {
		return step, err
	}
	lease, err := open(action.String() == "godel")
	if err != nil {
		return step, err
	}
	site := page.envelope.Site.SiteID
	book, err := lease.Clan(int64(number))
	if err != nil {
		return step, err
	}
	if book == nil {
		return nativeClanAdminTipStep(step, "\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
	}
	if book.SiteID != site {
		return nativeClanAdminTipStep(step, "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", ""), nil
	}
	manager, err := auth.NativeClanManager(page.user, book.CreateID, legacy.TextFromString(book.Administrators), s.Pages.Matching.IndexOf)
	if err != nil {
		return step, err
	}
	if !manager {
		return nativeClanAdminTipStep(step, "\u62b1\u6b49\uff0c\u4f60\u6ca1\u6709\u6743\u9650\u64cd\u4f5c\uff01", ""), nil
	}
	csrf, err := nativeClanToken(session, page, view, "godel", true)
	if err != nil {
		return step, err
	}
	if action.String() == "godel" {
		if e := nativeClanContinuationToken(session, page, view, "godel", values); e != nil {
			return step, e
		}
		var receipt repository.NativeClanReceipt
		messageID, e := legacy.ParseCLRInt64ZhCN(delid)
		if e == nil {
			if e = nativeClanConsumeToken(session, page, view, "godel"); e != nil {
				return step, e
			}
			receipt, e = lease.DeletePKMessage(site, int64(number), messageID)
			*receipts = append(*receipts, receipt)
		}
		if e != nil {
			exception, capture := s.remainingCaughtException(r.Context(), r, e)
			if capture != nil {
				return step, capture
			}
			view.Info, view.InfoConfirmed = exception, true
		} else {
			view.Info, view.InfoConfirmed, view.MutationCommitted = "OK", true, true
		}
		csrf, e = nativeClanToken(session, page, view, "godel", true)
		if e != nil {
			return step, e
		}
	}
	view.DeleteChat = &frontend.ClanConfirmationPage{Confirm: s.link(nativeClanPath(view.Kind), view.PageContext, url.Values{"id": {view.ID}, "page": {view.PageNumber}, "delid": {delid.String()}, "action": {"godel"}, "csrf": {csrf}}), Return: s.link("/clan/chat_list.html", view.PageContext, url.Values{"id": {view.ID}, "page": {view.PageNumber}})}
	step.View = view
	return step, nil
}
