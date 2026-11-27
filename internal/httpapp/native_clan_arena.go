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

func (s *NativeClanService) pkMessageRows(rows []repository.NativeClanPKMessage, view frontend.ClanPageView, index int64, admin bool) ([]frontend.ClanMessageRow, error) {
	var out []frontend.ClanMessageRow
	for _, row := range rows {
		pattern := "15:04"
		if view.Kind == frontend.ClanChat {
			pattern = "01-02 15:04"
		}
		at := row.Time.In(legacy.Shanghai()).Format(pattern)
		item := frontend.ClanMessageRow{ID: nativeClanInt(row.ID), ActorID: nativeClanInt(row.UserID), TargetID: nativeClanInt(row.TargetID), Type: int(row.Type), Ordinal: nativeClanInt(index + int64(len(out)) + 1), Time: at, ActorName: nativeClanText(row.Nickname), TargetName: nativeClanText(row.TargetNickname), Content: nativeClanText(row.Message)}
		item.Actor = s.link("/clan/chat_list_add.html", view.PageContext, url.Values{"id": {view.ID}, "touserid": {item.ActorID}, "tonickname": {row.Nickname}})
		item.Target = s.link("/clan/chat_list_add.html", view.PageContext, url.Values{"id": {view.ID}, "touserid": {item.TargetID}, "tonickname": {row.TargetNickname}})
		if view.Kind == frontend.ClanArena || view.Kind == frontend.ClanArenaChat {
			item.Actor = s.link("/clan/myinfo.html", view.PageContext, url.Values{"id": {"0"}, "touserid": {item.ActorID}})
			item.Target = s.link("/clan/myinfo.html", view.PageContext, url.Values{"id": {"0"}, "touserid": {item.TargetID}})
		}
		if admin {
			item.Delete = s.link("/clan/chat_list_del.html", view.PageContext, url.Values{"id": {view.ID}, "delid": {item.ID}})
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *NativeClanService) arenaPage(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	if _, err = read("action"); err != nil {
		return step, err
	}
	id, err := read("id")
	if err != nil {
		return step, err
	}
	kind, err := read("type")
	if err != nil {
		return step, err
	}
	target, err := read("touserid")
	if err != nil {
		return step, err
	}
	kind, err = auth.NativeClanNumeric(kind, "0")
	if err != nil {
		return step, err
	}
	id, err = auth.NativeClanNumeric(id, "0")
	if err != nil {
		return step, err
	}
	target, err = auth.NativeClanNumeric(target, "0")
	if err != nil {
		return step, err
	}
	id, err = read("id")
	if err != nil {
		return step, err
	}
	id, err = auth.NativeClanNumeric(id, "0")
	if err != nil {
		return step, err
	}
	view.ID, view.ToUserID = id.String(), target.String()
	step.View = view
	back := s.link("/clan/main.html", view.PageContext, nil).URL
	identity := nativeClanPasswordIdentity(page)
	if identity == nil || identity.UserID == 0 {
		step.Terminal, step.BackURL = nativeClanAdminLogin, back
		return step, nil
	}
	lease, err := open(true)
	if err != nil {
		return step, err
	}
	site := page.envelope.Site.SiteID
	member, err := lease.AnyBaseMember(site, identity.UserID)
	if err != nil {
		return step, err
	}
	if member == nil {
		return nativeClanAdminTipStep(step, "\u62b1\u6b49\uff0c\u60a8\u8fd8\u6ca1\u6709\u52a0\u5165\u4efb\u4f55\u5bb6\u65cf\uff0c\u8bf7\u5148\u52a0\u5165\u6216\u521b\u5efa\u518d\u6765\u3002", back), nil
	}
	pk, err := lease.PK(site, identity.UserID)
	if err != nil {
		return step, err
	}
	add := pk == nil
	if add {
		pk = &repository.NativeClanPK{SiteID: site, UserID: identity.UserID}
		pk.JoinTime, err = s.now()
		if err != nil {
			return step, err
		}
		pk.AttackTime, err = s.now()
	} else {
		pk.JoinTime, err = s.now()
	}
	if err != nil {
		return step, err
	}
	receipt, err := lease.SavePK(*pk, add)
	*receipts = append(*receipts, receipt)
	if err != nil {
		return step, err
	}
	if add {
		receipt, err = lease.AddPKMessage(site, 0, identity.UserID, 1, "\u7cfb\u7edf\u6d88\u606f", page.nickname.String(), "\u8fdb\u5165\u4e89\u9738\u573a", nil, true)
		*receipts = append(*receipts, receipt)
		if err != nil {
			return step, err
		}
	}
	current := int64(1)
	pageValue, err := read("page")
	if err != nil {
		return step, err
	}
	if len(pageValue) > 0 {
		pageValue, err = read("page")
		if err != nil {
			return step, err
		}
		current, err = legacy.ParseCLRInt64ZhCN(pageValue)
		if err != nil {
			return step, err
		}
	}
	current, err = auth.WAPCheckCurrentPage(0, 10, current)
	if err != nil {
		return step, err
	}
	if current == 1 {
		receipt, err = lease.PrunePK(site)
		*receipts = append(*receipts, receipt)
		if err != nil {
			return step, err
		}
	}
	messages, err := lease.PKMessages(site, 0, 0, 0, 0, true)
	if err != nil {
		return step, err
	}
	finalRead := func(name string) (legacy.Text, error) {
		if name == "page" {
			return legacy.TextFromString(nativeClanInt(current)), nil
		}
		return read(name)
	}
	total, current, size, pager, e := s.pagination(view, page, class, finalRead, func() (int64, error) { return lease.CountPK(site) }, nativeClanPath(view.Kind), url.Values{"id": {view.ID}, "type": {kind.String()}})
	view.PageNumber = nativeClanInt(current)
	var rows []repository.NativeClanPK
	if e == nil {
		rows, e = lease.PKMembers(site, current, size, total)
	}
	if e != nil {
		exception, capture := s.remainingCaughtException(ctx, r, e)
		if capture != nil {
			return step, capture
		}
		view.Error = nativeClanText(exception)
	}
	messageRows, err := s.pkMessageRows(messages, view, 0, false)
	if err != nil {
		return step, err
	}
	csrf, err := nativeClanToken(session, page, frontend.ClanPageView{PageContext: view.PageContext, Kind: frontend.ClanArenaChat, ID: view.ID}, "add", true)
	if err != nil {
		return step, err
	}
	if page.sourceNonce == "" {
		return step, ErrNativeClanTerminalSource
	}
	arena := &frontend.ClanArenaPage{Messages: messageRows, ListNull: rows == nil, Pagination: nativeClanText(pager), ShowReturn: view.ID != "0", Form: frontend.ClanFormBinding{URL: "/clan/user_pk_chat.html", CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, "/clan/user_pk_chat.html")}, More: s.link("/clan/user_pk_chat.html", view.PageContext, url.Values{"id": {view.ID}, "rnd": {page.sourceNonce}}), ChangeGroup: s.link("/clan/user_pk_list.html", view.PageContext, url.Values{"id": {view.ID}, "type": {kind.String()}, "getTotal": {nativeClanInt(total)}, "page": {nativeClanInt(current + 1)}}), Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/clan/main.html", view.PageContext, url.Values{"id": {view.ID}})}
	for i, row := range rows {
		attackView := frontend.ClanPageView{PageContext: view.PageContext, Kind: frontend.ClanAttack, ID: view.ID}
		token, e := nativeClanToken(session, page, attackView, "attack", true)
		if e != nil {
			return step, e
		}
		nickname, e := auth.NativeWaBaoColorNickname(legacy.TextFromString(row.IDName), legacy.TextFromString(row.Nickname), page.display.Lang, page.display.Ver, s.Pages.Matching)
		if e != nil {
			return step, e
		}
		user := nativeClanInt(row.UserID)
		arena.Members = append(arena.Members, frontend.ClanMemberRow{ID: nativeClanInt(row.ID), UserID: user, Ordinal: nativeClanInt(size*(current-1) + int64(i) + 1), Nickname: nativeClanText(nickname.String()), Profile: s.link("/clan/myinfo.html", view.PageContext, url.Values{"id": {"0"}, "touserid": {user}}), Attack: s.link("/clan/attack.html", view.PageContext, url.Values{"id": {view.ID}, "touserid": {user}, "page": {view.PageNumber}, "csrf": {token}})})
	}
	if err = s.remainingVisit(ctx, r, page, session, values, "\u8fdb\u5165\u5bb6\u65cf\u4e89\u9738\u573a\u3002"); err != nil {
		return step, err
	}
	if !repository.NativeClanReceiptsVerified(*receipts) {
		return step, repository.ErrNativeClan
	}
	view.Arena, view.MutationCommitted = arena, true
	step.View = view
	return step, nil
}
