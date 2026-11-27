package httpapp

import (
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeClanAdminTerminal string

const (
	nativeClanAdminTip      nativeClanAdminTerminal = "SHOW_TIP_INFO"
	nativeClanAdminLogin    nativeClanAdminTerminal = "IS_LOGIN"
	nativeClanAdminPassword nativeClanAdminTerminal = "SHOW_NEED_PASSWORD"
)

// This is a business decision, not a generated terminal or a release result.
// The public dispatcher sends terminal steps to the concrete frontend document
// prepare/claim chain before producing a response.
type nativeClanAdminStep struct {
	View             frontend.ClanPageView
	Terminal         nativeClanAdminTerminal
	Message, BackURL string
	Password         *nativeClanPasswordDecision
	Cookies          []string
}

func nativeClanAdminTipStep(step nativeClanAdminStep, message, back string) nativeClanAdminStep {
	step.Terminal, step.Message, step.BackURL = nativeClanAdminTip, message, back
	return step
}

func nativeClanContinuationToken(session *ASPNETSession, page nativeMemberResolvedPage, view frontend.ClanPageView, operation string, values legacy.RequestValues) error {
	query, form := 0, 0
	for _, parameter := range values.Query {
		if strings.EqualFold(parameter.Name.String(), "csrf") {
			query++
		}
	}
	for _, parameter := range values.Form {
		if strings.EqualFold(parameter.Name.String(), "csrf") {
			form++
		}
	}
	// Compact's original POST keeps the continuation query; modern's original
	// prompt moves query fields into ordered hidden controls. Accept exactly
	// one token from either original source, never ambiguous duplicate sources.
	if query+form != 1 {
		return repository.ErrNativeClan
	}
	return nativeClanCheckToken(session, page, view, operation, values, query == 1)
}

func (s *NativeClanService) administrationPage(r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(string) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	if !nativeClanNeedsPassword(view.Kind) {
		return step, repository.ErrNativeClan
	}
	action, err := read("action")
	if err != nil {
		return step, err
	}
	if view.Kind == frontend.ClanSetup {
		back, err := read("backtype")
		if err != nil {
			return step, err
		}
		step.View.BackType = back.String()
	}
	idText, err := read("id")
	if err != nil {
		return step, err
	}
	step.View.ID = idText.String()
	targetText := legacy.Text{}
	why := legacy.Text{}
	if view.Kind != frontend.ClanSetup {
		pageText, err := read("page")
		if err != nil {
			return step, err
		}
		step.View.PageNumber = pageText.String()
		targetText, err = read("touserid")
		if err != nil {
			return step, err
		}
		step.View.ToUserID = targetText.String()
		if view.Kind == frontend.ClanDissolve {
			why, err = read("why")
			if err != nil {
				return step, err
			}
		}
	} else {
		idText, err = auth.NativeClanNumeric(idText, "0")
		if err != nil {
			return step, err
		}
		step.View.ID = idText.String()
	}
	view = step.View
	back := s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}, "page": {view.PageNumber}}).URL
	if view.Kind == frontend.ClanSetup {
		back = s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}).URL
	}
	if view.Kind == frontend.ClanDeleteMember {
		back = s.link("/clan/user_list.html", view.PageContext, url.Values{"type": {"2"}, "id": {view.ID}, "page": {view.PageNumber}}).URL
	}
	step.BackURL = back
	identity := nativeClanPasswordIdentity(page)
	useridText := "0"
	if identity != nil {
		useridText = identity.UserIDText.String()
	}
	login := func() bool {
		if identity != nil && identity.UserID > 0 && useridText != "0" {
			return false
		}
		step.Terminal = nativeClanAdminLogin
		return true
	}
	password := func() (bool, error) {
		decision, e := s.password(r, page, values, view.Kind)
		if e != nil {
			return false, e
		}
		step.Cookies = append(step.Cookies, decision.Cookies...)
		switch decision.Gate.Outcome {
		case auth.NativeMemberPasswordLoginRequired:
			step.Terminal, step.BackURL = nativeClanAdminLogin, ""
			return true, nil
		case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
			step.Terminal = nativeClanAdminPassword
			step.Password = &decision
			return true, nil
		case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
			return false, nil
		default:
			return false, repository.ErrNativeClan
		}
	}
	// user_out reaches login/password before even parsing the family ID.
	if view.Kind == frontend.ClanQuit {
		if login() {
			return step, nil
		}
		done, e := password()
		if e != nil || done {
			return step, e
		}
	}
	if view.Kind == frontend.ClanDissolve && login() {
		return step, nil
	}
	var id int64
	if view.Kind == frontend.ClanSetup {
		id, err = legacy.ParseCLRInt64ZhCN(idText)
	} else {
		parsed, e := legacy.ParseCLRInt32(idText)
		id, err = int64(parsed), e
	}
	if err != nil {
		return step, err
	}
	if open == nil {
		return step, repository.ErrNativeClan
	}
	lease, err := open(action.String())
	if err != nil {
		return step, err
	}
	if lease == nil {
		return step, repository.ErrNativeClan
	}
	var book *repository.NativeClan
	if view.Kind == frontend.ClanSetup {
		book, err = lease.ScopedClan(page.envelope.Site.SiteID, id)
	} else {
		book, err = lease.Clan(id)
	}
	if err != nil {
		return step, err
	}
	if book == nil {
		message := "\u65e0\u6b64\u5bb6\u65cf\uff01"
		target := back
		if view.Kind == frontend.ClanSetup {
			message, target = "\u65e0\u6b64\u5bb6\u65cf\u8bb0\u5f55", ""
		}
		if view.Kind == frontend.ClanDissolve {
			message = "\u6b64\u5bb6\u65cf\u5df2\u7ecf\u4e0d\u5b58\u4e86\uff01"
			target = s.link("/clan/main.html", view.PageContext, url.Values{"page": {view.PageNumber}}).URL
		}
		return nativeClanAdminTipStep(step, message, target), nil
	}
	if view.Kind != frontend.ClanQuit {
		var manager bool
		var e error
		if view.Kind == frontend.ClanDissolve {
			manager, e = auth.NativeClanSiteManager(page.user, s.Pages.Matching.IndexOf)
			if e != nil {
				return step, e
			}
			manager = manager || nativeClanInt(book.CreateID) == useridText
		} else {
			manager, e = auth.NativeClanManager(page.user, book.CreateID, legacy.TextFromString(book.Administrators), s.Pages.Matching.IndexOf)
			if e != nil {
				return step, e
			}
		}
		if !manager {
			message := "\u62b1\u6b49\uff0c\u4f60\u6ca1\u6709\u6743\u9650\u7ba1\u7406\uff01"
			if view.Kind == frontend.ClanDissolve {
				message = "\u62b1\u6b49\uff0c\u60a8\u6ca1\u6709\u6743\u9650\u7ba1\u7406\uff0c\u53ea\u6709\u65cf\u957f\u624d\u53ef\u4ee5\u89e3\u9664\u5bb6\u65cf\u6216\u8f6c\u8ba9\uff01"
			}
			return nativeClanAdminTipStep(step, message, back), nil
		}
		done, e := password()
		if e != nil || done {
			return step, e
		}
	}
	if view.Kind == frontend.ClanQuit && book.CreateID == identity.UserID {
		return nativeClanAdminTipStep(step, "\u81ea\u5df1\u662f\u65cf\u957f\uff0c\u4e0d\u80fd\u9000\u51fa\uff0c\u53ea\u80fd\u8f6c\u8ba9\u6216\u89e3\u9664\u5bb6\u65cf\uff01", back), nil
	}
	if view.Kind == frontend.ClanDeleteMember && nativeClanInt(book.CreateID) == targetText.String() {
		return nativeClanAdminTipStep(step, "\u81ea\u5df1\u662f\u65cf\u957f\uff0c\u4e0d\u80fd\u5220\u9664\u81ea\u5df1\uff01", back), nil
	}
	site := page.envelope.Site.SiteID
	switch view.Kind {
	case frontend.ClanSetup:
		pending, e := lease.CountRequests(site, id)
		if e != nil {
			return step, e
		}
		if pending > 0 {
			return nativeClanAdminTipStep(step, "\u63d0\u793a\uff1a\u8fd8\u6709\u672a\u5ba1\u6838\u7684\u6210\u5458\uff0c\u8bf7\u5148\u5ba1\u6838\u5b8c\u624d\u53ef\u4ee5\u64cd\u4f5c\uff01", back), nil
		}
		csrf, e := nativeClanToken(session, page, view, "gomod", true)
		if e != nil {
			return step, e
		}
		if action.String() == "gomod" {
			if e = nativeClanContinuationToken(session, page, view, "gomod", values); e != nil {
				return step, e
			}
			name, e := read("clan_name")
			if e != nil {
				return step, e
			}
			book.Name = name.String()
			money, e := read("clan_joinmoney")
			if e != nil {
				return step, e
			}
			book.JoinMoney, e = legacy.ParseCLRInt64ZhCN(money)
			if e != nil {
				return step, e
			}
			image, e := read("clan_img")
			if e != nil {
				return step, e
			}
			book.Image = image.String()
			notice, e := read("clan_notice")
			if e != nil {
				return step, e
			}
			book.Notice = notice.Replace("[sid2]", "[sid]").String()
			open, e := read("clan_join")
			if e != nil {
				return step, e
			}
			book.OpenJoin = open.String() == "True"
			admins, e := read("adminstrator")
			if e != nil {
				return step, e
			}
			book.Administrators = admins.String()
			bbs, e := read("clan_bbs")
			if e != nil {
				return step, e
			}
			numeric, e := auth.NativeMemberRelationsIsNumeric(bbs)
			if e != nil {
				return step, e
			}
			book.BBS = 0
			if numeric {
				bbs, e = read("clan_bbs")
				if e != nil {
					return step, e
				}
				book.BBS, e = legacy.ParseCLRInt64ZhCN(bbs)
				if e != nil {
					return step, e
				}
			}
			validMoney, e := auth.NativeMemberRelationsIsNumeric(legacy.TextFromString(nativeClanInt(book.JoinMoney)))
			if e != nil {
				return step, e
			}
			view.InfoConfirmed = true
			if len(name.Trim()) == 0 || !validMoney {
				view.Info = "NUMBER"
			} else {
				if e = nativeClanConsumeToken(session, page, view, "gomod"); e != nil {
					return step, e
				}
				receipt, e := lease.UpdateClan(*book)
				*receipts = append(*receipts, receipt)
				if e != nil {
					return step, e
				}
				view.Info, view.MutationCommitted = "OK", true
			}
		}
		if view.MutationCommitted {
			csrf, e = nativeClanToken(session, page, view, "gomod", true)
			if e != nil {
				return step, e
			}
		}
		open := "False"
		if book.OpenJoin {
			open = "True"
		}
		view.Setup = &frontend.ClanSetupPage{Name: book.Name, JoinMoney: nativeClanInt(book.JoinMoney), Logo: book.Image, Notice: book.Notice, Administrators: book.Administrators, BBS: nativeClanInt(book.BBS), OpenJoinValue: open, Form: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}})}
	case frontend.ClanDeleteMember, frontend.ClanQuit:
		csrf, e := nativeClanToken(session, page, view, "godel", true)
		if e != nil {
			return step, e
		}
		if action.String() == "godel" {
			targetText, e = auth.NativeClanNumeric(targetText, "0")
			if e != nil {
				return step, e
			}
			view.ToUserID = targetText.String()
			user := identity.UserID
			if view.Kind == frontend.ClanDeleteMember {
				if useridText == targetText.String() {
					return nativeClanAdminTipStep(step, "\u4e0d\u80fd\u81ea\u5df1\u5220\u9664\u81ea\u5df1\uff0c\u60a8\u53ef\u4ee5\u9000\u51fa\u5bb6\u65cf\uff01", back), nil
				}
				user, e = legacy.ParseCLRInt64ZhCN(targetText)
				if e != nil {
					return step, e
				}
			}
			member, e := lease.BaseMember(site, user, id)
			if e != nil {
				return step, e
			}
			if member == nil {
				message := "\u6b64\u4f1a\u5458\u5df2\u7ecf\u5220\u9664\u4e86\uff01"
				if view.Kind == frontend.ClanQuit {
					message = "\u6211\u5df2\u7ecf\u9000\u51fa\u4e86\uff01"
				}
				return nativeClanAdminTipStep(step, message, back), nil
			}
			if e = nativeClanContinuationToken(session, page, view, "godel", values); e != nil {
				return step, e
			}
			if e = nativeClanConsumeToken(session, page, view, "godel"); e != nil {
				return step, e
			}
			receipt, e := lease.QuitMember(site, user, id)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return step, e
			}
			receipt, e = lease.QuitCounter(site, id)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return step, e
			}
			view.Info, view.InfoConfirmed, view.MutationCommitted = "OK", true, true
		}
		if view.MutationCommitted {
			csrf, e = nativeClanToken(session, page, view, "godel", true)
			if e != nil {
				return step, e
			}
		}
		confirmation := &frontend.ClanConfirmationPage{Confirm: s.link(nativeClanPath(view.Kind), view.PageContext, url.Values{"id": {view.ID}, "page": {view.PageNumber}, "touserid": {view.ToUserID}, "action": {"godel"}, "csrf": {csrf}}), Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}})}
		if view.Kind == frontend.ClanDeleteMember {
			confirmation.Return = s.link("/clan/user_list.html", view.PageContext, url.Values{"type": {"2"}, "id": {view.ID}, "page": {view.PageNumber}})
			view.DeleteMember = confirmation
		} else {
			view.Quit = confirmation
		}
	case frontend.ClanDissolve:
		setting, e := lease.Setting(site)
		if e != nil {
			return step, e
		}
		transfer, e := nativeClanToken(session, page, view, "chang", true)
		if e != nil {
			return step, e
		}
		dissolve, e := nativeClanToken(session, page, view, "godel", true)
		if e != nil {
			return step, e
		}
		if action.String() == "godel" {
			if e = nativeClanContinuationToken(session, page, view, "godel", values); e != nil {
				return step, e
			}
			now, e := s.now()
			if e != nil {
				return step, e
			}
			at, e := nativeClanGeneralDate(now)
			if e != nil {
				return step, e
			}
			if e = nativeClanConsumeToken(session, page, view, "godel"); e != nil {
				return step, e
			}
			more, e := lease.DissolveClan(site, id, page.nickname.String()+"(ID:"+useridText+")\u89e3\u9664\u4e86\u5bb6\u65cf", "\u89e3\u9664\u539f\u56e0:"+why.String()+"[br]\u89e3\u9664\u65f6\u95f4:"+at)
			*receipts = append(*receipts, more...)
			if e != nil {
				return step, e
			}
			view.Info, view.InfoConfirmed, view.MutationCommitted = "DELOK", true, true
		} else if action.String() == "chang" {
			targetText, e = auth.NativeClanNumeric(targetText, "0")
			if e != nil {
				return step, e
			}
			view.ToUserID = targetText.String()
			if targetText.String() == "0" {
				return nativeClanAdminTipStep(step, "\u4f1a\u5458ID\u8f93\u5165\u6709\u9519\u8bef\uff01", back), nil
			}
			if useridText == targetText.String() {
				return nativeClanAdminTipStep(step, "\u4e0d\u80fd\u81ea\u5df1\u8f6c\u8ba9\u7ed9\u81ea\u5df1\uff01", back), nil
			}
			if setting == nil {
				return step, legacy.ErrCLRNullString
			}
			if setting.TransferMoney > page.user.Money {
				return nativeClanAdminTipStep(step, "\u6211\u7684\u5e01\u53ea\u6709"+nativeClanInt(page.user.Money)+"\u4e2a\uff0c\u8f6c\u8ba9\u9700\u8981"+nativeClanInt(setting.TransferMoney)+"\u4e2a\uff01", back), nil
			}
			target, e := legacy.ParseCLRInt64ZhCN(targetText)
			if e != nil {
				return step, e
			}
			created, e := lease.CountCreated(site, target)
			if e != nil {
				return step, e
			}
			transferBack := s.link("/clan/user_del_clan.html", view.PageContext, url.Values{"id": {view.ID}}).URL
			if created >= setting.MaxClan {
				return nativeClanAdminTipStep(step, "\u6bcf\u4e2a\u4f1a\u5458\u6700\u591a\u521b\u5efa:"+nativeClanInt(setting.MaxClan)+"\u4e2a\u5bb6\u65cf\uff0c\u4f1a\u5458ID:"+targetText.String()+"\u5df2\u7ecf\u521b\u5efa:"+nativeClanInt(created)+"\u4e2a\u4e86\uff01", transferBack), nil
			}
			member, e := lease.BaseMember(site, target, id)
			if e != nil {
				return step, e
			}
			if member == nil {
				return nativeClanAdminTipStep(step, "\u4f1a\u5458ID:"+targetText.String()+"\u975e\u672c\u65cf\u6210\u5458\uff0c\u4e0d\u80fd\u8f6c\u8ba9\uff0c\u8bf7\u8054\u7cfb\u5bf9\u65b9\u5148\u6210\u4e3a\u672c\u65cf\u6210\u5458\u624d\u53ef\u4ee5\u3002", transferBack), nil
			}
			if e = nativeClanContinuationToken(session, page, view, "chang", values); e != nil {
				return step, e
			}
			now, e := s.now()
			if e != nil {
				return step, e
			}
			at, e := nativeClanGeneralDate(now)
			if e != nil {
				return step, e
			}
			book.CreateID = target
			book.Notice = nativeClanLeft(legacy.TextFromString(page.nickname.String()+"("+useridText+")\u8f6c\u8ba9\u5bb6\u65cf\u7ed9\u5f53\u524d\u65cf\u957f("+targetText.String()+")[br]\u8f6c\u8ba9\u65f6\u95f4:"+at+"[br]"+book.Notice), 200)
			if e = nativeClanConsumeToken(session, page, view, "chang"); e != nil {
				return step, e
			}
			receipt, e := lease.UpdateClan(*book)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return step, e
			}
			message := page.nickname.String() + "(" + useridText + ")\u8f6c\u8ba9\u5bb6\u65cf\u7ed9\u60a8\u5f53\u524d\u65cf\u957f(" + targetText.String() + ")"
			receipt, e = lease.SaveClanSystemMessage(site, site, target, "\u7cfb\u7edf\u6d88\u606f", message, message)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return step, e
			}
			if setting.TransferMoney > 0 {
				more, e := lease.ChargeTransfer(site, identity.UserID, setting.TransferMoney, page.ip)
				*receipts = append(*receipts, more...)
				if e != nil {
					return step, e
				}
			}
			view.Info, view.InfoConfirmed, view.MutationCommitted = "CHANGOK", true, true
		}
		money := ""
		if setting != nil {
			money = nativeClanInt(setting.TransferMoney)
		}
		view.Dissolve = &frontend.ClanDissolvePage{Name: book.Name, ToUserID: view.ToUserID, Why: why.String(), TransferMoney: money, MoneyName: page.display.MoneyName.String(), Transfer: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: transfer, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Dissolve: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: dissolve, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}})}
	}
	if view.MutationCommitted && !repository.NativeClanReceiptsVerified(*receipts) {
		return step, repository.ErrNativeClan
	}
	step.View = view
	return step, nil
}
