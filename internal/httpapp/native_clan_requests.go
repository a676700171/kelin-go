package httpapp

import (
	"net/http"
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s *NativeClanService) requestsPage(r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), lease *repository.NativeClanLease, action string, receipts *[]repository.NativeClanReceipt) (frontend.ClanPageView, bool, error) {
	id, err := legacy.ParseCLRInt32(legacy.TextFromString(view.ID))
	if err != nil {
		return view, false, err
	}
	book, err := lease.Clan(int64(id))
	if err != nil {
		return view, false, err
	}
	if book == nil {
		return nativeClanTerminal(view, "\u63d0\u793a", "\u65e0\u6b64\u5bb6\u65cfID"+view.ID+"\uff01", page.layout), true, nil
	}
	if book.SiteID != page.envelope.Site.SiteID {
		return nativeClanTerminal(view, "\u63d0\u793a", "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cfID"+view.ID+"\uff01", page.layout), true, nil
	}
	manager, err := auth.NativeClanManager(page.user, book.CreateID, legacy.TextFromString(book.Administrators), s.Pages.Matching.IndexOf)
	if err != nil {
		return view, false, err
	}
	if !manager {
		return nativeClanTerminal(view, "\u63d0\u793a", "\u62b1\u6b49\uff0c\u4f60\u6ca1\u6709\u6743\u9650\u7ba1\u7406\uff01", page.layout), true, nil
	}
	typeText, err := read("type")
	if err != nil {
		return view, false, err
	}
	typeText, err = auth.NativeClanNumeric(typeText, "0")
	if err != nil {
		return view, false, err
	}
	targetText, err := read("touserid")
	if err != nil {
		return view, false, err
	}
	targetText, err = auth.NativeClanNumeric(targetText, "0")
	if err != nil {
		return view, false, err
	}
	view.ToUserID = targetText.String()
	reviewer := int64(0)
	if page.user != nil {
		reviewer = page.user.UserID
	}
	mutating := action == "okall" || action == "no" || action == "ok" && targetText.String() != "0"
	consumed := false
	if mutating {
		if err = nativeClanCheckToken(session, page, view, "review", values, r.Method == http.MethodGet); err != nil {
			return view, false, err
		}
	}
	review := func(target int64, text string, approve bool) (bool, error) {
		// Keep the token until a real target is selected; one batch has one
		// consumption, while all subsequent original commands retain receipts.
		if !consumed {
			if e := nativeClanConsumeToken(session, page, view, "review"); e != nil {
				return false, e
			}
			consumed = true
		}
		result, e := lease.ReviewJoinRequest(book, target, text, reviewer, page.nickname.String(), page.ip, approve)
		*receipts = append(*receipts, result.Receipts...)
		if e != nil {
			return false, e
		}
		if result.Repeated {
			return true, nil
		}
		view.Info = result.Info
		view.InfoConfirmed = true
		return false, nil
	}
	if action == "okall" {
		rows, e := lease.AllRequests(book.SiteID, book.ID)
		if e != nil {
			return view, false, e
		}
		for _, row := range rows {
			valid, e := auth.NativeMemberRelationsIsNumeric(legacy.TextFromString(nativeClanInt(row.UserID)))
			if e != nil {
				return view, false, e
			}
			if !valid {
				continue
			}
			repeated, e := review(row.UserID, nativeClanInt(row.UserID), true)
			if e != nil {
				return view, false, e
			}
			if repeated {
				return nativeClanTerminal(view, "\u63d0\u793a", "\u5df2\u7ecf\u64cd\u4f5c\u8fc7\u4e86\uff0c\u8bf7\u52ff\u91cd\u590d\u5237\u65b0\u3002", page.layout), true, nil
			}
		}
		view.Info, view.InfoConfirmed = "\u64cd\u4f5c\u6210\u529f\uff01", true
	} else if action == "ok" && targetText.String() == "0" {
		view.Info, view.InfoConfirmed = "\u4f1a\u5458ID\uff1a0 \u4e0d\u80fd\u4e3a0\uff01", true
	} else if action == "ok" || action == "no" {
		target, e := legacy.ParseCLRInt64ZhCN(targetText)
		if e != nil {
			return view, false, e
		}
		repeated, e := review(target, targetText.String(), action == "ok")
		if e != nil {
			return view, false, e
		}
		if repeated {
			return nativeClanTerminal(view, "\u63d0\u793a", "\u5df2\u7ecf\u64cd\u4f5c\u8fc7\u4e86\uff0c\u8bf7\u52ff\u91cd\u590d\u5237\u65b0\u3002", page.layout), true, nil
		}
	}
	if len(*receipts) > 0 {
		if !repository.NativeClanReceiptsVerified(*receipts) {
			return view, false, repository.ErrNativeClan
		}
		view.MutationCommitted = true
	}
	csrf, err := nativeClanToken(session, page, view, "review", true)
	if err != nil {
		return view, false, err
	}
	p := &frontend.ClanRequestsPage{ListNull: true, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
	p.ApproveAll = s.link("/clan/user_join_list.html", view.PageContext, url.Values{"id": {view.ID}, "action": {"okall"}, "csrf": {csrf}})
	total, current, size, pager, err := s.pagination(view, page, class, read, func() (int64, error) { return lease.CountRequests(book.SiteID, book.ID) }, "/clan/user_join_list.html", url.Values{"id": {view.ID}, "type": {typeText.String()}})
	if err != nil {
		return view, false, err
	}
	view.PageNumber = nativeClanInt(current)
	p.Pagination = nativeClanText(pager)
	rows, err := lease.Requests(book.SiteID, book.ID, current, size, total)
	if err != nil {
		return view, false, err
	}
	p.ListNull = rows == nil
	for i, row := range rows {
		nickname, e := auth.NativeWaBaoColorNickname(legacy.TextFromString(row.IDName), legacy.TextFromString(row.Nickname), page.display.Lang, page.display.Ver, s.Pages.Matching)
		if e != nil {
			return view, false, e
		}
		at, e := nativeClanGeneralDate(row.Time)
		if e != nil {
			return view, false, e
		}
		q := url.Values{"id": {view.ID}, "page": {view.PageNumber}, "touserid": {nativeClanInt(row.UserID)}, "csrf": {csrf}}
		q.Set("action", "ok")
		approve := s.link("/clan/user_join_list.html", view.PageContext, q)
		q.Set("action", "no")
		ignore := s.link("/clan/user_join_list.html", view.PageContext, q)
		p.Rows = append(p.Rows, frontend.ClanMemberRow{ID: nativeClanInt(row.ID), UserID: nativeClanInt(row.UserID), ClanID: nativeClanInt(row.ClanID), Ordinal: nativeClanInt(size*(current-1) + int64(i) + 1), Nickname: nativeClanText(nickname.String()), RequestTime: at, RequestMessage: nativeClanText(row.Message), Profile: s.link("/clan/myinfo.html", view.PageContext, url.Values{"id": {nativeClanInt(row.ClanID)}, "touserid": {nativeClanInt(row.UserID)}}), Approve: approve, Ignore: ignore})
	}
	view.Requests = p
	return view, false, nil
}
